package nettool

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Service owns every session, its transport and its message history. All
// exported methods are safe to call from any goroutine; the UI normally
// runs blocking calls (connect, send) in a worker goroutine.
type Service struct {
	mu       sync.RWMutex
	sessions map[string]*sessionState
	order    []string

	events *eventSink
	store  *messageStore

	closed atomic.Bool
}

var idSequence atomic.Uint64

// New creates a service with a fresh, app-lifetime message store.
func New() (*Service, error) {
	store, err := newMessageStore()
	if err != nil {
		return nil, err
	}
	return &Service{
		sessions: make(map[string]*sessionState),
		events:   newEventSink(4096),
		store:    store,
	}, nil
}

// Events is the bounded channel the UI consumes. Events are dropped rather
// than blocking a transport when the UI cannot keep up.
func (s *Service) Events() <-chan Event { return s.events.ch }

// Dropped reports how many events were discarded because the UI queue was
// full.
func (s *Service) Dropped() uint64 { return s.events.dropped.Load() }

// List returns every session in creation order with its live status.
func (s *Service) List() []SessionSnapshot {
	s.mu.RLock()
	states := make([]*sessionState, 0, len(s.order))
	for _, id := range s.order {
		if state, ok := s.sessions[id]; ok {
			states = append(states, state)
		}
	}
	s.mu.RUnlock()

	out := make([]SessionSnapshot, 0, len(states))
	for _, state := range states {
		out = append(out, state.snapshot())
	}
	return out
}

// Create validates and registers a new disconnected session.
func (s *Service) Create(cfg SessionConfig) (SessionSnapshot, error) {
	cfg, err := normalizeConfig(cfg)
	if err != nil {
		return SessionSnapshot{}, err
	}
	id := nextID(cfg.Kind)
	state := newSessionState(id, cfg, time.Now())

	s.mu.Lock()
	s.sessions[id] = state
	s.order = append(s.order, id)
	s.mu.Unlock()

	s.emitStatus(state, StatusDisconnected)
	return state.snapshot(), nil
}

// Connect starts the transport for one session. TCP dialing and serial open
// may block up to the configured timeout.
func (s *Service) Connect(id string) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}

	epoch, ok := state.beginConnect()
	if !ok {
		return fmt.Errorf("会话正在连接或已连接")
	}
	s.emitStatus(state, StatusConnecting)

	cfg := state.config()
	switch cfg.Kind {
	case KindTCPClient:
		address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
		conn, err := net.DialTimeout("tcp", address, cfg.Timeout)
		if err != nil {
			return s.abortConnect(state, epoch, fmt.Errorf("连接失败: %w", err))
		}
		if !state.commitClient(epoch, conn) {
			conn.Close()
			return fmt.Errorf("连接已取消")
		}
		s.emitStatus(state, StatusConnected)
		s.note(state, address, "已连接 "+address)
		go s.readLoop(state, epoch, conn, "", "", false)

	case KindTCPServer:
		listener, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.Port))
		if err != nil {
			return s.abortConnect(state, epoch, fmt.Errorf("监听失败: %w", err))
		}
		if !state.commitListener(epoch, listener) {
			listener.Close()
			return fmt.Errorf("监听已取消")
		}
		s.emitStatus(state, StatusListening)
		s.note(state, "", fmt.Sprintf("开始监听 :%d", cfg.Port))
		go s.acceptLoop(state, epoch, listener)

	case KindUDPClient, KindUDPServer:
		return s.connectUDP(state, epoch, cfg)

	case KindSerial:
		port, err := openSerialPort(cfg.Serial)
		if err != nil {
			return s.abortConnect(state, epoch, fmt.Errorf("打开串口失败: %w", err))
		}
		if !state.commitClient(epoch, port) {
			port.Close()
			return fmt.Errorf("连接已取消")
		}
		s.emitStatus(state, StatusConnected)
		s.note(state, cfg.Serial.Port, fmt.Sprintf("串口已打开: %s @ %d", cfg.Serial.Port, cfg.Serial.BaudRate))
		go s.readLoop(state, epoch, port, "", "", false)

	case KindMQTT:
		if err := s.checkMQTTClientID(state, cfg.MQTT.ClientID); err != nil {
			return s.abortConnect(state, epoch, err)
		}
		return s.connectMQTT(state, epoch, cfg)

	default:
		return s.abortConnect(state, epoch, fmt.Errorf("不支持的会话类型"))
	}
	return nil
}

