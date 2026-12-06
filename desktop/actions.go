package desktop

import (
	"fmt"
	"log"
	"strconv"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

func (a *App) refreshSessions() {
	a.sessions = a.svc.List()
	rows := make([][]string, 0, len(a.sessions))
	selected := -1

	for index, snapshot := range a.sessions {
		rows = append(rows, []string{
			truncateRunes(snapshot.Name, 20),
			sessionStatusText(snapshot),
		})
		if snapshot.ID == a.current {
			selected = index
		}
	}

	a.updatingSessions = true
	a.sessionTable.SetRows(rows)
	if selected >= 0 {
		a.sessionTable.SetSelected(selected)
	} else {
		a.sessionTable.SetSelected(-1)
	}
	a.updatingSessions = false

	if a.current != "" && selected < 0 {
		a.current = ""
		a.messages = nil
		a.filtered = nil
		a.loadingHistory = false
		a.pendingLive = nil
		a.rebuildMessages()
	}
	a.updateSessionHeader()
	a.updateButtons()
}

func (a *App) selectSession(id string) {
	if id == "" {
		return
	}
	a.saveComposer()
	a.historyGen++
	gen := a.historyGen
	a.current = id
	a.messages = nil
	a.filtered = nil
	a.pendingLive = nil
	a.selectedMessage = nil
	a.filterTotal = 0
	a.sessionTotal = 0
	a.filterLoading = false
	a.pendingFiltered = nil
	a.filterGen++
	a.loadingHistory = true
	a.filterText = ""
	a.appliedQuery = ""
	a.filterDirection = "全部"
	a.topicFilter = topicFilterAll
	if a.searchInput != nil {
		a.searchInput.SetValue("")
	}
	if a.directionSelect != nil {
		a.directionSelect.SetValue("全部")
	}
	if a.topicSelect != nil {
		a.topicSelect.SetValue(topicFilterAll)
	}
	a.rebuildMessages()
	a.updateSessionHeader()
	a.updateButtons()
	a.setStatus("就绪")
	if snapshot, ok := a.findSnapshot(id); ok {
		a.refreshMQTTControls(snapshot)
		a.restoreComposer(id, snapshot)
	}

	go func() {
		messages, err := a.svc.Recent(id, historyLimit)
		if err != nil {
			log.Printf("读取历史失败: %v", err)
			a.postStatus("读取历史失败: " + err.Error())
			a.post(func() {
				if a.historyGen == gen {
					a.loadingHistory = false
				}
			})
			return
		}
		total, countErr := a.svc.CountMessages(id, nettool.MessageFilter{})
		if countErr != nil {
			log.Printf("统计消息失败: %v", countErr)
		}
		a.post(func() {
			if a.current != id || a.historyGen != gen {
				return
			}
			a.messages = append(messages, a.pendingLive...)
			a.pendingLive = nil
			a.sessionTotal = total
			if a.sessionTotal < len(a.messages) {
				a.sessionTotal = len(a.messages)
			}
			a.loadingHistory = false
			a.recomputeFiltered()
			a.rebuildMessages()
		})
	}()
}

func (a *App) updateSessionHeader() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.ensureLayout("")
		a.nameLabel.SetText("未选择会话")
		a.metaLabel.SetText("")
		a.sessionStatusLabel.SetText("")
		a.refreshPeerSelect(nettool.SessionSnapshot{})
		a.refreshMQTTControls(nettool.SessionSnapshot{})
		a.refreshTopicFilter(nettool.SessionSnapshot{})
		return
	}
	a.ensureLayout(snapshot.Kind)
	a.nameLabel.SetText(truncateRunes(snapshot.Name, 32))
	a.metaLabel.SetText(truncateRunes(kindLabel(snapshot.Kind)+" · "+sessionAddress(snapshot), 48))
	a.sessionStatusLabel.SetText(sessionStatusText(snapshot))
	a.refreshPeerSelect(snapshot)
	a.refreshMQTTControls(snapshot)
	a.refreshTopicFilter(snapshot)
}

