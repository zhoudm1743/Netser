// Package mcpserver exposes the live nettool service as an MCP server over
// Streamable HTTP (and the legacy SSE transport) on a local port.
package mcpserver

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zhoudm1743/Netser/internal/nettool"
)

// Server owns the HTTP listener and the MCP protocol handler.
type Server struct {
	http   *http.Server
	addr   string
	mcpURL string
}

// Start binds addr (for example 127.0.0.1:8756) and serves MCP at /mcp and
// the legacy SSE transport at /sse. Requests must present the token as
// "Authorization: Bearer <token>". Use port 0 to pick a free port.
func Start(svc *nettool.Service, addr, version, token string) (*Server, error) {
	if svc == nil {
		return nil, errors.New("nettool service is nil")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("MCP token 不能为空")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("监听 MCP 端口失败: %w", err)
	}

	core := newCoreServer(svc, version)
	streamable := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return core },
		&mcp.StreamableHTTPOptions{SessionTimeout: 30 * time.Minute},
	)
	sse := mcp.NewSSEHandler(func(*http.Request) *mcp.Server { return core }, nil)

	mux := http.NewServeMux()
	mux.Handle("/mcp", requireToken(token, streamable))
	mux.Handle("/sse", requireToken(token, sse))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "Netser MCP server\nStreamable HTTP: %s\nSSE: /sse\nAuthorization: Bearer <token>\n", mcpURL(listener.Addr().String()))
	})

	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("MCP 服务停止: %v", err)
		}
	}()

	return &Server{
		http:   httpServer,
		addr:   listener.Addr().String(),
		mcpURL: mcpURL(listener.Addr().String()),
	}, nil
}

// Addr is the actual listen address, with the bound port when 0 was used.
func (s *Server) Addr() string { return s.addr }

// URL is the Streamable HTTP endpoint an agent should connect to.
func (s *Server) URL() string { return s.mcpURL }

// Close shuts down the HTTP server and its sessions.
func (s *Server) Close() error {
	if s == nil || s.http == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.http.Shutdown(ctx)
}