func (s *Service) abortConnect(state *sessionState, epoch uint64, err error) error {
	if state.failConnect(epoch) {
		s.note(state, "", "连接失败: "+err.Error())
		s.emitStatus(state, StatusDisconnected)
	}
	return err
}

// checkMQTTClientID stops two live sessions in this process from sharing a
// Client ID, which makes brokers kick one of them.
func (s *Service) checkMQTTClientID(state *sessionState, clientID string) error {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, other := range s.sessions {
		if id == state.id {
			continue
		}
		cfg := other.config()
		if cfg.Kind != KindMQTT || strings.TrimSpace(cfg.MQTT.ClientID) != clientID {
			continue
		}
		status := other.currentStatus()
		if status == StatusConnected || status == StatusConnecting {
			return fmt.Errorf("Client ID %q 已被会话 %q 使用", clientID, cfg.Name)
		}
	}
	return nil
}

// Disconnect closes the live transport and returns the session to the
// disconnected state.
func (s *Service) Disconnect(id string) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	resources, changed := state.stop()
	if resources.conn != nil {
		resources.conn.Close()
	}
	if resources.listener != nil {
		resources.listener.Close()
	}
	if resources.udp != nil {
		resources.udp.Close()
	}
	for _, peer := range resources.peers {
		peer.Close()
	}
	if resources.mqtt != nil {
		resources.mqtt.Disconnect(250)
	}
	if changed {
		kind := state.config().Kind
		switch kind {
		case KindTCPClient:
			s.note(state, "", "已断开")
		case KindSerial:
			s.note(state, "", "串口已关闭")
		case KindTCPServer:
			s.note(state, "", "已停止监听")
		case KindUDPClient, KindUDPServer:
			s.note(state, "", "UDP 已关闭")
		case KindMQTT:
			s.note(state, "", "MQTT 已断开")
		}
	}
	// Emit the manual marker even when the session was already disconnected,
	// so the UI can cancel a pending auto-reconnect timer.
	s.events.emit(Event{Kind: EventStatus, SessionID: state.id, Status: StatusDisconnected, Context: "manual"})
	return nil
}

// Remove disconnects a session, drops it from the list and deletes its
// message history.
func (s *Service) Remove(id string) error {
	s.mu.Lock()
	state := s.sessions[id]
	if state == nil {
		s.mu.Unlock()
		return fmt.Errorf("会话不存在")
	}
	delete(s.sessions, id)
	for i, existing := range s.order {
		if existing == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	s.mu.Unlock()

	s.events.emit(Event{Kind: EventStatus, SessionID: id, Status: StatusDisconnected})
	resources, _ := state.stop()
	if resources.conn != nil {
		resources.conn.Close()
	}
	if resources.listener != nil {
		resources.listener.Close()
	}
	if resources.udp != nil {
		resources.udp.Close()
	}
	for _, peer := range resources.peers {
		peer.Close()
	}
	if resources.mqtt != nil {
		resources.mqtt.Disconnect(250)
	}
	if err := s.store.Delete(id); err != nil {
		log.Printf("删除会话 %s 的消息失败: %v", id, err)
	}
	return nil
}

// Send is the single-connection convenience form of SendTo.
func (s *Service) Send(id, input string, isHex bool) error {
	return s.SendTo(id, "", input, isHex)
}

// SendTo encodes and writes one payload. For a TCP server an empty target
// sends to every attached client; otherwise target is a peer remote address.
func (s *Service) SendTo(id, target, input string, isHex bool) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	payload, err := decodePayload(input, isHex)
	if err != nil {
		return err
	}

	switch state.config().Kind {
	case KindTCPClient, KindSerial:
		conn := state.connNow()
		if conn == nil {
			return fmt.Errorf("连接未建立")
		}
		if err := s.writeConn(conn, payload); err != nil {
			return err
		}
		s.recordSend(state, "", payload, isHex)
		return nil

	case KindUDPClient, KindUDPServer:
		return s.sendUDP(state, target, payload, isHex)

	case KindMQTT:
		return fmt.Errorf("MQTT 会话请使用发布")

	case KindTCPServer:
		peers := state.peersNow()
		if len(peers) == 0 {
			return fmt.Errorf("没有已连接的客户端")
		}
		if target != "" {
			for _, peer := range peers {
				if peer.Remote == target {
					if err := s.writeConn(peer.Conn, payload); err != nil {
						return err
					}
					s.recordSend(state, target, payload, isHex)
					return nil
				}
			}
			return fmt.Errorf("客户端不存在: %s", target)
		}

		// One logical broadcast is logged once; the per-peer fan-out is not
		// repeated as duplicate send rows.
		var firstErr error
		sent := 0
		for _, peer := range peers {
			if err := s.writeConn(peer.Conn, payload); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			sent++
		}
		if sent > 0 {
			s.recordSend(state, "全部客户端", payload, isHex)
		}
		if sent == 0 && firstErr != nil {
			return firstErr
		}
		if firstErr != nil {
			return fmt.Errorf("部分客户端发送失败: %w", firstErr)
		}
		return nil

	default:
		return fmt.Errorf("不支持的会话类型")
	}
}

