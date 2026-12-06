package desktop

import (
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

func kindLabel(kind nettool.Kind) string {
	switch kind {
	case nettool.KindTCPClient:
		return "TCP 客户端"
	case nettool.KindTCPServer:
		return "TCP 服务端"
	case nettool.KindUDPClient:
		return "UDP 客户端"
	case nettool.KindUDPServer:
		return "UDP 服务端"
	case nettool.KindSerial:
		return "串口"
	case nettool.KindMQTT:
		return "MQTT"
	default:
		return string(kind)
	}
}

func statusLabel(status nettool.Status) string {
	switch status {
	case nettool.StatusDisconnected:
		return "○ 未连接"
	case nettool.StatusConnecting:
		return "◐ 连接中"
	case nettool.StatusConnected:
		return "● 已连接"
	case nettool.StatusListening:
		return "◎ 监听中"
	default:
		return string(status)
	}
}

func directionLabel(direction nettool.Direction) string {
	switch direction {
	case nettool.DirectionSend:
		return "发送"
	case nettool.DirectionSystem:
		return "系统"
	default:
		return "接收"
	}
}

func sessionStatusText(snapshot nettool.SessionSnapshot) string {
	label := statusLabel(snapshot.Status)
	if (snapshot.Kind == nettool.KindTCPServer || snapshot.Kind == nettool.KindUDPServer) && len(snapshot.Peers) > 0 {
		label += fmt.Sprintf(" (%d)", len(snapshot.Peers))
	}
	return label
}

func peerLabel(message nettool.Message) string {
	if message.Topic != "" {
		return message.Topic
	}
	if message.Peer == "" {
		return "-"
	}
	return message.Peer
}

func sessionAddress(snapshot nettool.SessionSnapshot) string {
	switch snapshot.Kind {
	case nettool.KindTCPClient:
		return net.JoinHostPort(snapshot.Host, strconv.Itoa(snapshot.Port))
	case nettool.KindTCPServer:
		return "监听 :" + strconv.Itoa(snapshot.Port)
	case nettool.KindUDPClient:
		return "udp://" + net.JoinHostPort(snapshot.UDP.RemoteHost, strconv.Itoa(snapshot.UDP.RemotePort))
	case nettool.KindUDPServer:
		return "监听 udp :" + strconv.Itoa(snapshot.UDP.LocalPort)
	case nettool.KindSerial:
		return fmt.Sprintf("%s @ %d", snapshot.Serial.Port, snapshot.Serial.BaudRate)
	case nettool.KindMQTT:
		scheme := "mqtt"
		if snapshot.MQTT.UseTLS {
			scheme = "mqtts"
		}
		return fmt.Sprintf("%s://%s:%d", scheme, snapshot.MQTT.Broker, snapshot.MQTT.Port)
	default:
		return ""
	}
}

func formatTimestamp(millis int64, show bool) string {
	if !show || millis <= 0 {
		return ""
	}
	at := time.UnixMilli(millis)
	if at.Format("2006-01-02") == time.Now().Format("2006-01-02") {
		return at.Format("15:04:05.000")
	}
	return at.Format("01-02 15:04:05")
}

func formatPreview(message nettool.Message, hexDisplay bool, max int) string {
	var text string
	if message.IsHex || hexDisplay {
		text = spacedHex(message.Data)
	} else {
		text = escapePreview(safeText(message.Data))
	}
	return truncateRunes(text, max)
}

// formatCellText is the multi-line table cell body: newlines stay visible
// as line breaks while other control characters are escaped.
func formatCellText(message nettool.Message, hexDisplay bool) string {
	if message.IsHex || hexDisplay {
		return truncateRunes(spacedHex(message.Data), 180)
	}
	var b strings.Builder
	for _, r := range safeText(message.Data) {
		switch r {
		case '\n':
			b.WriteByte('\n')
		case '\r':
			b.WriteString("\\r")
		case '\t':
			b.WriteString("    ")
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, "\\x%02x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return compactCell(b.String(), 2, 180)
}

// compactCell keeps table rows scannable: at most maxLines and maxRunes,
// with the full payload still available in the detail dialog.
func compactCell(text string, maxLines, maxRunes int) string {
	lines := strings.Split(text, "\n")
	truncated := false
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		truncated = true
	}
	joined := strings.Join(lines, "\n")
	runes := []rune(joined)
	if len(runes) > maxRunes {
		joined = string(runes[:maxRunes])
		truncated = true
	}
	if truncated {
		joined += "…"
	}
	return joined
}

func spacedHex(data []byte) string {
	encoded := strings.ToUpper(hex.EncodeToString(data))
	var b strings.Builder
	for i := 0; i < len(encoded); i += 2 {
		if i > 0 {
			b.WriteByte(' ')
		}
		end := min(i+2, len(encoded))
		b.WriteString(encoded[i:end])
	}
	return b.String()
}

func formatDetail(message nettool.Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "时间: %s\n", time.UnixMilli(message.Timestamp).Format("2006-01-02 15:04:05.000"))
	fmt.Fprintf(&b, "方向: %s\n", directionLabel(message.Direction))
	if message.Peer != "" {
		fmt.Fprintf(&b, "对端: %s\n", message.Peer)
	}
	if message.Topic != "" {
		fmt.Fprintf(&b, "主题: %s\n", message.Topic)
		fmt.Fprintf(&b, "QoS: %d  Retain: %v\n", message.QoS, message.Retain)
	}
	fmt.Fprintf(&b, "长度: %d 字节\n", message.ByteLength())
	if message.Direction == nettool.DirectionSend {
		mode := "文本"
		if message.IsHex {
			mode = "十六进制"
		}
		fmt.Fprintf(&b, "输入模式: %s\n", mode)
	}

	b.WriteString("\n--- 十六进制 ---\n")
	b.WriteString(hexDump(message.Data))
	b.WriteString("\n--- 文本 ---\n")
	text := safeText(message.Data)
	if len(text) > 65536 {
		text = text[:65536] + "\n…(已截断)"
	}
	b.WriteString(text)
	return b.String()
}

func hexDump(data []byte) string {
	if len(data) == 0 {
		return "(空)\n"
	}
	var b strings.Builder
	for offset := 0; offset < len(data); offset += 16 {
		end := min(offset+16, len(data))
		fmt.Fprintf(&b, "%04X  ", offset)
		for i := offset; i < offset+16; i++ {
			if i < end {
				fmt.Fprintf(&b, "%02X ", data[i])
			} else {
				b.WriteString("   ")
			}
			if i == offset+7 {
				b.WriteByte(' ')
			}
		}
		b.WriteString(" |")
		for i := offset; i < end; i++ {
			if data[i] < 0x20 || data[i] > 0x7e {
				b.WriteByte('.')
			} else {
				b.WriteByte(data[i])
			}
		}
		b.WriteString("|\n")
	}
	return b.String()
}

func safeText(data []byte) string {
	return strings.ToValidUTF8(string(data), "�")
}

func escapePreview(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch r {
		case '\r':
			b.WriteString("\\r")
		case '\n':
			b.WriteString("\\n")
		case '\t':
			b.WriteString("\\t")
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, "\\x%02x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func truncateRunes(value string, max int) string {
	if max <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "…"
}
