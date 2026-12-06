package desktop

import (
	"fmt"
	"image"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/zhoudm1743/Netser/internal/mcpserver"
	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

const (
	// Version is shown in the window title and the about dialog.
	Version = "2.0.4"

	maxDisplayMessages = 2000
	historyLimit       = 1000
	maxSearchRows      = 5000
	flushInterval      = 80 * time.Millisecond
)

// composerState is the per-session draft and send options.
type composerState struct {
	Text       string
	Hex        bool
	LineEnding string
	Topic      string
	QoS        string
	Retain     bool
}

// App owns all UI-thread state. Widgets and the session/message mirrors are
// only touched from the UI thread; worker goroutines report back through
// ui.Post.
type App struct {
	uiApp *ui.App
	svc   *nettool.Service
	icon  image.Image

	mcpMu       sync.Mutex
	mcpServer   *mcpserver.Server
	mcpAddr     string
	mcpDisabled bool
	mcpToken    string
	mcpErr      string

	win *ui.Window

	sessions []nettool.SessionSnapshot
	current  string
	messages []nettool.Message
	filtered []nettool.Message

	filterTotal     int
	sessionTotal    int
	filterLoading   bool
	filterGen       int
	pendingFiltered []nettool.Message
	selectedMessage *nettool.Message

	sessionTable *ui.TableWidget
	messageTable *ui.TableWidget

	nameLabel          *ui.LabelWidget
	metaLabel          *ui.LabelWidget
	sessionStatusLabel *ui.LabelWidget
	messageCountLabel  *ui.LabelWidget
	statusLabel        *ui.LabelWidget
	droppedLabel       *ui.LabelWidget
	mcpStatusLabel     *ui.LabelWidget
	composerTitle      *ui.LabelWidget

	sendArea *ui.TextAreaWidget
	mqttArea *ui.TextAreaWidget

	connectBtn      *ui.ButtonWidget
	deleteBtn       *ui.ButtonWidget
	clearBtn        *ui.ButtonWidget
	exportBtn       *ui.ButtonWidget
	sendBtn         *ui.ButtonWidget
	detailBtn       *ui.ButtonWidget
	historyBtn      *ui.ButtonWidget
	latestBtn       *ui.ButtonWidget
	subBtn          *ui.ButtonWidget
	sendHexCheck    *ui.CheckboxWidget
	lineSelect      *ui.SelectWidget
	peerSelect      *ui.SelectWidget
	mqttTopicInput  *ui.InputWidget
	mqttQoSSelect   *ui.SelectWidget
	mqttRetainCheck *ui.CheckboxWidget
	searchInput     *ui.InputWidget
	directionSelect *ui.SelectWidget
	topicSelect     *ui.SelectWidget

	autoScrollCheck *ui.CheckboxWidget
	timestampCheck  *ui.CheckboxWidget
	hexCheck        *ui.CheckboxWidget
	darkCheck       *ui.CheckboxWidget

	menuConnect   *ui.MenuItemModel
	menuSubscribe *ui.MenuItemModel
	menuAuto      *ui.MenuItemModel
	menuTimestamp *ui.MenuItemModel
	menuHex       *ui.MenuItemModel
	menuDark      *ui.MenuItemModel

	modal *ui.ModalWidget

	sendText        string
	sendHex         bool
	sendLineEnding  string
	sendHistory     []sendRecord
	filterText      string
	filterDirection string
	topicFilter     string
	targetLabel     string
	sendTarget      string
	mqttTopic       string
	mqttQoS         string
	mqttRetain      bool
	autoScroll      bool
	showTimestamp   bool
	hexDisplay      bool
	darkMode        bool

	layoutMode   layoutMode
	layoutWidth  int
	layoutHeight int
	layoutTimer  *time.Timer

	composers     map[string]composerState
	appliedQuery  string
	targetOffline bool

	runtimeStylePath string

	settings config

	updatingSessions bool
	updatingMessages bool

	loadingHistory bool
	historyGen     int
	pendingLive    []nettool.Message

	reconnectTimers   map[string]*time.Timer
	reconnectStable   map[string]*time.Timer
	reconnectAttempts map[string]int
	manualDisconnect  map[string]bool
	reconnecting      map[string]bool
	everConnected     map[string]bool
	stopping          bool

	stopCh   chan struct{}
	stopOnce sync.Once

	smoke *smokeState
}

// New builds the UI state. The service and the meltemi app are owned by
// main and outlive this App.
func New(uiApp *ui.App, svc *nettool.Service, icon image.Image, mcpAddr string, mcpDisabled bool) *App {
	cfg := loadConfig()
	addr := strings.TrimSpace(mcpAddr)
	if addr == "" {
		addr = strings.TrimSpace(cfg.MCPAddr)
	}
	if addr == "" {
		addr = defaultMCPAddr
	}
	token := strings.TrimSpace(cfg.MCPToken)
	if token == "" {
		token = newMCPToken()
		cfg.MCPToken = token
		saveConfig(cfg)
	}
	return &App{
		uiApp:             uiApp,
		svc:               svc,
		icon:              icon,
		mcpAddr:           addr,
		mcpDisabled:       mcpDisabled || cfg.MCPDisabled,
		mcpToken:          token,
		autoScroll:        true,
		showTimestamp:     true,
		sendLineEnding:    "LF",
		filterDirection:   "全部",
		topicFilter:       topicFilterAll,
		targetLabel:       "默认连接",
		mqttQoS:           "0",
		layoutHeight:      layoutHeightFor(defaultWindowHeight),
		layoutWidth:       defaultWindowWidth,
		darkMode:          cfg.DarkMode,
		settings:          cfg,
		composers:         make(map[string]composerState),
		reconnectTimers:   make(map[string]*time.Timer),
		reconnectStable:   make(map[string]*time.Timer),
		reconnectAttempts: make(map[string]int),
		manualDisconnect:  make(map[string]bool),
		reconnecting:      make(map[string]bool),
		everConnected:     make(map[string]bool),
		stopCh:            make(chan struct{}),
	}
}

// Run builds the window, starts the event pump and blocks in the meltemi
// event loop. In smoke mode it drives one create/connect/send/receive cycle
// and quits with a result.
func (a *App) Run(smoke bool) error {
	if err := a.prepareStyles(); err != nil {
		return err
	}
	a.restoreSessions()
	a.buildWindow()
	a.refreshSessions()
	a.selectInitialSession()
	a.rebuildMessages()
	a.startPump()
	a.win.Show()
	a.startMCP()

	if smoke {
		a.startSmoke()
	}
	runErr := a.uiApp.Run()
	a.stopPump()
	a.stopMCP()
	if !smoke {
		a.persistSessions()
	}
	if smoke {
		return a.smokeResult()
	}
	return runErr
}

// pollSearch applies the search box as the user types. meltemi Input has no
// change callback, so the UI thread polls its value.
func (a *App) pollSearch() {
	if a.searchInput == nil {
		return
	}
	value := a.searchInput.Value()
	if value == a.appliedQuery {
		return
	}
	a.appliedQuery = value
	a.filterText = value
	a.applyFilter(false)
}

// selectInitialSession restores the last active session, or the first one,
// so a restored workspace does not look empty.
func (a *App) selectInitialSession() {
	target := a.settings.LastSession
	if target == "" && len(a.sessions) > 0 {
		target = a.sessions[0].ID
	}
	if target != "" {
		if _, ok := a.findSnapshot(target); ok {
			a.selectByID(target)
			return
		}
	}
	if len(a.sessions) == 0 {
		a.setStatus("就绪 · 新建一个会话开始调试")
	} else {
		a.setStatus("就绪 · 在左侧选择一个会话")
	}
}

func (a *App) stopPump() {
	a.stopOnce.Do(func() {
		a.stopReconnects()
		close(a.stopCh)
	})
}

func (a *App) startPump() {
	events := a.svc.Events()
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-a.stopCh:
				return
			case <-ticker.C:
				_ = a.uiApp.Post(func() { a.pollSearch() })
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(flushInterval)
		defer ticker.Stop()

		var batch []nettool.Event
		for {
			select {
			case <-a.stopCh:
				return
			case event := <-events:
				if len(batch) < 5000 {
					batch = append(batch, event)
				}
			case <-ticker.C:
				if len(batch) == 0 {
					continue
				}
				apply := batch
				batch = nil
				if err := a.uiApp.Post(func() { a.applyEvents(apply) }); err != nil {
					return
				}
			}
		}
	}()
}

