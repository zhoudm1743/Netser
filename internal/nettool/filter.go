package nettool

import "strings"

// MessageFilter selects messages from a session's stored history. Empty
// fields mean "no restriction"; Topic is an MQTT filter and supports the
// usual + and # wildcards.
type MessageFilter struct {
	Text      string
	Direction Direction
	Topic     string
}

// Active reports whether the filter narrows the session at all.
func (f MessageFilter) Active() bool {
	return strings.TrimSpace(f.Text) != "" || f.Direction != "" || f.Topic != ""
}

// TopicMatches reports whether an MQTT topic matches a subscription filter,
// including the + (one level) and # (remaining levels) wildcards.
func TopicMatches(filter, topic string) bool {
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