// recordSend logs one logical send after the write has succeeded, so a
// failed write never looks like it reached the peer.
func (s *Service) recordSend(state *sessionState, peer string, payload []byte, isHex bool) {
	s.record(state, Message{
		Direction: DirectionSend,
		Data:      append([]byte(nil), payload...),
		IsHex:     isHex,
		Peer:      peer,
		Timestamp: time.Now().UnixMilli(),
	})
}

func (s *Service) writeConn(conn io.ReadWriteCloser, payload []byte) error {
	n, writeErr := conn.Write(payload)
	if writeErr != nil {
		return fmt.Errorf("发送失败: %w", writeErr)
	}
	if n < len(payload) {
		return fmt.Errorf("仅发送 %d/%d 字节", n, len(payload))
	}
	return nil
}

// Recent returns the newest messages of one session in chronological order.
func (s *Service) Recent(id string, limit int) ([]Message, error) {
	state := s.get(id)
	if state == nil {
		return nil, fmt.Errorf("会话不存在")
	}
	return s.store.Recent(id, limit)
}

// AllMessages returns every stored message of a session for export.
func (s *Service) AllMessages(id string) ([]Message, error) {
	state := s.get(id)
	if state == nil {
		return nil, fmt.Errorf("会话不存在")
	}
	return s.store.All(id)
}

// SetAutoReconnect toggles the per-session reconnect policy.
func (s *Service) SetAutoReconnect(id string, enabled bool) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	switch state.config().Kind {
	case KindTCPClient, KindSerial, KindMQTT:
	default:
		return fmt.Errorf("该会话类型不支持自动重连")
	}
	state.setAutoReconnect(enabled)
	return nil
}

// CountMessages returns how many stored messages match filter, including
// history older than the UI mirror.
func (s *Service) CountMessages(id string, filter MessageFilter) (int, error) {
	state := s.get(id)
	if state == nil {
		return 0, fmt.Errorf("会话不存在")
	}
	return s.store.Count(id, filter)
}

// SearchMessages returns up to limit matching messages plus the total match
// count. A non-positive limit means no display cap.
func (s *Service) SearchMessages(id string, filter MessageFilter, limit int) ([]Message, int, error) {
	state := s.get(id)
	if state == nil {
		return nil, 0, fmt.Errorf("会话不存在")
	}
	return s.store.Search(id, filter, limit)
}

// StreamMessages delivers matching messages one at a time for streaming
// export without loading the whole history into memory.
func (s *Service) StreamMessages(id string, filter MessageFilter, fn func(Message) error) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	return s.store.Each(id, filter, fn)
}

// Clear removes one session's message history.
func (s *Service) Clear(id string) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	if err := s.store.Clear(id); err != nil {
		return err
	}
	s.events.emit(Event{Kind: EventCleared, SessionID: id})
	return nil
}

// SerialPorts lists the serial devices the OS currently exposes.
func (s *Service) SerialPorts() ([]string, error) {
	return serialPorts()
}

