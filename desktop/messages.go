package desktop

import (
	"fmt"
	"strconv"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

func (a *App) rebuildMessages() {
	rows := make([][]ui.TableCell, 0, len(a.filtered))
	for _, message := range a.filtered {
		directionColor := "#6b7280"
		switch message.Direction {
		case nettool.DirectionSend:
			directionColor = "#1d4ed8"
		case nettool.DirectionReceive:
			directionColor = "#047857"
		}
		rows = append(rows, []ui.TableCell{
			{Text: formatTimestamp(message.Timestamp, a.showTimestamp)},
			{Runs: []ui.TextRun{{Text: directionLabel(message.Direction), Color: directionColor}}},
			{Text: peerLabel(message)},
			{Text: strconv.Itoa(message.ByteLength())},
			{Text: formatCellText(message, a.hexDisplay)},
		})
	}

	a.updatingMessages = true
	a.messageTable.SetCells(rows)
	// Keep the selected message selected after the row set changes. Row
	// indices alone are not stable when a filter or the live window changes.
	next := -1
	if a.selectedMessage != nil {
		for index, message := range a.filtered {
			if sameMessage(message, *a.selectedMessage) {
				next = index
				break
			}
		}
		if next < 0 {
			a.selectedMessage = nil
		}
	}
	a.messageTable.SetSelected(next)
	a.updatingMessages = false

	a.updateMessageCountLabel()
	if a.droppedLabel != nil {
		if dropped := a.svc.Dropped(); dropped > 0 {
			a.droppedLabel.SetText(fmt.Sprintf("已丢弃 %d 条", dropped))
		} else {
			a.droppedLabel.SetText("")
		}
	}
	if a.autoScroll && len(rows) > 0 {
		a.messageTable.ScrollTo(0, 1e9)
	}
	a.updateButtons()
}

func (a *App) updateMessageCountLabel() {
	switch {
	case a.filterLoading:
		a.messageCountLabel.SetText(fmt.Sprintf("搜索中… 显示 %d", len(a.filtered)))
	case a.hasActiveFilter():
		total := a.filterTotal
		if total < len(a.filtered) {
			total = len(a.filtered)
		}
		if total > len(a.filtered) {
			a.messageCountLabel.SetText(fmt.Sprintf("筛选 %d/%d", len(a.filtered), total))
		} else {
			a.messageCountLabel.SetText(fmt.Sprintf("筛选 %d", len(a.filtered)))
		}
	default:
		total := a.sessionTotal
		if total < len(a.messages) {
			total = len(a.messages)
		}
		if total > len(a.messages) {
			a.messageCountLabel.SetText(fmt.Sprintf("镜像 %d/共 %d", len(a.messages), total))
		} else {
			a.messageCountLabel.SetText(fmt.Sprintf("消息 %d", len(a.messages)))
		}
	}
}
