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
		directionColor := "#3b82f6"
		if message.Direction == nettool.DirectionReceive {
			directionColor = "#10b981"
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
	a.updatingMessages = false

	a.messageCountLabel.SetText(fmt.Sprintf("消息 %d/%d", len(a.filtered), len(a.messages)))
	if a.autoScroll && len(rows) > 0 {
		a.messageTable.ScrollTo(0, 1e9)
	}
	a.updateButtons()
}