// applyEvents folds a batch of transport events into the UI on the UI
// thread. Only the selected session's messages are mirrored; other
// sessions still persist every message and update their status row.
func (a *App) applyEvents(events []nettool.Event) {
	statusChanged := false
	messagesChanged := false
	filter := a.currentFilter()
	activeFilter := filter.Active()
	var disconnected []string

	for _, event := range events {
		switch event.Kind {
		case nettool.EventStatus:
			statusChanged = true
			switch event.Status {
			case nettool.StatusConnected, nettool.StatusListening:
				a.reconnectConnected(event.SessionID)
			case nettool.StatusDisconnected:
				a.stopStableReconnect(event.SessionID)
				if event.Context == "manual" {
					hadReconnect := a.reconnectTimers[event.SessionID] != nil ||
						a.reconnectAttempts[event.SessionID] > 0 || a.reconnecting[event.SessionID]
					a.manualDisconnect[event.SessionID] = true
					a.cancelReconnect(event.SessionID)
					if hadReconnect {
						if err := a.svc.RecordSystem(event.SessionID, "已取消自动重连"); err != nil {
							log.Printf("记录取消重连事件失败: %v", err)
						}
					}
				}
				disconnected = append(disconnected, event.SessionID)
			}
		case nettool.EventCleared:
			if event.SessionID == a.current {
				a.historyGen++
				a.loadingHistory = false
				a.messages = nil
				a.filtered = nil
				a.pendingLive = nil
				a.selectedMessage = nil
				a.sessionTotal = 0
				a.filterTotal = 0
				a.pendingFiltered = nil
				a.filterLoading = false
				a.filterGen++
				messagesChanged = true
			}
		case nettool.EventMessage:
			if event.SessionID != a.current {
				continue
			}
			if a.loadingHistory {
				a.pendingLive = append(a.pendingLive, event.Message)
				continue
			}
			a.messages = append(a.messages, event.Message)
			a.sessionTotal++
			if len(a.messages) > maxDisplayMessages {
				a.messages = append(a.messages[:0], a.messages[len(a.messages)-maxDisplayMessages:]...)
			}
			if activeFilter && matchesMessageFilter(event.Message, filter) {
				if a.filterLoading {
					if len(a.pendingFiltered) < maxSearchRows {
						a.pendingFiltered = append(a.pendingFiltered, event.Message)
					}
				} else {
					duplicate := containsRecentMessage(a.filtered, event.Message)
					if !duplicate {
						if len(a.filtered) < maxSearchRows {
							a.filtered = append(a.filtered, event.Message)
						}
						a.filterTotal++
					}
				}
			}
			messagesChanged = true
		case nettool.EventError:
			if event.Err != nil {
				if event.Context == "mqtt-lost" {
					a.setStatus("MQTT 连接已断开: " + event.Err.Error())
				} else {
					log.Printf("会话 %s 存储消息失败: %v", event.SessionID, event.Err)
					a.setStatus("存储消息失败: " + event.Err.Error())
				}
			}
		}
	}

	if statusChanged {
		a.refreshSessions()
	}
	for _, id := range disconnected {
		if _, ok := a.findSnapshot(id); !ok {
			a.forgetReconnect(id)
			continue
		}
		a.scheduleReconnect(id)
	}
	if messagesChanged {
		if !activeFilter {
			a.recomputeFiltered()
		}
		a.rebuildMessages()
	}
}

