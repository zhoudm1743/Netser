package mcpserver

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

type sessionIDInput struct {
	SessionID string `json:"session_id" jsonschema:"会话 ID，可通过 netser_list_sessions 获取"`
}

type createSessionInput struct {
	Name              string  `json:"name" jsonschema:"会话名称"`
	Kind              string  `json:"kind" jsonschema:"会话类型：tcpClient、tcpServer、udpClient、udpServer、serial、mqtt"`
	Host              string  `json:"host,omitempty" jsonschema:"TCP 客户端远端主机"`
	Port              int     `json:"port,omitempty" jsonschema:"TCP 客户端远端端口或 TCP 服务端监听端口"`
	TimeoutSeconds    int     `json:"timeout_seconds,omitempty" jsonschema:"连接超时秒数，默认 5"`
	LocalPort         int     `json:"local_port,omitempty" jsonschema:"UDP 本地端口；0 表示自动，UDP 服务端必须指定监听端口"`
	RemoteHost        string  `json:"remote_host,omitempty" jsonschema:"UDP 客户端远端主机"`
	RemotePort        int     `json:"remote_port,omitempty" jsonschema:"UDP 客户端远端端口"`
	SerialPort        string  `json:"serial_port,omitempty" jsonschema:"串口设备路径，例如 /dev/ttyUSB0 或 COM3"`
	BaudRate          int     `json:"baud_rate,omitempty" jsonschema:"串口波特率，默认 9600"`
	DataBits          int     `json:"data_bits,omitempty" jsonschema:"串口数据位，默认 8"`
	StopBits          float64 `json:"stop_bits,omitempty" jsonschema:"串口停止位，默认 1"`
	Parity            string  `json:"parity,omitempty" jsonschema:"串口校验位：none、odd、even"`
	Broker            string  `json:"broker,omitempty" jsonschema:"MQTT Broker 主机"`
	MQTTPort          int     `json:"mqtt_port,omitempty" jsonschema:"MQTT 端口，默认 1883；TLS 默认 8883"`
	AutoReconnect     bool    `json:"auto_reconnect,omitempty" jsonschema:"断线后自动重连（TCP 客户端、串口、MQTT）"`
	MQTTClientID      string  `json:"mqtt_client_id,omitempty" jsonschema:"MQTT Client ID，留空自动生成"`
	MQTTUsername      string  `json:"mqtt_username,omitempty" jsonschema:"MQTT 用户名"`
	MQTTPassword      string  `json:"mqtt_password,omitempty" jsonschema:"MQTT 密码"`
	Topics            string  `json:"topics,omitempty" jsonschema:"MQTT 初始订阅主题，逗号分隔"`
	PubTopic          string  `json:"pub_topic,omitempty" jsonschema:"MQTT 默认发布主题"`
	QoS               int     `json:"qos,omitempty" jsonschema:"MQTT QoS：0、1、2"`
	Retain            bool    `json:"retain,omitempty" jsonschema:"MQTT 保留消息"`
	UseTLS            bool    `json:"use_tls,omitempty" jsonschema:"MQTT 使用 TLS"`
	SkipVerify        bool    `json:"skip_verify,omitempty" jsonschema:"MQTT 跳过证书校验"`
	PersistentSession bool    `json:"persistent_session,omitempty" jsonschema:"true 表示 MQTT 持久会话（关闭 Clean Session）；默认 false 即 Clean Session"`
}

type sendInput struct {
	SessionID  string `json:"session_id" jsonschema:"会话 ID"`
	Data       string `json:"data" jsonschema:"要发送的数据；hex 开启时按十六进制解析"`
	Hex        bool   `json:"hex,omitempty" jsonschema:"data 是否为十六进制"`
	Target     string `json:"target,omitempty" jsonschema:"TCP 服务端目标对端地址；留空表示广播全部。UDP 服务端留空表示最近对端"`
	LineEnding string `json:"line_ending,omitempty" jsonschema:"追加的行尾：none、lf、cr、crlf"`
}

type publishInput struct {
	SessionID string `json:"session_id" jsonschema:"MQTT 会话 ID"`
	Data      string `json:"data" jsonschema:"消息内容；hex 开启时按十六进制解析"`
	Hex       bool   `json:"hex,omitempty" jsonschema:"data 是否为十六进制"`
	Topic     string `json:"topic,omitempty" jsonschema:"发布主题；留空使用会话默认发布主题"`
	QoS       int    `json:"qos,omitempty" jsonschema:"QoS：0、1、2"`
	Retain    bool   `json:"retain,omitempty" jsonschema:"保留消息"`
}

type subscribeInput struct {
	SessionID string `json:"session_id" jsonschema:"MQTT 会话 ID"`
	Topic     string `json:"topic" jsonschema:"订阅主题，支持 + 和 # 通配符"`
	QoS       int    `json:"qos,omitempty" jsonschema:"订阅 QoS：0、1、2"`
}

type recentMessagesInput struct {
	SessionID string `json:"session_id" jsonschema:"会话 ID"`
	Limit     int    `json:"limit,omitempty" jsonschema:"最多返回多少条，默认 50，最大 1000"`
}

type listSessionsOutput struct {
	Count    int           `json:"count"`
	Sessions []sessionInfo `json:"sessions"`
}

type sessionOutput struct {
	Session sessionInfo `json:"session"`
}

type okOutput struct {
	OK bool `json:"ok"`
}

type subscriptionsOutput struct {
	Subscriptions []subscriptionInfo `json:"subscriptions"`
}

type messagesOutput struct {
	Count    int           `json:"count"`
	Messages []messageInfo `json:"messages"`
}