func (a *App) updateButtons() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.connectBtn.SetText("连接")
		a.connectBtn.SetEnabled(false)
		if a.menuConnect != nil {
			a.menuConnect.SetText("连接")
			a.menuConnect.SetEnabled(false)
		}
		if a.menuSubscribe != nil {
			a.menuSubscribe.SetEnabled(false)
		}
		a.deleteBtn.SetEnabled(false)
		a.clearBtn.SetEnabled(false)
		a.exportBtn.SetEnabled(false)
		a.sendBtn.SetEnabled(false)
		a.detailBtn.SetEnabled(false)
		a.historyBtn.SetEnabled(len(a.sendHistory) > 0)
		a.latestBtn.SetEnabled(false)
		a.peerSelect.SetEnabled(false)
		return
	}

	switch snapshot.Status {
	case nettool.StatusConnected:
		a.connectBtn.SetText("断开")
		if a.menuConnect != nil {
			a.menuConnect.SetText("断开")
		}
	case nettool.StatusListening:
		a.connectBtn.SetText("停止监听")
		if a.menuConnect != nil {
			a.menuConnect.SetText("停止监听")
		}
	default:
		a.connectBtn.SetText("连接")
		if a.menuConnect != nil {
			a.menuConnect.SetText("连接")
		}
	}
	if a.menuConnect != nil {
		a.menuConnect.SetEnabled(snapshot.Status != nettool.StatusConnecting)
	}
	canSend := snapshot.Status == nettool.StatusConnected
	if snapshot.Kind == nettool.KindTCPServer || snapshot.Kind == nettool.KindUDPServer {
		canSend = len(snapshot.Peers) > 0
	}
	if a.targetOffline {
		canSend = false
	}

	a.connectBtn.SetEnabled(snapshot.Status != nettool.StatusConnecting)
	a.deleteBtn.SetEnabled(true)
	a.clearBtn.SetEnabled(len(a.messages) > 0)
	a.exportBtn.SetEnabled(len(a.messages) > 0)
	a.sendBtn.SetEnabled(canSend)
	a.historyBtn.SetEnabled(len(a.sendHistory) > 0)
	a.latestBtn.SetEnabled(len(a.filtered) > 0)
	a.peerSelect.SetEnabled(snapshot.Kind == nettool.KindTCPServer || snapshot.Kind == nettool.KindUDPServer)
	if a.menuSubscribe != nil {
		a.menuSubscribe.SetEnabled(snapshot.Kind == nettool.KindMQTT && snapshot.Status == nettool.StatusConnected)
	}

	selected := a.messageTable.Selected()
	a.detailBtn.SetEnabled(selected >= 0 && selected < len(a.filtered))
}

func (a *App) onSessionSelect(index int) {
	if a.updatingSessions {
		return
	}
	if index < 0 || index >= len(a.sessions) {
		return
	}
	a.selectSession(a.sessions[index].ID)
}

func (a *App) onMessageSelect(index int) {
	if a.updatingMessages {
		return
	}
	if index >= 0 && index < len(a.filtered) {
		message := a.filtered[index]
		a.selectedMessage = &message
	} else {
		a.selectedMessage = nil
	}
	a.detailBtn.SetEnabled(index >= 0 && index < len(a.filtered))
}

func (a *App) toggleConnect() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	if snapshot.Status == nettool.StatusConnected || snapshot.Status == nettool.StatusListening {
		a.disconnectCurrent()
		return
	}
	a.connectCurrent()
}

func (a *App) connectCurrent() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		return
	}
	id := snapshot.ID
	a.manualDisconnect[id] = false
	a.cancelReconnect(id)
	a.setStatus("正在连接 " + snapshot.Name + "…")
	go func() {
		if err := a.svc.Connect(id); err != nil {
			log.Printf("连接失败: %v", err)
			a.postStatus(err.Error())
			a.postNotify(err.Error(), ui.MessageError)
			return
		}
		if snapshot.Kind == nettool.KindTCPServer {
			a.postStatus(fmt.Sprintf("正在监听 :%d", snapshot.Port))
		} else if snapshot.Kind == nettool.KindUDPServer {
			a.postStatus(fmt.Sprintf("正在监听 UDP :%d", snapshot.UDP.LocalPort))
		} else {
			a.postStatus("已连接: " + snapshot.Name)
		}
	}()
}

func (a *App) disconnectCurrent() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		return
	}
	id := snapshot.ID
	a.manualDisconnect[id] = true
	a.cancelReconnect(id)
	go func() {
		if err := a.svc.Disconnect(id); err != nil {
			log.Printf("断开失败: %v", err)
			a.postStatus(err.Error())
			a.postNotify(err.Error(), ui.MessageError)
			return
		}
		a.postStatus("已断开: " + snapshot.Name)
	}()
}

func (a *App) confirmRemove() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	name := snapshot.Name
	id := snapshot.ID
	removeIndex := -1
	for index, existing := range a.sessions {
		if existing.ID == id {
			removeIndex = index
			break
		}
	}
	a.showConfirm("删除会话", fmt.Sprintf("确定删除会话 %q？该会话的消息记录也会删除。", name), "删除会话", func() {
		a.manualDisconnect[id] = true
		a.cancelReconnect(id)
		if err := a.svc.Remove(id); err != nil {
			a.serviceError("删除失败", err)
			return
		}
		a.forgetReconnect(id)
		delete(a.composers, id)
		if a.current == id {
			a.current = ""
			a.messages = nil
			a.filtered = nil
			a.loadingHistory = false
			a.pendingLive = nil
			a.rebuildMessages()
		}
		a.refreshSessions()
		if a.current == "" && len(a.sessions) > 0 {
			next := removeIndex
			if next >= len(a.sessions) {
				next = len(a.sessions) - 1
			}
			if next < 0 {
				next = 0
			}
			a.selectSession(a.sessions[next].ID)
		}
		a.setStatus("已删除会话: " + name)
		if a.smoke == nil {
			a.persistSessions()
		}
	})
}