// Close disconnects every session and removes the app-lifetime message
// directory.
func (s *Service) Close() error {
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}

	s.mu.Lock()
	states := make([]*sessionState, 0, len(s.sessions))
	for _, state := range s.sessions {
		states = append(states, state)
	}
	s.sessions = make(map[string]*sessionState)
	s.order = nil
	s.mu.Unlock()

	for _, state := range states {
		resources, _ := state.stop()
		if resources.conn != nil {
			resources.conn.Close()
		}
		if resources.listener != nil {
			resources.listener.Close()
		}
		if resources.udp != nil {
			resources.udp.Close()
		}
		for _, peer := range resources.peers {
			peer.Close()
		}
		if resources.mqtt != nil {
			resources.mqtt.Disconnect(250)
		}
	}
	return s.store.Close()
}

func (s *Service) get(id string) *sessionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[id]
}

func (s *Service) emitStatus(state *sessionState, status Status) {
	s.events.emit(Event{Kind: EventStatus, SessionID: state.id, Status: status})
}

// RecordSystem appends a system timeline row. The desktop uses it for
// reconnect notices that are not transport events.
func (s *Service) RecordSystem(id, text string) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	s.note(state, "", text)
	return nil
}

func (s *Service) note(state *sessionState, peer, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.record(state, Message{
		Direction: DirectionSystem,
		Data:      []byte(text),
		Peer:      peer,
		Timestamp: time.Now().UnixMilli(),
	})
}

func (s *Service) record(state *sessionState, message Message) {
	if err := s.store.Append(state.id, message); err != nil {
		log.Printf("会话 %s 保存消息失败: %v", state.id, err)
		s.events.emit(Event{Kind: EventError, SessionID: state.id, Err: err})
	}
	s.events.emit(Event{Kind: EventMessage, SessionID: state.id, Message: message})
}

func nextID(kind Kind) string {
	return fmt.Sprintf("%s_%d_%d", kind, time.Now().UnixNano(), idSequence.Add(1))
}

