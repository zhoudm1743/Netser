package desktop

import (
	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

// layoutMode selects the content tree. A session's kind decides which
// composer and header controls are part of the tree, so irrelevant controls
// (peer selector, line ending, MQTT topic) never appear in other modes.
type layoutMode int

const (
	layoutNone layoutMode = iota
	layoutGeneric
	layoutServer
	layoutUDP
	layoutMQTT
)

func layoutModeFor(kind nettool.Kind) layoutMode {
	switch kind {
	case nettool.KindMQTT:
		return layoutMQTT
	case nettool.KindTCPServer:
		return layoutServer
	case nettool.KindUDPServer:
		return layoutUDP
	default:
		return layoutGeneric
	}
}

// ensureLayout rebuilds the content tree when the session kind changes.
func (a *App) ensureLayout(kind nettool.Kind) {
	if a.win == nil {
		return
	}
	mode := layoutModeFor(kind)
	if mode == a.layoutMode {
		return
	}
	a.layoutMode = mode
	a.win.Content(a.buildContent(mode))
}

func (a *App) buildContent(mode layoutMode) ui.Component {
	addBtn := ui.Button("新建").Class("primary").OnClick(a.showNewSession)

	left := ui.Column(
		ui.Label("会话").ID("panelTitle"),
		ui.Row(addBtn, a.deleteBtn).Gap(8),
		a.sessionTable,
	).Gap(8).ID("sessionSidebar")

	headerChildren := []ui.Component{a.nameLabel, a.metaLabel, a.sessionStatusLabel}
	if mode == layoutServer || mode == layoutUDP {
		headerChildren = append(headerChildren, a.peerSelect)
	}
	headerChildren = append(headerChildren, ui.Spacer(), a.connectBtn, a.darkCheck)
	header := ui.Row(headerChildren...).Gap(10).ID("headerBar")

	toolbar1 := ui.Row(
		a.messageCountLabel,
		ui.Spacer(),
		a.autoScrollCheck,
		a.timestampCheck,
		a.hexCheck,
		a.latestBtn,
		a.detailBtn,
	).Gap(8).ID("messageToolbar")

	filterBtn := ui.Button("筛选").OnClick(func() {
		a.applyFilter(true)
	})
	filterChildren := []ui.Component{a.searchInput, filterBtn, a.directionSelect}
	if mode == layoutMQTT {
		filterChildren = append(filterChildren, a.topicSelect, a.subBtn)
	}
	filterChildren = append(filterChildren, ui.Spacer(), a.exportBtn, a.clearBtn)
	toolbar2 := ui.Row(filterChildren...).Gap(8).ID("messageFilterBar")

	statusBar := ui.Row(
		a.statusLabel,
		ui.Spacer(),
		a.droppedLabel,
		a.mcpStatusLabel,
	).Gap(12).ID("statusBar")

	main := ui.Column(
		header,
		toolbar1,
		toolbar2,
		a.messageTable,
		a.buildComposer(mode),
		ui.Spacer(),
		statusBar,
	).Gap(8).ID("mainPanel")

	return ui.Column(ui.Row(left, main).Gap(10)).Padding(10)
}

// buildComposer assembles the send bar for the current mode. MQTT gets a
// publish panel with explicit topic/QoS/Retain controls and no line-ending
// or peer selector.
func (a *App) buildComposer(mode layoutMode) ui.Component {
	titleRow := ui.Row(
		a.composerTitle,
		ui.Spacer(),
		ui.Label("Ctrl+S").Class("hint"),
	).Gap(8)

	var body ui.Component
	if mode == layoutMQTT {
		a.composerTitle.SetText("MQTT 发布")
		a.sendBtn.SetText("发布")
		body = ui.Column(
			titleRow,
			a.mqttArea,
			ui.Row(
				ui.Label("主题").Class("fieldLabel"),
				a.mqttTopicInput,
				ui.Label("QoS").Class("fieldLabel"),
				a.mqttQoSSelect,
				a.mqttRetainCheck,
				ui.Spacer(),
			).Gap(8),
			ui.Row(
				a.sendHexCheck,
				ui.Spacer(),
				a.historyBtn,
				a.sendBtn,
			).Gap(8),
		).Gap(8).Padding(8)
	} else {
		a.composerTitle.SetText("发送")
		a.sendBtn.SetText("发送")
		body = ui.Column(
			titleRow,
			a.sendArea,
			ui.Row(
				a.sendHexCheck,
				a.lineSelect,
				ui.Spacer(),
			).Gap(8),
			ui.Row(
				ui.Spacer(),
				a.historyBtn,
				a.sendBtn,
			).Gap(8),
		).Gap(8).Padding(8)
	}

	return ui.Stack(
		ui.Label("").ID("composerPanel"),
		body,
	)
}
