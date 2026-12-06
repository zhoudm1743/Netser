package nettool

import "time"

// Kind is the transport a session uses.
type Kind string

const (
	KindTCPClient Kind = "tcpClient"
	KindTCPServer Kind = "tcpServer"
	KindUDPClient Kind = "udpClient"
	KindUDPServer Kind = "udpServer"
	KindSerial    Kind = "serial"
	KindMQTT      Kind = "mqtt"
)

// Status is the live state of one session.
type Status string

const (
	StatusDisconnected Status = "disconnected"
	StatusConnecting   Status = "connecting"
	StatusConnected    Status = "connected"
	StatusListening    Status = "listening"
)

// Direction marks a message as sent or received.
type Direction string

const (
	DirectionSend    Direction = "send"
	DirectionReceive Direction = "receive"
	DirectionSystem  Direction = "system"
)

// SerialConfig carries the serial port parameters.
type SerialConfig struct {
	Port     string  `json:"port"`
	BaudRate int     `json:"baudRate"`
	DataBits int     `json:"dataBits"`
	StopBits float64 `json:"stopBits"`
	Parity   string  `json:"parity"`
}

// Subscription is one live MQTT subscription.
type Subscription struct {
	Topic string `json:"topic"`
	QoS   byte   `json:"qos"`
}

// MQTTConfig carries the MQTT 3.1.1 client parameters.
type MQTTConfig struct {
	Broker       string `json:"broker"`
	Port         int    `json:"port,omitempty"`
	ClientID     string `json:"clientId,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	UseTLS       bool   `json:"useTLS,omitempty"`
	SkipVerify   bool   `json:"skipVerify,omitempty"`
	Topics       string `json:"topics,omitempty"`
	PubTopic     string `json:"pubTopic,omitempty"`
	QoS          byte   `json:"qos,omitempty"`
	Retain       bool   `json:"retain,omitempty"`
	CleanSession bool   `json:"cleanSession,omitempty"`
	KeepAlive    int    `json:"keepAlive,omitempty"`
}

// UDPConfig carries the UDP endpoint parameters. LocalPort 0 binds an
// ephemeral port; RemoteHost/RemotePort are optional and only used as the
// default send target.
type UDPConfig struct {
	LocalPort  int    `json:"localPort,omitempty"`
	RemoteHost string `json:"remoteHost,omitempty"`
	RemotePort int    `json:"remotePort,omitempty"`
}

// SessionConfig is the immutable configuration of a session.
type SessionConfig struct {
	Name          string        `json:"name"`
	Kind          Kind          `json:"kind"`
	Host          string        `json:"host,omitempty"`
	Port          int           `json:"port,omitempty"`
	Timeout       time.Duration `json:"timeout,omitempty"`
	AutoReconnect bool          `json:"autoReconnect,omitempty"`
	Serial        SerialConfig  `json:"serial,omitempty"`
	UDP           UDPConfig     `json:"udp,omitempty"`
	MQTT          MQTTConfig    `json:"mqtt,omitempty"`
}

// SessionSnapshot is a safe copy of a session and its current status.
type SessionSnapshot struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Kind          Kind           `json:"kind"`
	Status        Status         `json:"status"`
	Host          string         `json:"host,omitempty"`
	Port          int            `json:"port,omitempty"`
	Timeout       time.Duration  `json:"timeout,omitempty"`
	AutoReconnect bool           `json:"autoReconnect,omitempty"`
	Serial        SerialConfig   `json:"serial,omitempty"`
	UDP           UDPConfig      `json:"udp,omitempty"`
	MQTT          MQTTConfig     `json:"mqtt,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
	Peers         []PeerInfo     `json:"peers,omitempty"`
	Subscriptions []Subscription `json:"subscriptions,omitempty"`
}

// PeerInfo describes one client attached to a TCP server session.
type PeerInfo struct {
	ID          string `json:"id"`
	Remote      string `json:"remote"`
	ConnectedAt int64  `json:"connectedAt"`
}

// Message is one recorded send or receive event. Data holds the raw wire
// bytes; IsHex only records that the user typed the send payload as hex.
// Peer is the remote address for a TCP server connection; Topic/QoS/Retain
// describe MQTT traffic.
type Message struct {
	Direction Direction `json:"direction"`
	Data      []byte    `json:"data"`
	IsHex     bool      `json:"isHex,omitempty"`
	Peer      string    `json:"peer,omitempty"`
	Topic     string    `json:"topic,omitempty"`
	QoS       byte      `json:"qos,omitempty"`
	Retain    bool      `json:"retain,omitempty"`
	Timestamp int64     `json:"timestamp"`
}

// ByteLength reports the wire length of the message.
func (m Message) ByteLength() int { return len(m.Data) }

// EventKind identifies what an Event reports.
type EventKind uint8

const (
	EventStatus EventKind = iota + 1
	EventMessage
	EventError
	EventCleared
)

// Event is delivered to the UI as sessions change and data arrives.
type Event struct {
	Kind      EventKind
	SessionID string
	Status    Status
	Message   Message
	Err       error
	Context   string
}
