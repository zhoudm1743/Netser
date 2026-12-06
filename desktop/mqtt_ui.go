package desktop

import (
	"strconv"
	"strings"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

// showSubscriptions opens the live subscription manager for one MQTT
// session: list, add and remove topics without reconnecting.
func (a *App) showSubscriptions() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	if snapshot.Kind != nettool.KindMQTT {
		a.setStatus("只有 MQTT 会话支持订阅管理")
		return
	}
	if snapshot.Status != nettool.StatusConnected {
		a.setStatus("请先连接 MQTT Broker")
		return
	}
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}

	id := snapshot.ID
	topic := ""
	qos := "0"
	topicInput := ui.Input(&topic).Class("field").Placeholder("例如 sensors/+/temperature")
	qosSelect := ui.Select(&qos, "0", "1", "2").Class("fieldNarrow")
	formStatus := ui.Label("").Class("formStatus")

	table := ui.Table([]string{"主题", "QoS"}, nil).
		ID("subTable").
		Widths(520, 0).
		Sortable(false)
	var unsubscribeBtn *ui.ButtonWidget

	refresh := func() {
		subs, err := a.svc.Subscriptions(id)
		if err != nil {
			formStatus.SetText(err.Error())
			return
		}
		rows := make([][]string, 0, len(subs))
		for _, sub := range subs {
			rows = append(rows, []string{sub.Topic, strconv.Itoa(int(sub.QoS))})
		}
		table.SetRows(rows)
		table.SetSelected(-1)
		if unsubscribeBtn != nil {
			unsubscribeBtn.SetEnabled(false)
		}
		if len(rows) == 0 {
			formStatus.SetText("暂无订阅；在上方输入主题并点击订阅")
		}
	}

	refresh()

	subscribeBtn := ui.Button("订阅").Class("primary")
	subscribeBtn.OnClick(func() {
		target := strings.TrimSpace(topic)
		if target == "" {
			formStatus.SetText("请输入订阅主题")
			return
		}
		qosValue, _ := strconv.Atoi(qos)
		formStatus.SetText("正在订阅 " + target + " …")
		go func() {
			err := a.svc.Subscribe(id, target, byte(qosValue))
			a.post(func() {
				if err != nil {
					formStatus.SetText(err.Error())
					return
				}
				refresh()
				a.refreshSessions()
				a.setStatus("已订阅: " + target)
				formStatus.SetText("已订阅 " + target)
			})
		}()
	})

	unsubscribeBtn = ui.Button("取消订阅").Class("danger")
	unsubscribeBtn.SetEnabled(false)
	table.OnSelect(func(index int) {
		unsubscribeBtn.SetEnabled(index >= 0)
	})
	unsubscribeBtn.OnClick(func() {
		index := table.Selected()
		subs, err := a.svc.Subscriptions(id)
		if err != nil {
			formStatus.SetText(err.Error())
			return
		}
		if index < 0 || index >= len(subs) {
			formStatus.SetText("请先选择要取消的订阅")
			return
		}
		target := subs[index].Topic
		formStatus.SetText("正在取消 " + target + " …")
		go func() {
			err := a.svc.Unsubscribe(id, target)
			a.post(func() {
				if err != nil {
					formStatus.SetText(err.Error())
					return
				}
				refresh()
				a.refreshSessions()
				a.setStatus("已取消订阅: " + target)
				formStatus.SetText("已取消订阅 " + target)
			})
		}()
	})

	var modal *ui.ModalWidget
	closeBtn := ui.Button("关闭")
	closeBtn.OnClick(func() { modal.Close() })

	content := ui.Column(
		ui.Label("订阅管理").Class("modalTitle"),
		ui.Row(
			ui.Column(
				ui.Label("主题").Class("fieldLabel"),
				topicInput,
			).Gap(3),
			ui.Column(
				ui.Label("QoS").Class("fieldLabel"),
				qosSelect,
			).Gap(3),
			subscribeBtn,
		).Gap(8),
		table,
		ui.Row(
			unsubscribeBtn,
			closeBtn,
		).Gap(8),
		formStatus,
	).Padding(16).Gap(10)

	panel := ui.Label("").ID("subscriptionPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
}