func (a *App) clearMessages() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	if len(a.messages) == 0 {
		a.setStatus("没有可清空的消息")
		return
	}
	a.showConfirm("清空消息", "确定清空当前会话的所有消息？", "清空消息", func() {
		a.doClearMessages(snapshot.ID)
	})
}

func (a *App) doClearMessages(id string) {
	if err := a.svc.Clear(id); err != nil {
		a.serviceError("清空失败", err)
		return
	}
	if a.current == id {
		a.messages = nil
		a.filtered = nil
		a.selectedMessage = nil
		a.filterTotal = 0
		a.sessionTotal = 0
		a.pendingFiltered = nil
		a.filterLoading = false
		a.rebuildMessages()
	}
	a.setStatus("消息已清空")
}

func (a *App) sendMessage() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	if a.targetOffline {
		a.setStatus("发送目标已断开，请重新选择")
		return
	}
	canSend := snapshot.Status == nettool.StatusConnected
	if snapshot.Kind == nettool.KindTCPServer || snapshot.Kind == nettool.KindUDPServer {
		canSend = len(snapshot.Peers) > 0
	}
	if !canSend {
		a.setStatus("连接未建立，无法发送")
		return
	}

	source := a.sendArea
	if snapshot.Kind == nettool.KindMQTT {
		source = a.mqttArea
	}
	text := source.Value()
	raw := text
	isHex := a.sendHex
	lineEnding := a.sendLineEnding
	if snapshot.Kind == nettool.KindMQTT {
		lineEnding = "无换行"
	}
	text += lineEndingSuffix(lineEnding, isHex)
	if text == "" && snapshot.Kind != nettool.KindMQTT {
		a.setStatus("请输入要发送的数据")
		return
	}

	id := snapshot.ID
	if snapshot.Kind == nettool.KindMQTT {
		topic := a.mqttTopicInput.Value()
		qosValue, _ := strconv.Atoi(a.mqttQoS)
		retain := a.mqttRetain
		a.setStatus("正在发布…")
		go func() {
			if err := a.svc.Publish(id, topic, text, isHex, byte(qosValue), retain); err != nil {
				log.Printf("发布失败: %v", err)
				a.postStatus(err.Error())
				a.postNotify(err.Error(), ui.MessageError)
				return
			}
			a.post(func() {
				a.addSendHistory(sendRecord{Text: raw, IsHex: isHex, LineEnding: lineEnding})
				source.SetValue("")
				a.setStatus("已发布")
			})
		}()
		return
	}

	target := ""
	if snapshot.Kind == nettool.KindTCPServer || snapshot.Kind == nettool.KindUDPServer {
		target = a.sendTarget
	}
	a.setStatus("正在发送…")
	go func() {
		if err := a.svc.SendTo(id, target, text, isHex); err != nil {
			log.Printf("发送失败: %v", err)
			a.postStatus(err.Error())
			a.postNotify(err.Error(), ui.MessageError)
			return
		}
		a.post(func() {
			a.addSendHistory(sendRecord{Text: raw, IsHex: isHex, LineEnding: lineEnding})
			source.SetValue("")
			a.setStatus("已发送")
		})
	}()
}

func (a *App) scrollMessagesToLatest() {
	if a.messageTable == nil || len(a.filtered) == 0 {
		return
	}
	a.messageTable.ScrollTo(0, 1e9)
}

func (a *App) selectByID(id string) {
	index := -1
	for i, snapshot := range a.sessions {
		if snapshot.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	a.updatingSessions = true
	a.sessionTable.SetSelected(index)
	a.updatingSessions = false
	a.selectSession(id)
}

func (a *App) duplicateSession() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	cfg := nettool.SessionConfig{
		Name:          snapshot.Name + " 副本",
		Kind:          snapshot.Kind,
		Host:          snapshot.Host,
		Port:          snapshot.Port,
		Timeout:       snapshot.Timeout,
		AutoReconnect: snapshot.AutoReconnect,
		Serial:        snapshot.Serial,
		UDP:           snapshot.UDP,
		MQTT:          snapshot.MQTT,
	}
	if cfg.Kind == nettool.KindMQTT {
		// Reusing a Client ID makes two live sessions kick each other.
		cfg.MQTT.ClientID = ""
	}
	if _, err := a.createSession(cfg); err != nil {
		a.serviceError("复制会话失败", err)
		return
	}
	if cfg.Kind == nettool.KindMQTT {
		a.setStatus("已复制会话（已为新 MQTT 会话生成 Client ID）: " + snapshot.Name)
		return
	}
	a.setStatus("已复制会话: " + snapshot.Name)
}

func (a *App) createSession(cfg nettool.SessionConfig) (nettool.SessionSnapshot, error) {
	snapshot, err := a.svc.Create(cfg)
	if err != nil {
		return nettool.SessionSnapshot{}, err
	}
	a.refreshSessions()
	a.selectByID(snapshot.ID)
	a.setStatus("已创建会话: " + snapshot.Name)
	if a.smoke == nil {
		a.persistSessions()
	}
	return snapshot, nil
}