// requireToken rejects requests without the exact bearer token. The token is
// compared in constant time so a wrong value does not leak its prefix.
func requireToken(token string, next http.Handler) http.Handler {
	expected := []byte(strings.TrimSpace(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(value, "Bearer ") {
			value = strings.TrimSpace(strings.TrimPrefix(value, "Bearer "))
		} else {
			value = strings.TrimSpace(r.Header.Get("X-Netser-Token"))
		}
		if subtle.ConstantTimeCompare([]byte(value), expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="netser"`)
			http.Error(w, "missing or invalid MCP token", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func mcpURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr + "/mcp"
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/mcp"
}

func newCoreServer(svc *nettool.Service, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "netser",
		Version: version,
	}, &mcp.ServerOptions{
		Instructions: "Netser 网络调试工具。会话 ID 通过 netser_list_sessions 获取；创建后先 netser_connect，再收发数据。MQTT 使用 netser_publish/netser_subscribe，其他协议使用 netser_send，并用 netser_recent_messages 轮询接收内容。",
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_list_sessions",
		Description: "列出 Netser 中所有会话，包括 ID、类型、状态、地址、对端和 MQTT 订阅。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listSessionsOutput, error) {
		snapshots := svc.List()
		out := listSessionsOutput{Sessions: make([]sessionInfo, 0, len(snapshots))}
		for _, snapshot := range snapshots {
			out.Sessions = append(out.Sessions, toSessionInfo(snapshot))
		}
		out.Count = len(out.Sessions)
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_get_session",
		Description: "读取一个会话的详细信息，包括状态、对端和 MQTT 订阅。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionIDInput) (*mcp.CallToolResult, sessionOutput, error) {
		snapshot, err := findSession(svc, input.SessionID)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		return nil, sessionOutput{Session: toSessionInfo(snapshot)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_create_session",
		Description: "创建会话。kind 支持 tcpClient、tcpServer、udpClient、udpServer、serial、mqtt。创建后会话处于未连接状态，需要再调用 netser_connect。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input createSessionInput) (*mcp.CallToolResult, sessionOutput, error) {
		cfg, err := input.config()
		if err != nil {
			return nil, sessionOutput{}, err
		}
		snapshot, err := svc.Create(cfg)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		return nil, sessionOutput{Session: toSessionInfo(snapshot)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_connect",
		Description: "连接会话。TCP 服务端开始监听，UDP 服务端绑定端口，MQTT 连接 Broker 并订阅初始主题。可能阻塞到超时时间。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionIDInput) (*mcp.CallToolResult, sessionOutput, error) {
		if _, err := findSession(svc, input.SessionID); err != nil {
			return nil, sessionOutput{}, err
		}
		if err := svc.Connect(input.SessionID); err != nil {
			return nil, sessionOutput{}, err
		}
		snapshot, err := findSession(svc, input.SessionID)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		return nil, sessionOutput{Session: toSessionInfo(snapshot)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_disconnect",
		Description: "断开会话并释放连接、监听端口或 UDP 套接字。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionIDInput) (*mcp.CallToolResult, sessionOutput, error) {
		if _, err := findSession(svc, input.SessionID); err != nil {
			return nil, sessionOutput{}, err
		}
		if err := svc.Disconnect(input.SessionID); err != nil {
			return nil, sessionOutput{}, err
		}
		snapshot, err := findSession(svc, input.SessionID)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		return nil, sessionOutput{Session: toSessionInfo(snapshot)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_remove_session",
		Description: "删除会话及其消息历史。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionIDInput) (*mcp.CallToolResult, okOutput, error) {
		if err := svc.Remove(input.SessionID); err != nil {
			return nil, okOutput{}, err
		}
		return nil, okOutput{OK: true}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_send",
		Description: "向 TCP 客户端、TCP 服务端、UDP 或串口会话发送数据。MQTT 请改用 netser_publish。hex=true 时 data 按十六进制解析。TCP 服务端 target 为空表示广播给全部客户端；UDP 服务端 target 为空表示最近对端。line_ending 支持 none、lf、cr、crlf。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sendInput) (*mcp.CallToolResult, sessionOutput, error) {
		snapshot, err := findSession(svc, input.SessionID)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		if snapshot.Kind == nettool.KindMQTT {
			return nil, sessionOutput{}, errors.New("MQTT 会话请使用 netser_publish")
		}
		data := input.Data + lineEnding(input.LineEnding, input.Hex)
		if err := svc.SendTo(input.SessionID, input.Target, data, input.Hex); err != nil {
			return nil, sessionOutput{}, err
		}
		snapshot, err = findSession(svc, input.SessionID)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		return nil, sessionOutput{Session: toSessionInfo(snapshot)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_publish",
		Description: "MQTT 发布消息。topic 为空时使用会话的默认发布主题；qos 取 0、1、2；retain 控制保留消息。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input publishInput) (*mcp.CallToolResult, sessionOutput, error) {
		if _, err := findSession(svc, input.SessionID); err != nil {
			return nil, sessionOutput{}, err
		}
		qos := byte(0)
		if input.QoS >= 1 && input.QoS <= 2 {
			qos = byte(input.QoS)
		}
		if err := svc.Publish(input.SessionID, input.Topic, input.Data, input.Hex, qos, input.Retain); err != nil {
			return nil, sessionOutput{}, err
		}
		snapshot, err := findSession(svc, input.SessionID)
		if err != nil {
			return nil, sessionOutput{}, err
		}
		return nil, sessionOutput{Session: toSessionInfo(snapshot)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_subscribe",
		Description: "为已连接的 MQTT 会话新增订阅主题。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input subscribeInput) (*mcp.CallToolResult, subscriptionsOutput, error) {
		qos := byte(0)
		if input.QoS >= 1 && input.QoS <= 2 {
			qos = byte(input.QoS)
		}
		if err := svc.Subscribe(input.SessionID, input.Topic, qos); err != nil {
			return nil, subscriptionsOutput{}, err
		}
		subs, err := svc.Subscriptions(input.SessionID)
		if err != nil {
			return nil, subscriptionsOutput{}, err
		}
		return nil, subscriptionsOutput{Subscriptions: toSubscriptionInfos(subs)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_unsubscribe",
		Description: "取消 MQTT 会话的一个订阅主题。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input subscribeInput) (*mcp.CallToolResult, subscriptionsOutput, error) {
		if err := svc.Unsubscribe(input.SessionID, input.Topic); err != nil {
			return nil, subscriptionsOutput{}, err
		}
		subs, err := svc.Subscriptions(input.SessionID)
		if err != nil {
			return nil, subscriptionsOutput{}, err
		}
		return nil, subscriptionsOutput{Subscriptions: toSubscriptionInfos(subs)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_list_subscriptions",
		Description: "列出 MQTT 会话当前的订阅主题。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionIDInput) (*mcp.CallToolResult, subscriptionsOutput, error) {
		subs, err := svc.Subscriptions(input.SessionID)
		if err != nil {
			return nil, subscriptionsOutput{}, err
		}
		return nil, subscriptionsOutput{Subscriptions: toSubscriptionInfos(subs)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_recent_messages",
		Description: "读取会话最近的收发消息（按时间正序）。limit 默认 50，最大 1000。数据同时返回文本和十六进制。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input recentMessagesInput) (*mcp.CallToolResult, messagesOutput, error) {
		limit := input.Limit
		if limit <= 0 {
			limit = 50
		}
		if limit > 1000 {
			limit = 1000
		}
		messages, err := svc.Recent(input.SessionID, limit)
		if err != nil {
			return nil, messagesOutput{}, err
		}
		out := messagesOutput{Messages: make([]messageInfo, 0, len(messages)), Count: len(messages)}
		for _, message := range messages {
			out.Messages = append(out.Messages, toMessageInfo(message))
		}
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "netser_clear_messages",
		Description: "清空一个会话的消息历史。",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionIDInput) (*mcp.CallToolResult, okOutput, error) {
		if err := svc.Clear(input.SessionID); err != nil {
			return nil, okOutput{}, err
		}
		return nil, okOutput{OK: true}, nil
	})

	return server
}

func findSession(svc *nettool.Service, id string) (nettool.SessionSnapshot, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nettool.SessionSnapshot{}, errors.New("session_id 不能为空")
	}
	for _, snapshot := range svc.List() {
		if snapshot.ID == id {
			return snapshot, nil
		}
	}
	return nettool.SessionSnapshot{}, fmt.Errorf("会话不存在: %s", id)
}

func lineEnding(mode string, isHex bool) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "lf":
		if isHex {
			return "0A"
		}
		return "\n"
	case "cr":
		if isHex {
			return "0D"
		}
		return "\r"
	case "crlf":
		if isHex {
			return "0D0A"
		}
		return "\r\n"
	default:
		return ""
	}
}

func toSubscriptionInfos(subs []nettool.Subscription) []subscriptionInfo {
	out := make([]subscriptionInfo, 0, len(subs))
	for _, sub := range subs {
		out = append(out, subscriptionInfo{Topic: sub.Topic, QoS: int(sub.QoS)})
	}
	return out
}

func toSessionInfo(snapshot nettool.SessionSnapshot) sessionInfo {
	info := sessionInfo{
		ID:             snapshot.ID,
		Name:           snapshot.Name,
		Kind:           string(snapshot.Kind),
		KindLabel:      kindLabel(snapshot.Kind),
		Status:         string(snapshot.Status),
		StatusLabel:    statusLabel(snapshot.Status),
		AutoReconnect:  snapshot.AutoReconnect,
		Address:        address(snapshot),
		TimeoutSeconds: snapshot.Timeout.Seconds(),
		CreatedAt:      snapshot.CreatedAt.Format(time.RFC3339),
	}
	switch snapshot.Kind {
	case nettool.KindTCPClient, nettool.KindTCPServer:
		info.Host = snapshot.Host
		info.Port = snapshot.Port
	case nettool.KindSerial:
		info.Serial = &serialInfo{
			Port:     snapshot.Serial.Port,
			BaudRate: snapshot.Serial.BaudRate,
			DataBits: snapshot.Serial.DataBits,
			StopBits: snapshot.Serial.StopBits,
			Parity:   snapshot.Serial.Parity,
		}
	case nettool.KindUDPClient, nettool.KindUDPServer:
		info.UDP = &udpInfo{
			LocalPort:  snapshot.UDP.LocalPort,
			RemoteHost: snapshot.UDP.RemoteHost,
			RemotePort: snapshot.UDP.RemotePort,
		}
	case nettool.KindMQTT:
		hasPassword := snapshot.MQTT.Password != ""
		info.MQTT = &mqttInfo{
			Broker:       snapshot.MQTT.Broker,
			Port:         snapshot.MQTT.Port,
			ClientID:     snapshot.MQTT.ClientID,
			Username:     snapshot.MQTT.Username,
			HasPassword:  hasPassword,
			UseTLS:       snapshot.MQTT.UseTLS,
			SkipVerify:   snapshot.MQTT.SkipVerify,
			Topics:       snapshot.MQTT.Topics,
			PubTopic:     snapshot.MQTT.PubTopic,
			QoS:          int(snapshot.MQTT.QoS),
			Retain:       snapshot.MQTT.Retain,
			CleanSession: snapshot.MQTT.CleanSession,
			KeepAlive:    snapshot.MQTT.KeepAlive,
		}
	}
	if len(snapshot.Peers) > 0 {
		info.Peers = make([]peerInfo, 0, len(snapshot.Peers))
		for _, peer := range snapshot.Peers {
			info.Peers = append(info.Peers, peerInfo{
				ID:          peer.ID,
				Remote:      peer.Remote,
				ConnectedAt: time.UnixMilli(peer.ConnectedAt).Format(time.RFC3339),
			})
		}
	}
	if len(snapshot.Subscriptions) > 0 {
		info.Subscriptions = toSubscriptionInfos(snapshot.Subscriptions)
	}
	return info
}

func toMessageInfo(message nettool.Message) messageInfo {
	return messageInfo{
		TimestampMillis: message.Timestamp,
		Time:            time.UnixMilli(message.Timestamp).Format("2006-01-02 15:04:05.000"),
		Direction:       string(message.Direction),
		Peer:            message.Peer,
		Topic:           message.Topic,
		QoS:             int(message.QoS),
		Retain:          message.Retain,
		Bytes:           message.ByteLength(),
		Text:            strings.ToValidUTF8(string(message.Data), "�"),
		Hex:             strings.ToUpper(hex.EncodeToString(message.Data)),
	}
}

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
		return "未连接"
	case nettool.StatusConnecting:
		return "连接中"
	case nettool.StatusConnected:
		return "已连接"
	case nettool.StatusListening:
		return "监听中"
	default:
		return string(status)
	}
}

func address(snapshot nettool.SessionSnapshot) string {
	switch snapshot.Kind {
	case nettool.KindTCPClient:
		return net.JoinHostPort(snapshot.Host, fmt.Sprintf("%d", snapshot.Port))
	case nettool.KindTCPServer:
		return fmt.Sprintf("监听 :%d", snapshot.Port)
	case nettool.KindUDPClient:
		return "udp://" + net.JoinHostPort(snapshot.UDP.RemoteHost, fmt.Sprintf("%d", snapshot.UDP.RemotePort))
	case nettool.KindUDPServer:
		return fmt.Sprintf("udp://*:%d", snapshot.UDP.LocalPort)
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
