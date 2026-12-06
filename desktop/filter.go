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
		}
		if a.topicFilter != "" && a.topicFilter != topicFilterAll && !topicMatches(a.topicFilter, message.Topic) {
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

// applyFilter applies the current filter and optionally clears the selection.
func (a *App) applyFilter(resetSelection bool) {
	a.recomputeFiltered()
	if resetSelection {
		a.updatingMessages = true
		a.messageTable.SetSelected(-1)
		a.updatingMessages = false
	}
	a.rebuildMessages()
}

// topicMatches reports whether an MQTT topic matches a subscription
// filter, including the + (one level) and # (remaining levels) wildcards.
func topicMatches(filter, topic string) bool {
	if filter == topic {
		return true
	}
	filterLevels := strings.Split(filter, "/")
	topicLevels := strings.Split(topic, "/")
	for index, level := range filterLevels {
		if level == "#" {
			return true
		}
		if index >= len(topicLevels) {
			return false
		}
		if level == "+" {
			continue
		}
		if level != topicLevels[index] {
			return false
		}
	}
	return len(filterLevels) == len(topicLevels)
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
