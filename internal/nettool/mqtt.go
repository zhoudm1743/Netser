package nettool

import (
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	"github.com/eclipse/paho.mqtt.golang"
)

func (s *Service) connectMQTT(state *sessionState, epoch uint64, cfg SessionConfig) error {
	m := cfg.MQTT
	scheme := "tcp"
	if m.UseTLS {
		scheme = "ssl"
	}

	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("%s://%s:%d", scheme, m.Broker, m.Port))
	opts.SetClientID(m.ClientID)
	if m.Username != "" {
		opts.SetUsername(m.Username)
		opts.SetPassword(m.Password)
	}
	opts.SetCleanSession(m.CleanSession)
	opts.SetKeepAlive(time.Duration(m.KeepAlive) * time.Second)
	opts.SetConnectTimeout(cfg.Timeout)
	opts.SetAutoReconnect(false)
	opts.SetConnectRetry(false)
	if m.UseTLS {
		opts.SetTLSConfig(&tls.Config{InsecureSkipVerify: m.SkipVerify})
	}
	opts.SetDefaultPublishHandler(func(_ mqtt.Client, msg mqtt.Message) {
		s.record(state, Message{
			Direction: DirectionReceive,
			Data:      append([]byte(nil), msg.Payload()...),
			Topic:     msg.Topic(),
			QoS:       msg.Qos(),
			Retain:    msg.Retained(),
			Timestamp: time.Now().UnixMilli(),
		})
	})
	opts.SetConnectionLostHandler(func(client mqtt.Client, err error) {
		if status, changed := state.detachMQTT(epoch, client); changed {
			reason := "连接已断开"
			if err != nil {
				reason = err.Error()
			}
			s.note(state, fmt.Sprintf("%s:%d", m.Broker, m.Port), "MQTT 连接已断开: "+reason)
			s.emitStatus(state, status)
			if err != nil {
				s.events.emit(Event{Kind: EventError, SessionID: state.id, Err: err, Context: "mqtt-lost"})
			}
		}
	})

	client := mqtt.NewClient(opts)
	token := client.Connect()
	if !token.WaitTimeout(cfg.Timeout) {
		client.Disconnect(0)
		return s.abortConnect(state, epoch, fmt.Errorf("MQTT 连接超时"))
	}
	if err := token.Error(); err != nil {
		return s.abortConnect(state, epoch, fmt.Errorf("MQTT 连接失败: %w", err))
	}
	if !state.commitMQTT(epoch, client) {
		client.Disconnect(250)
		return fmt.Errorf("连接已取消")
	}

	for _, topic := range splitTopics(m.Topics) {
		subscribeToken := client.Subscribe(topic, m.QoS, nil)
		if !subscribeToken.WaitTimeout(cfg.Timeout) {
			return s.mqttConnectFailed(state, epoch, client, fmt.Errorf("订阅 %s 超时", topic))
		}
		if err := subscribeToken.Error(); err != nil {
			return s.mqttConnectFailed(state, epoch, client, fmt.Errorf("订阅 %s 失败: %w", topic, err))
		}
		state.addSubscription(topic, m.QoS)
	}

	s.emitStatus(state, StatusConnected)
	s.note(state, fmt.Sprintf("%s:%d", m.Broker, m.Port), fmt.Sprintf("MQTT 已连接: %s:%d", m.Broker, m.Port))
	return nil
}

func (s *Service) mqttConnectFailed(state *sessionState, epoch uint64, client mqtt.Client, err error) error {
	client.Disconnect(250)
	if status, changed := state.detachMQTT(epoch, client); changed {
		s.note(state, "", "MQTT 连接失败: "+err.Error())
		s.emitStatus(state, status)
	}
	return err
}

// Publish sends one MQTT payload. An empty topic falls back to the session's
// default publish topic.
func (s *Service) Publish(id, topic, input string, isHex bool, qos byte, retain bool) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	if state.config().Kind != KindMQTT {
		return fmt.Errorf("不是 MQTT 会话")
	}
	client := state.mqttNow()
	if client == nil {
		return fmt.Errorf("连接未建立")
	}

	payload, err := decodePayloadAllowEmpty(input, isHex)
	if err != nil {
		return err
	}
	topic = strings.TrimSpace(topic)
	if topic == "" {
		topic = state.config().MQTT.PubTopic
	}
	if topic == "" {
		return fmt.Errorf("请输入发布主题")
	}
	if qos > 2 {
		qos = 0
	}

	token := client.Publish(topic, qos, retain, payload)
	if !token.WaitTimeout(state.config().Timeout) {
		return fmt.Errorf("MQTT 发布超时")
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("MQTT 发布失败: %w", err)
	}
	s.record(state, Message{
		Direction: DirectionSend,
		Data:      append([]byte(nil), payload...),
		IsHex:     isHex,
		Topic:     topic,
		QoS:       qos,
		Retain:    retain,
		Timestamp: time.Now().UnixMilli(),
	})
	return nil
}

// Subscribe adds one live subscription. Unlike the initial topic list, this
// runs while the session is connected.
func (s *Service) Subscribe(id, topic string, qos byte) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	if state.config().Kind != KindMQTT {
		return fmt.Errorf("不是 MQTT 会话")
	}
	client := state.mqttNow()
	if client == nil {
		return fmt.Errorf("连接未建立")
	}
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return fmt.Errorf("请输入订阅主题")
	}
	if qos > 2 {
		qos = 0
	}

	token := client.Subscribe(topic, qos, nil)
	if !token.WaitTimeout(state.config().Timeout) {
		return fmt.Errorf("订阅 %s 超时", topic)
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("订阅 %s 失败: %w", topic, err)
	}
	state.addSubscription(topic, qos)
	s.emitStatus(state, state.currentStatus())
	return nil
}

// Unsubscribe removes one live subscription.
func (s *Service) Unsubscribe(id, topic string) error {
	state := s.get(id)
	if state == nil {
		return fmt.Errorf("会话不存在")
	}
	if state.config().Kind != KindMQTT {
		return fmt.Errorf("不是 MQTT 会话")
	}
	client := state.mqttNow()
	if client == nil {
		return fmt.Errorf("连接未建立")
	}
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return fmt.Errorf("请选择要取消的订阅")
	}

	token := client.Unsubscribe(topic)
	if !token.WaitTimeout(state.config().Timeout) {
		return fmt.Errorf("取消订阅 %s 超时", topic)
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("取消订阅 %s 失败: %w", topic, err)
	}
	state.removeSubscription(topic)
	s.emitStatus(state, state.currentStatus())
	return nil
}

// Subscriptions lists the live subscriptions of one session.
func (s *Service) Subscriptions(id string) ([]Subscription, error) {
	state := s.get(id)
	if state == nil {
		return nil, fmt.Errorf("会话不存在")
	}
	return state.subscriptionList(), nil
}

func splitTopics(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		switch r {
		case ',', ';', '\n', '\r', ' ', '\t':
			return true
		}
		return false
	})
	seen := make(map[string]bool, len(fields))
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		out = append(out, field)
	}
	return out
}