func (a *App) setStatus(text string) {
	if a.statusLabel == nil {
		return
	}
	a.statusLabel.SetText(truncateStatusText(text, statusTextWidth(a.layoutWidth)))
}

// truncateStatusText keeps the footer on one line by estimated pixel width.
// The full text still reaches the log; this only caps the visible summary.
func truncateStatusText(text string, maxWidth int) string {
	if maxWidth <= 0 {
		maxWidth = 600
	}
	limit := float64(maxWidth) - 14
	used := 0.0
	for index, r := range text {
		width := 7.0
		switch {
		case r >= 0x1F000:
			width = 15
		case r >= 0x2E80:
			width = 13
		case r > 0x7F:
			width = 12
		}
		if used+width > limit {
			return text[:index] + "…"
		}
		used += width
	}
	return text
}

// notify shows a transient top-center message (meltemi 0.3 Message).
func (a *App) notify(text string, kind ui.MessageKind) {
	if a.win == nil {
		return
	}
	duration := 3 * time.Second
	if kind == ui.MessageError {
		duration = 4 * time.Second
	}
	a.win.ShowMessage(ui.NewMessage(truncateRunes(text, 100)).Kind(kind).Duration(duration))
}

func (a *App) postNotify(text string, kind ui.MessageKind) {
	_ = a.uiApp.Post(func() { a.notify(text, kind) })
}

func (a *App) post(fn func()) {
	_ = a.uiApp.Post(fn)
}

func (a *App) postStatus(text string) {
	_ = a.uiApp.Post(func() { a.setStatus(text) })
}

func (a *App) findSnapshot(id string) (nettool.SessionSnapshot, bool) {
	for _, snapshot := range a.sessions {
		if snapshot.ID == id {
			return snapshot, true
		}
	}
	return nettool.SessionSnapshot{}, false
}

func (a *App) currentSnapshot() (nettool.SessionSnapshot, bool) {
	if a.current == "" {
		return nettool.SessionSnapshot{}, false
	}
	return a.findSnapshot(a.current)
}

func (a *App) serviceError(prefix string, err error) {
	message := fmt.Sprintf("%s: %v", prefix, err)
	log.Printf("%s: %v", prefix, err)
	a.setStatus(message)
	a.notify(message, ui.MessageError)
}
