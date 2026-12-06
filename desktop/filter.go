package desktop

import (
	"encoding/hex"
	"strings"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

// topicFilterAll is the sentinel "no topic filter" option.
const topicFilterAll = "全部主题"

// recomputeFiltered rebuilds the visible message slice from the full
// in-memory list and the current keyword/direction/topic filter.
func (a *App) recomputeFiltered() {
	query := strings.ToLower(strings.TrimSpace(a.filterText))
	out := make([]nettool.Message, 0, len(a.messages))
	for _, message := range a.messages {
		switch a.filterDirection {
		case "发送":
			if message.Direction != nettool.DirectionSend {
				continue
			}
		case "接收":
			if message.Direction != nettool.DirectionReceive {
				continue
			}
		case "系统":
			if message.Direction != nettool.DirectionSystem {
				continue
			}
		}
		if a.topicFilter != "" && a.topicFilter != topicFilterAll && !nettool.TopicMatches(a.topicFilter, message.Topic) {
			continue
		}
		if query != "" {
			haystack := strings.ToLower(string(message.Data) + " " + hex.EncodeToString(message.Data) + " " + message.Peer + " " + message.Topic)
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		out = append(out, message)
	}
	a.filtered = out
}

// applyFilter applies the current filter. Mirror matches render immediately;
// when a filter is active a background query replaces them with matches from
// the full stored history, so the 2000-row UI mirror never limits search.
func (a *App) applyFilter(resetSelection bool) {
	a.recomputeFiltered()
	if resetSelection {
		a.selectedMessage = nil
		a.updatingMessages = true
		a.messageTable.SetSelected(-1)
		a.updatingMessages = false
	}

	a.filterGen++
	gen := a.filterGen
	filter := a.currentFilter()
	a.pendingFiltered = nil

	if !filter.Active() || a.smoke != nil || a.current == "" {
		a.filterLoading = false
		a.filterTotal = len(a.messages)
		a.rebuildMessages()
		return
	}

	a.filterLoading = true
	a.rebuildMessages()

	id := a.current
	go func() {
		messages, total, err := a.svc.SearchMessages(id, filter, maxSearchRows)
		if err != nil {
			a.post(func() {
				if a.current != id || a.filterGen != gen {
					return
				}
				a.filterLoading = false
				a.filterTotal = len(a.filtered)
				a.setStatus("搜索失败: " + err.Error())
				a.rebuildMessages()
			})
			return
		}
		a.post(func() {
			if a.current != id || a.filterGen != gen {
				return
			}
			a.filtered = messages
			a.filterTotal = total
			for _, message := range a.pendingFiltered {
				if len(a.filtered) >= maxSearchRows {
					break
				}
				if !containsMessage(a.filtered, message) {
					a.filtered = append(a.filtered, message)
				}
			}
			if len(a.filtered) > a.filterTotal {
				a.filterTotal = len(a.filtered)
			}
			a.pendingFiltered = nil
			a.filterLoading = false
			a.rebuildMessages()
		})
	}()
}

// currentFilter translates the toolbar controls into a stored-history filter.
func (a *App) currentFilter() nettool.MessageFilter {
	filter := nettool.MessageFilter{Text: strings.TrimSpace(a.filterText)}
	switch a.filterDirection {
	case "发送":
		filter.Direction = nettool.DirectionSend
	case "接收":
		filter.Direction = nettool.DirectionReceive
	case "系统":
		filter.Direction = nettool.DirectionSystem
	}
	if a.topicFilter != "" && a.topicFilter != topicFilterAll {
		filter.Topic = a.topicFilter
	}
	return filter
}

func (a *App) hasActiveFilter() bool {
	return a.currentFilter().Active()
}

// matchesMessageFilter mirrors the store-side filter for live messages that
// arrive while a full-history result is already displayed.
func matchesMessageFilter(message nettool.Message, filter nettool.MessageFilter) bool {
	if filter.Direction != "" && message.Direction != filter.Direction {
		return false
	}
	if filter.Topic != "" && !nettool.TopicMatches(filter.Topic, message.Topic) {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(filter.Text))
	if query != "" {
		haystack := strings.ToLower(string(message.Data) + " " + hex.EncodeToString(message.Data) + " " + message.Peer + " " + message.Topic)
		if !strings.Contains(haystack, query) {
			return false
		}
	}
	return true
}

func containsMessage(messages []nettool.Message, target nettool.Message) bool {
	for _, message := range messages {
		if sameMessage(message, target) {
			return true
		}
	}
	return false
}

// containsRecentMessage checks only the tail: live messages are appended in
// order, so a query result can only duplicate the newest few rows.
func containsRecentMessage(messages []nettool.Message, target nettool.Message) bool {
	start := len(messages) - 64
	if start < 0 {
		start = 0
	}
	for _, message := range messages[start:] {
		if sameMessage(message, target) {
			return true
		}
	}
	return false
}

func sameMessage(left, right nettool.Message) bool {
	if left.Timestamp != right.Timestamp || left.Direction != right.Direction ||
		left.Peer != right.Peer || left.Topic != right.Topic ||
		left.QoS != right.QoS || left.Retain != right.Retain || left.IsHex != right.IsHex {
		return false
	}
	return string(left.Data) == string(right.Data)
}

// refreshPeerSelect keeps the send-target selector in step with a TCP
// server's attached clients.
func (a *App) refreshPeerSelect(snapshot nettool.SessionSnapshot) {
	if a.peerSelect == nil {
		return
	}
	if snapshot.Kind != nettool.KindTCPServer && snapshot.Kind != nettool.KindUDPServer {
		a.targetLabel = "—"
		a.sendTarget = ""
		a.targetOffline = false
		a.peerSelect.SetOptions("—")
		a.peerSelect.SetValue("—")
		a.peerSelect.SetEnabled(false)
		return
	}

	defaultLabel := "全部客户端"
	if snapshot.Kind == nettool.KindUDPServer {
		defaultLabel = "自动选择"
	}
	options := make([]string, 0, len(snapshot.Peers)+2)
	options = append(options, defaultLabel)
	for _, peer := range snapshot.Peers {
		options = append(options, peer.Remote)
	}

	// A chosen peer that disappears must never silently fall back to
	// broadcasting: keep it visible as offline and disable sending.
	a.peerSelect.SetEnabled(true)
	if a.targetOffline && a.sendTarget != "" && !containsOption(options, a.sendTarget) {
		offline := a.sendTarget + "（已断开）"
		a.peerSelect.SetOptions(append(options, offline)...)
		a.targetLabel = a.sendTarget
		a.peerSelect.SetValue(offline)
		return
	}
	if a.targetOffline && containsOption(options, a.sendTarget) {
		a.targetOffline = false
		a.targetLabel = a.sendTarget
		a.peerSelect.SetOptions(options...)
		a.peerSelect.SetValue(a.sendTarget)
		return
	}

	a.peerSelect.SetOptions(options...)
	a.peerSelect.SetEnabled(true)
	if a.targetLabel == "" {
		a.targetLabel = defaultLabel
	}
	if !containsOption(options, a.targetLabel) {
		if a.sendTarget != "" {
			a.targetOffline = true
			offline := a.sendTarget + "（已断开）"
			a.peerSelect.SetOptions(append(options, offline)...)
			a.targetLabel = a.sendTarget
			a.peerSelect.SetValue(offline)
			a.setStatus("发送目标已断开，请重新选择")
		} else {
			a.targetLabel = defaultLabel
			a.sendTarget = ""
			a.peerSelect.SetValue(defaultLabel)
		}
	}
}

func containsOption(options []string, value string) bool {
	for _, option := range options {
		if option == value {
			return true
		}
	}
	return false
}

// refreshMQTTControls enables the MQTT publish controls only for MQTT
// sessions and the peer selector only for TCP servers.
func (a *App) refreshMQTTControls(snapshot nettool.SessionSnapshot) {
	isMQTT := snapshot.Kind == nettool.KindMQTT
	connected := isMQTT && snapshot.Status == nettool.StatusConnected
	if a.mqttTopicInput != nil {
		a.mqttTopicInput.SetEnabled(isMQTT)
		a.mqttQoSSelect.SetEnabled(isMQTT)
		a.mqttRetainCheck.SetEnabled(isMQTT)
	}
	if a.subBtn != nil {
		a.subBtn.SetEnabled(connected)
	}
	if a.topicSelect != nil {
		a.topicSelect.SetEnabled(isMQTT)
	}
	if a.peerSelect != nil {
		a.peerSelect.SetEnabled(snapshot.Kind == nettool.KindTCPServer || snapshot.Kind == nettool.KindUDPServer)
	}
}

// refreshTopicFilter rebuilds the topic dropdown from the live MQTT
// subscription list. Other session kinds hide the control by disabling it.
func (a *App) refreshTopicFilter(snapshot nettool.SessionSnapshot) {
	if a.topicSelect == nil {
		return
	}
	if snapshot.Kind != nettool.KindMQTT {
		a.topicFilter = topicFilterAll
		a.topicSelect.SetOptions(topicFilterAll)
		a.topicSelect.SetValue(topicFilterAll)
		a.topicSelect.SetEnabled(false)
		return
	}

	options := []string{topicFilterAll}
	seen := map[string]bool{topicFilterAll: true}
	for _, sub := range snapshot.Subscriptions {
		if sub.Topic == "" || seen[sub.Topic] {
			continue
		}
		seen[sub.Topic] = true
		options = append(options, sub.Topic)
	}
	a.topicSelect.SetOptions(options...)

	present := false
	for _, option := range options {
		if option == a.topicFilter {
			present = true
			break
		}
	}
	if !present {
		a.topicFilter = topicFilterAll
	}
	a.topicSelect.SetValue(a.topicFilter)
	a.topicSelect.SetEnabled(true)
}
