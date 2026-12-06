package desktop

import (
	"fmt"
	"strconv"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

// sendRecord is one recent send, kept in memory for the history dialog.
type sendRecord struct {
	Text       string
	IsHex      bool
	LineEnding string
}

func (a *App) addSendHistory(entry sendRecord) {
	if entry.Text == "" {
		return
	}
	next := make([]sendRecord, 0, min(len(a.sendHistory)+1, 20))
	next = append(next, entry)
	for _, existing := range a.sendHistory {
		if existing.Text == entry.Text && existing.IsHex == entry.IsHex && existing.LineEnding == entry.LineEnding {
			continue
		}
		if len(next) >= 20 {
			break
		}
		next = append(next, existing)
	}
	a.sendHistory = next
	a.updateButtons()
}

func (a *App) showSendHistory() {
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}
	if len(a.sendHistory) == 0 {
		a.setStatus("暂无发送历史")
		return
	}

	labels := make([]string, 0, len(a.sendHistory))
	indexByLabel := make(map[string]int, len(a.sendHistory))
	for index, entry := range a.sendHistory {
		mode := "TXT"
		if entry.IsHex {
			mode = "HEX"
		}
		suffix := " (" + entry.LineEnding + ")"
		if snapshot, ok := a.currentSnapshot(); ok && snapshot.Kind == nettool.KindMQTT {
			suffix = ""
		}
		label := fmt.Sprintf("%02d  [%s]  %s%s", index+1, mode, truncateRunes(escapePreview(entry.Text), 58), suffix)
		labels = append(labels, label)
		indexByLabel[label] = index
	}

	selected := ""
	var modal *ui.ModalWidget
	list := ui.List(&selected, labels...).ID("historyList")
	list.OnChange(func(value string) {
		index, ok := indexByLabel[value]
		if !ok {
			return
		}
		entry := a.sendHistory[index]
		a.sendHexCheck.SetValue(entry.IsHex)
		a.lineSelect.SetValue(entry.LineEnding)
		target := a.sendArea
		if snapshot, ok := a.currentSnapshot(); ok && snapshot.Kind == nettool.KindMQTT {
			target = a.mqttArea
		}
		target.SetValue(entry.Text)
		modal.Close()
	})
	closeBtn := ui.Button("关闭").OnClick(func() { modal.Close() })

	content := ui.Column(
		ui.Label("发送历史").Class("modalTitle"),
		list,
		ui.Row(closeBtn).Gap(8),
	).Padding(16).Gap(10)
	panel := ui.Label("").ID("historyPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
}

// saveComposer captures the current draft and send options for the active
// session so switching sessions does not leak state across protocols.
func (a *App) saveComposer() {
	if a.current == "" {
		return
	}
	a.composers[a.current] = composerState{
		Text:       a.sendText,
		Hex:        a.sendHex,
		LineEnding: a.sendLineEnding,
		Topic:      a.mqttTopic,
		QoS:        a.mqttQoS,
		Retain:     a.mqttRetain,
	}
}

// restoreComposer loads the saved draft for one session, falling back to the
// session's MQTT defaults on first selection.
func (a *App) restoreComposer(id string, snapshot nettool.SessionSnapshot) {
	state, ok := a.composers[id]
	if !ok {
		state = composerState{LineEnding: "LF", QoS: "0"}
		if snapshot.Kind == nettool.KindMQTT {
			state.Topic = snapshot.MQTT.PubTopic
			state.QoS = strconv.Itoa(int(snapshot.MQTT.QoS))
			state.Retain = snapshot.MQTT.Retain
		}
	}
	a.sendText = state.Text
	if a.sendArea != nil {
		a.sendArea.SetValue(state.Text)
	}
	if a.mqttArea != nil {
		a.mqttArea.SetValue(state.Text)
	}
	a.sendHex = state.Hex
	a.sendHexCheck.SetValue(state.Hex)
	a.sendLineEnding = state.LineEnding
	a.lineSelect.SetValue(state.LineEnding)
	a.mqttTopic = state.Topic
	a.mqttTopicInput.SetValue(state.Topic)
	a.mqttQoS = state.QoS
	a.mqttQoSSelect.SetValue(state.QoS)
	a.mqttRetain = state.Retain
	a.mqttRetainCheck.SetValue(state.Retain)
}

// followLatest turns auto-scroll back on and jumps to the newest message.
func (a *App) followLatest() {
	a.autoScroll = true
	a.autoScrollCheck.SetValue(true)
	a.menuAuto.SetChecked(true)
	a.scrollMessagesToLatest()
}

func lineEndingSuffix(mode string, isHex bool) string {
	switch mode {
	case "LF":
		if isHex {
			return "0A"
		}
		return "\n"
	case "CR":
		if isHex {
			return "0D"
		}
		return "\r"
	case "CRLF":
		if isHex {
			return "0D0A"
		}
		return "\r\n"
	default:
		return ""
	}
}