type sessionInfo struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	Kind           string             `json:"kind"`
	KindLabel      string             `json:"kind_label"`
	Status         string             `json:"status"`
	StatusLabel    string             `json:"status_label"`
	AutoReconnect  bool               `json:"auto_reconnect,omitempty"`
	Address        string             `json:"address,omitempty"`
	Host           string             `json:"host,omitempty"`
	Port           int                `json:"port,omitempty"`
	TimeoutSeconds float64            `json:"timeout_seconds,omitempty"`
	CreatedAt      string             `json:"created_at,omitempty"`
	UDP            *udpInfo           `json:"udp,omitempty"`
	Serial         *serialInfo        `json:"serial,omitempty"`
	MQTT           *mqttInfo          `json:"mqtt,omitempty"`
	Peers          []peerInfo         `json:"peers,omitempty"`
	Subscriptions  []subscriptionInfo `json:"subscriptions,omitempty"`
}

type udpInfo struct {
	LocalPort  int    `json:"local_port"`
	RemoteHost string `json:"remote_host,omitempty"`
	RemotePort int    `json:"remote_port,omitempty"`
}

type serialInfo struct {
	Port     string  `json:"port"`
	BaudRate int     `json:"baud_rate"`
	DataBits int     `json:"data_bits"`
	StopBits float64 `json:"stop_bits"`
	Parity   string  `json:"parity"`
}

type mqttInfo struct {
	Broker       string `json:"broker"`
	Port         int    `json:"port"`
	ClientID     string `json:"client_id,omitempty"`
	Username     string `json:"username,omitempty"`
	HasPassword  bool   `json:"has_password"`
	UseTLS       bool   `json:"use_tls"`
	SkipVerify   bool   `json:"skip_verify"`
	Topics       string `json:"topics,omitempty"`
	PubTopic     string `json:"pub_topic,omitempty"`
	QoS          int    `json:"qos"`
	Retain       bool   `json:"retain"`
	CleanSession bool   `json:"clean_session"`
	KeepAlive    int    `json:"keep_alive"`
}

type peerInfo struct {
	ID          string `json:"id"`
	Remote      string `json:"remote"`
	ConnectedAt string `json:"connected_at,omitempty"`
}

type subscriptionInfo struct {
	Topic string `json:"topic"`
	QoS   int    `json:"qos"`
}

type messageInfo struct {
	TimestampMillis int64  `json:"timestamp_ms"`
	Time            string `json:"time"`
	Direction       string `json:"direction"`
	Peer            string `json:"peer,omitempty"`
	Topic           string `json:"topic,omitempty"`
	QoS             int    `json:"qos,omitempty"`
	Retain          bool   `json:"retain,omitempty"`
	Bytes           int    `json:"bytes"`
	Text            string `json:"text"`
	Hex             string `json:"hex"`
}

func (in createSessionInput) config() (nettool.SessionConfig, error) {
	kind, err := parseKind(in.Kind)
	if err != nil {
		return nettool.SessionConfig{}, err
	}
	cfg := nettool.SessionConfig{
		Name:          strings.TrimSpace(in.Name),
		Kind:          kind,
		AutoReconnect: in.AutoReconnect,
	}
	if in.TimeoutSeconds > 0 {
		cfg.Timeout = time.Duration(in.TimeoutSeconds) * time.Second
	}
	switch kind {
	case nettool.KindTCPClient:
		cfg.Host = in.Host
		cfg.Port = in.Port
	case nettool.KindTCPServer:
		cfg.Port = in.Port
	case nettool.KindUDPClient:
		cfg.UDP = nettool.UDPConfig{
			LocalPort:  in.LocalPort,
			RemoteHost: in.RemoteHost,
			RemotePort: in.RemotePort,
		}
	case nettool.KindUDPServer:
		cfg.UDP = nettool.UDPConfig{LocalPort: in.LocalPort}
	case nettool.KindSerial:
		cfg.Serial = nettool.SerialConfig{
			Port:     in.SerialPort,
			BaudRate: in.BaudRate,
			DataBits: in.DataBits,
			StopBits: in.StopBits,
			Parity:   in.Parity,
		}
	case nettool.KindMQTT:
		qos := byte(0)
		if in.QoS >= 1 && in.QoS <= 2 {
			qos = byte(in.QoS)
		}
		cfg.MQTT = nettool.MQTTConfig{
			Broker:       in.Broker,
			Port:         in.MQTTPort,
			ClientID:     in.MQTTClientID,
			Username:     in.MQTTUsername,
			Password:     in.MQTTPassword,
			UseTLS:       in.UseTLS,
			SkipVerify:   in.SkipVerify,
			Topics:       in.Topics,
			PubTopic:     in.PubTopic,
			QoS:          qos,
			Retain:       in.Retain,
			CleanSession: !in.PersistentSession,
			KeepAlive:    30,
		}
	}
	return cfg, nil
}

func parseKind(value string) (nettool.Kind, error) {
	key := strings.ToLower(strings.TrimSpace(value))
	key = strings.NewReplacer(" ", "", "_", "", "-", "").Replace(key)
	switch key {
	case "tcpclient", "tcp客户端":
		return nettool.KindTCPClient, nil
	case "tcpserver", "tcp服务端":
		return nettool.KindTCPServer, nil
	case "udpclient", "udp客户端":
		return nettool.KindUDPClient, nil
	case "udpserver", "udp服务端":
		return nettool.KindUDPServer, nil
	case "serial", "串口":
		return nettool.KindSerial, nil
	case "mqtt":
		return nettool.KindMQTT, nil
	case "":
		return "", errors.New("kind 不能为空")
	default:
		return "", fmt.Errorf("不支持的 kind: %s（可用 tcpClient、tcpServer、udpClient、udpServer、serial、mqtt）", value)
	}
}
