package desktop

import (
	"fmt"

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
		label := fmt.Sprintf("%02d  [%s]  %s  (%s)", index+1, mode, truncateRunes(escapePreview(entry.Text), 52), entry.LineEnding)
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
		a.sendArea.SetValue(entry.Text)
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
