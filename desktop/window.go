package desktop

import (
	"strings"

	"github.com/zhoudm1743/meltemi/ui"
)

// buildWindow composes the workbench layout: a narrow session sidebar, the
// message log in the center, and a persistent composer at the bottom.
func (a *App) buildWindow() {
	// Sorting stays off: Selected() is used as an index into a.filtered and
	// a.sessions, so the tables must keep insertion order.
	a.sessionTable = ui.Table([]string{"会话", "状态"}, nil).
		ID("sessionTable").
		Widths(160, 0).
		Sortable(false).
		ColumnsResizable(false).
		OnSelect(a.onSessionSelect)

	a.messageTable = ui.TableCells([]string{"时间", "方向", "对端/主题", "字节", "内容"}, nil).
		ID("messageTable").
		Widths(110, 64, 130, 56, 0).
		Sortable(false).
		ColumnsResizable(true).
		WrapCells(true).
		OnSelect(a.onMessageSelect)

	sessionConnect := ui.MenuItem("连接 / 断开")
	sessionConnect.OnClick(func() {
		sessionConnect.SetChecked(false)
		a.toggleConnect()
	})
	sessionDuplicate := ui.MenuItem("复制会话")
	sessionDuplicate.OnClick(func() {
		sessionDuplicate.SetChecked(false)
		a.duplicateSession()
	})
	sessionReconnect := ui.MenuItem("自动重连")
	sessionReconnect.OnClick(func() {
		sessionReconnect.SetChecked(false)
		a.toggleAutoReconnect()
	})
	sessionDelete := ui.MenuItem("删除会话")
	sessionDelete.OnClick(func() {
		sessionDelete.SetChecked(false)
		a.confirmRemove()
	})
	sessionClear := ui.MenuItem("清空消息")
	sessionClear.OnClick(func() {
		sessionClear.SetChecked(false)
		a.clearMessages()
	})
	sessionMenu := ui.Menu("", sessionConnect, sessionReconnect, sessionDuplicate, ui.MenuSeparator(), sessionDelete, sessionClear)
	a.sessionTable.OnContextMenu(func(row, column int, at ui.Point) {
		if row < 0 {
			return
		}
		if snapshot, ok := a.currentSnapshot(); ok {
			sessionReconnect.SetChecked(snapshot.AutoReconnect)
		} else {
			sessionReconnect.SetChecked(false)
		}
		a.win.ShowContextMenu(sessionMenu, at)
	})

	messageDetail := ui.MenuItem("查看详情")
	messageDetail.OnClick(func() {
		messageDetail.SetChecked(false)
		a.showMessageDetail()
	})
	messageExport := ui.MenuItem("导出全部消息…")
	messageExport.OnClick(func() {
		messageExport.SetChecked(false)
		a.exportMessages()
	})
	messageExportFiltered := ui.MenuItem("导出筛选结果…")
	messageExportFiltered.OnClick(func() {
		messageExportFiltered.SetChecked(false)
		a.exportFiltered()
	})
	messageClear := ui.MenuItem("清空当前会话消息")
	messageClear.OnClick(func() {
		messageClear.SetChecked(false)
		a.clearMessages()
	})
	messageMenu := ui.Menu("", messageDetail, messageExport, messageExportFiltered, ui.MenuSeparator(), messageClear)
	a.messageTable.OnContextMenu(func(row, column int, at ui.Point) {
		if row < 0 {
			return
		}
		a.win.ShowContextMenu(messageMenu, at)
	})

	a.nameLabel = ui.Label("未选择会话").ID("sessionName")
	a.metaLabel = ui.Label("").ID("sessionMeta")
	a.sessionStatusLabel = ui.Label("").ID("sessionStatus")
	a.messageCountLabel = ui.Label("消息 0/0").ID("messageCount")
	a.statusLabel = ui.Label("就绪").ID("statusLine")
	a.droppedLabel = ui.Label("").ID("droppedLine")
	a.mcpStatusLabel = ui.Label("").ID("mcpLine")
	a.composerTitle = ui.Label("发送").ID("composerTitle")

	a.sendArea = ui.TextArea(&a.sendText).
		ID("sendArea").
		Placeholder("输入要发送的数据；十六进制模式可输入 48 65 6C 6C 6F")
	a.mqttArea = ui.TextArea(&a.sendText).
		ID("mqttArea").
		Placeholder("输入要发布的 Payload；留空可发送零长度消息，配合 Retain 可清除保留消息")

	a.connectBtn = ui.Button("连接").Class("primary").OnClick(a.toggleConnect)
	a.deleteBtn = ui.Button("删除").Class("danger").OnClick(a.confirmRemove)
	a.clearBtn = ui.Button("清空").OnClick(a.clearMessages)
	a.exportBtn = ui.Button("导出全部").OnClick(a.exportMessages)
	a.sendBtn = ui.Button("发送").Class("primary").OnClick(a.sendMessage)
	a.detailBtn = ui.Button("详情").OnClick(a.showMessageDetail)
	a.historyBtn = ui.Button("历史").OnClick(a.showSendHistory)
	a.latestBtn = ui.Button("跳到最新").OnClick(a.followLatest)
	a.subBtn = ui.Button("订阅").OnClick(a.showSubscriptions)
	a.sendHexCheck = ui.Checkbox("十六进制", &a.sendHex)
	a.lineSelect = ui.Select(&a.sendLineEnding, "无换行", "LF", "CR", "CRLF").Class("lineEnding")
	a.peerSelect = ui.Select(&a.targetLabel, "默认连接").Class("peerSelect").OnChange(func(value string) {
		if strings.HasSuffix(value, "（已断开）") {
			a.sendTarget = strings.TrimSuffix(value, "（已断开）")
			a.targetLabel = a.sendTarget
			a.targetOffline = true
			return
		}
		if value == "全部客户端" || value == "默认连接" || value == "自动选择" || value == "—" {
			a.targetLabel = value
			a.sendTarget = ""
			a.targetOffline = false
			return
		}
		a.targetLabel = value
		a.sendTarget = value
		a.targetOffline = false
	})
	a.mqttTopicInput = ui.Input(&a.mqttTopic).Class("mqttTopic").Placeholder("发布主题")
	a.mqttQoSSelect = ui.Select(&a.mqttQoS, "0", "1", "2").Class("qosSelect")
	a.mqttRetainCheck = ui.Checkbox("Retain", &a.mqttRetain)
	a.searchInput = ui.Input(&a.filterText).Class("searchInput").Placeholder("搜索消息…")
	a.directionSelect = ui.Select(&a.filterDirection, "全部", "发送", "接收", "系统").Class("directionSelect").OnChange(func(string) {
		a.applyFilter(true)
	})
	a.topicSelect = ui.Select(&a.topicFilter, topicFilterAll).Class("topicSelect").OnChange(func(string) {
		a.applyFilter(true)
	})

	a.autoScrollCheck = ui.Checkbox("自动滚动", &a.autoScroll).OnChange(func(value bool) {
		a.autoScroll = value
		if a.menuAuto != nil {
			a.menuAuto.SetChecked(value)
		}
		if value {
			a.scrollMessagesToLatest()
		}
	})
	a.timestampCheck = ui.Checkbox("显示时间", &a.showTimestamp).OnChange(func(value bool) {
		a.showTimestamp = value
		if a.menuTimestamp != nil {
			a.menuTimestamp.SetChecked(value)
		}
		a.rebuildMessages()
	})
	a.hexCheck = ui.Checkbox("十六进制显示", &a.hexDisplay).OnChange(func(value bool) {
		a.hexDisplay = value
		if a.menuHex != nil {
			a.menuHex.SetChecked(value)
		}
		a.rebuildMessages()
	})
	a.darkCheck = ui.Checkbox("深色模式", &a.darkMode).OnChange(func(value bool) {
		a.setDarkMode(value)
	})

	newItem := ui.MenuItem("新建会话").Shortcut(ui.ModCtrl, 'n')
	newItem.OnClick(func() {
		newItem.SetChecked(false)
		a.showNewSession()
	})
	subItem := ui.MenuItem("订阅管理…")
	subItem.OnClick(func() {
		subItem.SetChecked(false)
		a.showSubscriptions()
	})
	a.menuSubscribe = subItem
	duplicateItem := ui.MenuItem("复制会话")
	duplicateItem.OnClick(func() {
		duplicateItem.SetChecked(false)
		a.duplicateSession()
	})
	connectItem := ui.MenuItem("连接").Shortcut(ui.ModCtrl, 'k')
	connectItem.OnClick(func() {
		connectItem.SetChecked(false)
		a.toggleConnect()
	})
	a.menuConnect = connectItem
	deleteItem := ui.MenuItem("删除会话").Shortcut(ui.ModCtrl|ui.ModShift, 'd')
	deleteItem.OnClick(func() {
		deleteItem.SetChecked(false)
		a.confirmRemove()
	})
	clearItem := ui.MenuItem("清空消息").Shortcut(ui.ModCtrl|ui.ModShift, 'l')
	clearItem.OnClick(func() {
		clearItem.SetChecked(false)
		a.clearMessages()
	})
	sendItem := ui.MenuItem("发送").Shortcut(ui.ModCtrl, 's')
	sendItem.OnClick(func() {
		sendItem.SetChecked(false)
		a.sendMessage()
	})
	exportItem := ui.MenuItem("导出全部消息…").Shortcut(ui.ModCtrl|ui.ModShift, 'e')
	exportItem.OnClick(func() {
		exportItem.SetChecked(false)
		a.exportMessages()
	})
	quitItem := ui.MenuItem("退出").Shortcut(ui.ModCtrl, 'q').OnClick(func() { a.uiApp.Quit() })

	latestItem := ui.MenuItem("跳到最新").Shortcut(ui.ModCtrl, 'e')
	latestItem.OnClick(func() {
		latestItem.SetChecked(false)
		a.followLatest()
	})
	historyItem := ui.MenuItem("发送历史…").Shortcut(ui.ModCtrl|ui.ModShift, 'h')
	historyItem.OnClick(func() {
		historyItem.SetChecked(false)
		a.showSendHistory()
	})
	filterItem := ui.MenuItem("应用筛选").Shortcut(ui.ModCtrl|ui.ModShift, 'f')
	filterItem.OnClick(func() {
		filterItem.SetChecked(false)
		a.applyFilter(true)
	})

	a.menuAuto = ui.MenuItem("自动滚动").SetChecked(a.autoScroll)
	a.menuAuto.OnClick(func() {
		a.autoScroll = a.menuAuto.Checked()
		a.autoScrollCheck.SetValue(a.autoScroll)
	})
	a.menuTimestamp = ui.MenuItem("显示时间").SetChecked(a.showTimestamp)
	a.menuTimestamp.OnClick(func() {
		a.showTimestamp = a.menuTimestamp.Checked()
		a.timestampCheck.SetValue(a.showTimestamp)
	})
	a.menuHex = ui.MenuItem("十六进制显示").SetChecked(a.hexDisplay)
	a.menuHex.OnClick(func() {
		a.hexDisplay = a.menuHex.Checked()
		a.hexCheck.SetValue(a.hexDisplay)
	})
	a.menuDark = ui.MenuItem("深色模式").SetChecked(a.darkMode)
	a.menuDark.OnClick(func() {
		a.setDarkMode(a.menuDark.Checked())
	})
	mcpItem := ui.MenuItem("MCP 服务…")
	mcpItem.OnClick(func() {
		mcpItem.SetChecked(false)
		a.showMCPConfig()
	})
	aboutItem := ui.MenuItem("关于 Netser")
	aboutItem.OnClick(func() {
		aboutItem.SetChecked(false)
		a.showAbout()
	})

	menus := []*ui.MenuModel{
		ui.Menu("文件", newItem, exportItem, ui.MenuSeparator(), quitItem),
		ui.Menu("会话", duplicateItem, connectItem, deleteItem, clearItem, ui.MenuSeparator(), sendItem, historyItem, subItem),
		ui.Menu("视图", a.menuAuto, a.menuTimestamp, a.menuHex, ui.MenuSeparator(), latestItem, filterItem, ui.MenuSeparator(), a.menuDark),
		ui.Menu("帮助", mcpItem, aboutItem),
	}

	width, height := 1180, 780
	if a.settings.WindowWidth >= 1040 && a.settings.WindowHeight >= 700 {
		width, height = a.settings.WindowWidth, a.settings.WindowHeight
	}
	a.win = a.uiApp.Window("Netser "+Version).Size(width, height).MinSize(1040, 700)
	if a.icon != nil {
		a.win.Icon(a.icon)
	}
	a.win.OnResize(a.onWindowResize).MenuBar(menus...)
	a.ensureLayout("")

	a.detailBtn.SetEnabled(false)
	a.sendBtn.SetEnabled(false)
	a.deleteBtn.SetEnabled(false)
	a.clearBtn.SetEnabled(false)
	a.exportBtn.SetEnabled(false)
	a.connectBtn.SetEnabled(false)
	a.historyBtn.SetEnabled(false)
	a.latestBtn.SetEnabled(false)
	a.peerSelect.SetEnabled(false)
}
