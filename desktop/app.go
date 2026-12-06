package desktop

import (
	"fmt"
	"image"
	"log"
	"sync"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

const (
	// Version is shown in the window title and the about dialog.
	Version = "1.0.1"

	maxDisplayMessages = 2000
	historyLimit       = 1000
	flushInterval      = 80 * time.Millisecond
)

// App owns all UI-thread state. Widgets and the session/message mirrors are
// only touched from the UI thread; worker goroutines report back through
// ui.Post.
type App struct {
	uiApp *ui.App
	svc   *nettool.Service
	icon  image.Image

	win *ui.Window

	sessions []nettool.SessionSnapshot
	current  string
	messages []nettool.Message
	filtered []nettool.Message

	sessionTable *ui.TableWidget
	messageTable *ui.TableWidget

	nameLabel          *ui.LabelWidget
	metaLabel          *ui.LabelWidget
	sessionStatusLabel *ui.LabelWidget
	messageCountLabel  *ui.LabelWidget
	statusLabel        *ui.LabelWidget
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

	layoutMode layoutMode

	runtimeStylePath string
	layoutHeight     int
	layoutTimer      *time.Timer

	settings config

	updatingSessions bool
	updatingMessages bool

	loadingHistory bool
	historyGen     int
	pendingLive    []nettool.Message

	stopCh   chan struct{}
	stopOnce sync.Once

	smoke *smokeState
}

// New builds the UI state. The service and the meltemi app are owned by
// main and outlive this App.
func New(uiApp *ui.App, svc *nettool.Service, icon image.Image) *App {
	cfg := loadConfig()
	return &App{
		uiApp:           uiApp,
		svc:             svc,
		icon:            icon,
		autoScroll:      true,
		showTimestamp:   true,
		sendLineEnding:  "LF",
		filterDirection: "全部",
		topicFilter:     topicFilterAll,
		targetLabel:     "默认连接",
		mqttQoS:         "0",
		layoutHeight:    320,
		darkMode:        cfg.DarkMode,
		settings:        cfg,
		stopCh:          make(chan struct{}),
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
	a.rebuildMessages()
	a.startPump()
	a.win.Show()

	if smoke {
		a.startSmoke()
	}
	runErr := a.uiApp.Run()
	a.stopPump()
	if !smoke {
		a.persistSessions()
	}
	if smoke {
		return a.smokeResult()
	}
	return runErr
}

func (a *App) stopPump() {
	a.stopOnce.Do(func() { close(a.stopCh) })
}

func (a *App) startPump() {
	events := a.svc.Events()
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

	for _, event := range events {
		switch event.Kind {
		case nettool.EventStatus:
			statusChanged = true
		case nettool.EventMessage:
			if event.SessionID != a.current {
				continue
			}
			if a.loadingHistory {
				a.pendingLive = append(a.pendingLive, event.Message)
				continue
			}
			a.messages = append(a.messages, event.Message)
			if len(a.messages) > maxDisplayMessages {
				a.messages = append(a.messages[:0], a.messages[len(a.messages)-maxDisplayMessages:]...)
			}
			messagesChanged = true
		case nettool.EventError:
			if event.Err != nil {
				log.Printf("会话 %s 存储消息失败: %v", event.SessionID, event.Err)
				a.setStatus("存储消息失败: " + event.Err.Error())
			}
		}
	}

	if statusChanged {
		a.refreshSessions()
	}
	if messagesChanged {
		a.recomputeFiltered()
		a.rebuildMessages()
	}
}

func (a *App) setStatus(text string) {
	if a.statusLabel == nil {
		return
	}
	a.statusLabel.SetText(truncateRunes(text, 120))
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