func normalizeConfig(cfg SessionConfig) (SessionConfig, error) {
	cfg.Name = strings.TrimSpace(cfg.Name)
	if cfg.Name == "" {
		return cfg, errors.New("请输入会话名称")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.Timeout > 60*time.Second {
		cfg.Timeout = 60 * time.Second
	}

	switch cfg.Kind {
	case KindTCPClient:
		cfg.Host = strings.TrimSpace(cfg.Host)
		if cfg.Host == "" {
			return cfg, errors.New("请输入主机地址")
		}
		if cfg.Port < 1 || cfg.Port > 65535 {
			return cfg, errors.New("端口必须在 1-65535 之间")
		}
		cfg.Serial = SerialConfig{}
		cfg.UDP = UDPConfig{}

	case KindTCPServer:
		if cfg.Port < 1 || cfg.Port > 65535 {
			return cfg, errors.New("端口必须在 1-65535 之间")
		}
		cfg.Host = ""
		cfg.Serial = SerialConfig{}
		cfg.UDP = UDPConfig{}

	case KindUDPClient:
		cfg.Host = ""
		cfg.Port = 0
		cfg.Serial = SerialConfig{}
		cfg.MQTT = MQTTConfig{}
		cfg.UDP.RemoteHost = strings.TrimSpace(cfg.UDP.RemoteHost)
		if cfg.UDP.LocalPort < 0 || cfg.UDP.LocalPort > 65535 {
			return cfg, errors.New("UDP 本地端口必须在 0-65535 之间")
		}
		if cfg.UDP.RemoteHost == "" {
			return cfg, errors.New("请输入 UDP 远端主机")
		}
		if cfg.UDP.RemotePort < 1 || cfg.UDP.RemotePort > 65535 {
			return cfg, errors.New("UDP 远端端口必须在 1-65535 之间")
		}

	case KindUDPServer:
		cfg.Host = ""
		cfg.Port = 0
		cfg.Serial = SerialConfig{}
		cfg.MQTT = MQTTConfig{}
		if cfg.UDP.LocalPort < 1 || cfg.UDP.LocalPort > 65535 {
			return cfg, errors.New("UDP 监听端口必须在 1-65535 之间")
		}
		cfg.UDP.RemoteHost = ""
		cfg.UDP.RemotePort = 0

	case KindSerial:
		cfg.Host = ""
		cfg.Port = 0
		cfg.MQTT = MQTTConfig{}
		cfg.UDP = UDPConfig{}
		cfg.Serial.Port = strings.TrimSpace(cfg.Serial.Port)
		if cfg.Serial.Port == "" {
			return cfg, errors.New("请选择串口")
		}
		if cfg.Serial.BaudRate <= 0 {
			cfg.Serial.BaudRate = 9600
		}
		if cfg.Serial.DataBits == 0 {
			cfg.Serial.DataBits = 8
		}
		if cfg.Serial.StopBits == 0 {
			cfg.Serial.StopBits = 1
		}
		if cfg.Serial.Parity == "" {
			cfg.Serial.Parity = "none"
		}
		if cfg.Serial.BaudRate < 300 || cfg.Serial.BaudRate > 4000000 {
			return cfg, errors.New("波特率超出支持范围")
		}
		if cfg.Serial.DataBits < 5 || cfg.Serial.DataBits > 8 {
			return cfg, errors.New("数据位必须在 5-8 之间")
		}
		switch cfg.Serial.StopBits {
		case 1, 1.5, 2:
		default:
			return cfg, errors.New("停止位必须是 1、1.5 或 2")
		}
		switch cfg.Serial.Parity {
		case "none", "odd", "even":
		default:
			return cfg, errors.New("校验位必须是 none、odd 或 even")
		}

	case KindMQTT:
		cfg.Host = ""
		cfg.Port = 0
		cfg.Serial = SerialConfig{}
		cfg.UDP = UDPConfig{}
		broker := strings.TrimSpace(cfg.MQTT.Broker)
		if strings.HasPrefix(broker, "mqtts://") {
			cfg.MQTT.UseTLS = true
			broker = strings.TrimPrefix(broker, "mqtts://")
		} else if strings.HasPrefix(broker, "mqtt://") {
			broker = strings.TrimPrefix(broker, "mqtt://")
		}
		broker = strings.TrimSuffix(strings.TrimSpace(broker), "/")
		if broker == "" {
			return cfg, errors.New("请输入 MQTT Broker")
		}
		cfg.MQTT.Broker = broker
		if cfg.MQTT.Port == 0 {
			if cfg.MQTT.UseTLS {
				cfg.MQTT.Port = 8883
			} else {
				cfg.MQTT.Port = 1883
			}
		}
		if cfg.MQTT.Port < 1 || cfg.MQTT.Port > 65535 {
			return cfg, errors.New("MQTT 端口必须在 1-65535 之间")
		}
		if strings.TrimSpace(cfg.MQTT.ClientID) == "" {
			cfg.MQTT.ClientID = fmt.Sprintf("netser-%d", time.Now().UnixNano())
		}
		if cfg.MQTT.KeepAlive <= 0 {
			cfg.MQTT.KeepAlive = 30
		}
		if cfg.MQTT.QoS > 2 {
			cfg.MQTT.QoS = 0
		}
		cfg.MQTT.Topics = strings.TrimSpace(cfg.MQTT.Topics)
		cfg.MQTT.PubTopic = strings.TrimSpace(cfg.MQTT.PubTopic)

	default:
		return cfg, errors.New("不支持的会话类型")
	}
	if cfg.Kind != KindTCPClient && cfg.Kind != KindSerial && cfg.Kind != KindMQTT {
		cfg.AutoReconnect = false
	}
	return cfg, nil
}

func decodePayload(input string, isHex bool) ([]byte, error) {
	if !isHex {
		if input == "" {
			return nil, errors.New("数据为空")
		}
		return []byte(input), nil
	}
	data, err := decodeHexPayload(input)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("数据为空")
	}
	return data, nil
}

// decodePayloadAllowEmpty is used by MQTT publish: a zero-length payload is
// valid (with Retain it clears a retained message).
func decodePayloadAllowEmpty(input string, isHex bool) ([]byte, error) {
	if !isHex {
		return []byte(input), nil
	}
	return decodeHexPayload(input)
}

func decodeHexPayload(input string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n', ':', '-', ',':
			return -1
		}
		return r
	}, input)
	clean = strings.ReplaceAll(clean, "0x", "")
	clean = strings.ReplaceAll(clean, "0X", "")
	if clean == "" {
		return nil, nil
	}
	if len(clean)%2 != 0 {
		return nil, errors.New("十六进制数据长度必须为偶数")
	}
	data, err := hex.DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("十六进制格式错误: %w", err)
	}
	return data, nil
}
