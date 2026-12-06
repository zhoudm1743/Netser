package nettool

import (
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/eclipse/paho.mqtt.golang"
)

type peerConn struct {
	id          string
	remote      string
	connectedAt time.Time
	conn        io.ReadWriteCloser
}

type peerConnSnapshot struct {
	ID     string
	Remote string
	Conn   io.ReadWriteCloser
}

type sessionResources struct {
	conn     io.ReadWriteCloser
	listener net.Listener
	udp      net.PacketConn
	peers    []io.ReadWriteCloser
	mqtt     mqtt.Client
}

// sessionState owns one session's runtime resources. Every transition runs
// under mu and carries an epoch, so a connect that finishes after a
// disconnect (or a read loop that outlives a stopped listener) cannot
// publish stale status or resurrect a closed connection.
type sessionState struct {
	id        string
	createdAt time.Time

	mu                sync.Mutex
	cfg               SessionConfig
	status            Status
	epoch             uint64
	conn              io.ReadWriteCloser
	listener          net.Listener
	udp               net.PacketConn
	mqtt              mqtt.Client
	peers             map[string]*peerConn
	peerOrder         []string
	subscriptions     map[string]byte
	subscriptionOrder []string
}

func newSessionState(id string, cfg SessionConfig, createdAt time.Time) *sessionState {
	return &sessionState{
		id:            id,
		createdAt:     createdAt,
		cfg:           cfg,
		status:        StatusDisconnected,
		peers:         make(map[string]*peerConn),
		subscriptions: make(map[string]byte),
	}
}

func (st *sessionState) snapshot() SessionSnapshot {
	st.mu.Lock()
	defer st.mu.Unlock()

	peers := make([]PeerInfo, 0, len(st.peerOrder))
	for _, id := range st.peerOrder {
		peer := st.peers[id]
		if peer == nil {
			continue
		}
		peers = append(peers, PeerInfo{
			ID:          peer.id,
			Remote:      peer.remote,
			ConnectedAt: peer.connectedAt.UnixMilli(),
		})
	}

	subscriptions := make([]Subscription, 0, len(st.subscriptionOrder))
	for _, topic := range st.subscriptionOrder {
		if qos, ok := st.subscriptions[topic]; ok {
			subscriptions = append(subscriptions, Subscription{Topic: topic, QoS: qos})
		}
	}

	return SessionSnapshot{
		ID:            st.id,
		Name:          st.cfg.Name,
		Kind:          st.cfg.Kind,
		Status:        st.status,
		Host:          st.cfg.Host,
		Port:          st.cfg.Port,
		Timeout:       st.cfg.Timeout,
		AutoReconnect: st.cfg.AutoReconnect,
		Serial:        st.cfg.Serial,
		UDP:           st.cfg.UDP,
		MQTT:          st.cfg.MQTT,
		CreatedAt:     st.createdAt,
		Peers:         peers,
		Subscriptions: subscriptions,
	}
}

func (st *sessionState) config() SessionConfig {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cfg
}

func (st *sessionState) setAutoReconnect(enabled bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.cfg.AutoReconnect = enabled
}

func (st *sessionState) currentStatus() Status {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.status
}

func (st *sessionState) beginConnect() (uint64, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.status != StatusDisconnected {
		return 0, false
	}
	st.epoch++
	st.status = StatusConnecting
	return st.epoch, true
}

func (st *sessionState) failConnect(epoch uint64) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.status != StatusConnecting {
		return false
	}
	st.status = StatusDisconnected
	return true
}

func (st *sessionState) commitClient(epoch uint64, conn io.ReadWriteCloser) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.status != StatusConnecting {
		return false
	}
	st.conn = conn
	st.status = StatusConnected
	return true
}

func (st *sessionState) commitListener(epoch uint64, listener net.Listener) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.status != StatusConnecting {
		return false
	}
	st.listener = listener
	st.status = StatusListening
	return true
}

func (st *sessionState) commitUDP(epoch uint64, conn net.PacketConn, status Status) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.status != StatusConnecting {
		return false
	}
	st.udp = conn
	st.status = status
	return true
}

func (st *sessionState) udpNow() net.PacketConn {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.udp
}

func (st *sessionState) detachUDP(epoch uint64, conn net.PacketConn) (Status, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.udp != conn {
		return "", false
	}
	st.udp = nil
	st.peers = make(map[string]*peerConn)
	st.peerOrder = nil
	st.status = StatusDisconnected
	st.epoch++
	return StatusDisconnected, true
}

func (st *sessionState) epochCurrent(epoch uint64) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.epoch == epoch
}

func (st *sessionState) listenerCurrent(epoch uint64) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.epoch == epoch && st.listener != nil
}

func (st *sessionState) connNow() io.ReadWriteCloser {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.conn
}

// stop invalidates the current epoch and hands every resource to the caller
// for closing outside the lock.
func (st *sessionState) stop() (sessionResources, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()

	resources := sessionResources{
		conn:     st.conn,
		listener: st.listener,
		udp:      st.udp,
		mqtt:     st.mqtt,
	}
	resources.peers = make([]io.ReadWriteCloser, 0, len(st.peers))
	for _, peer := range st.peers {
		if peer.conn != nil {
			resources.peers = append(resources.peers, peer.conn)
		}
	}
	changed := st.status != StatusDisconnected || resources.conn != nil || resources.listener != nil || resources.udp != nil || resources.mqtt != nil || len(resources.peers) > 0

	st.saveSubscriptionTopicsLocked()
	st.epoch++
	st.conn = nil
	st.listener = nil
	st.udp = nil
	st.mqtt = nil
	st.peers = make(map[string]*peerConn)
	st.peerOrder = nil
	st.subscriptions = make(map[string]byte)
	st.subscriptionOrder = nil
	st.status = StatusDisconnected
	return resources, changed
}

func (st *sessionState) commitMQTT(epoch uint64, client mqtt.Client) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.status != StatusConnecting {
		return false
	}
	st.mqtt = client
	st.status = StatusConnected
	return true
}

func (st *sessionState) addSubscription(topic string, qos byte) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, exists := st.subscriptions[topic]; !exists {
		st.subscriptionOrder = append(st.subscriptionOrder, topic)
	}
	st.subscriptions[topic] = qos
	st.syncTopicsLocked()
}

func (st *sessionState) removeSubscription(topic string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, exists := st.subscriptions[topic]; !exists {
		return
	}
	delete(st.subscriptions, topic)
	for index, existing := range st.subscriptionOrder {
		if existing == topic {
			st.subscriptionOrder = append(st.subscriptionOrder[:index], st.subscriptionOrder[index+1:]...)
			break
		}
	}
	st.syncTopicsLocked()
}

func (st *sessionState) subscriptionList() []Subscription {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]Subscription, 0, len(st.subscriptionOrder))
	for _, topic := range st.subscriptionOrder {
		if qos, ok := st.subscriptions[topic]; ok {
			out = append(out, Subscription{Topic: topic, QoS: qos})
		}
	}
	return out
}

// saveSubscriptionTopicsLocked keeps the persisted session topics in sync
// with runtime subscriptions. An empty runtime list is left alone so a
// disconnected session keeps its configured topics.
func (st *sessionState) saveSubscriptionTopicsLocked() {
	if len(st.subscriptionOrder) == 0 {
		return
	}
	st.syncTopicsLocked()
}

func (st *sessionState) syncTopicsLocked() {
	topics := make([]string, len(st.subscriptionOrder))
	copy(topics, st.subscriptionOrder)
	st.cfg.MQTT.Topics = strings.Join(topics, ", ")
}

func (st *sessionState) mqttNow() mqtt.Client {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.mqtt
}

func (st *sessionState) detachMQTT(epoch uint64, client mqtt.Client) (Status, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.mqtt != client {
		return "", false
	}
	st.saveSubscriptionTopicsLocked()
	st.mqtt = nil
	st.subscriptions = make(map[string]byte)
	st.subscriptionOrder = nil
	st.status = StatusDisconnected
	st.epoch++
	return StatusDisconnected, true
}

func (st *sessionState) addPeer(epoch uint64, id, remote string, conn io.ReadWriteCloser) (PeerInfo, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch {
		return PeerInfo{}, false
	}
	if existing := st.peers[id]; existing != nil {
		// Mark the peer as most recently active. UDP peers are updated on
		// every datagram, so the auto-target must follow the latest sender
		// rather than the first one ever seen.
		for index, existingID := range st.peerOrder {
			if existingID != id {
				continue
			}
			if index != len(st.peerOrder)-1 {
				st.peerOrder = append(st.peerOrder[:index], st.peerOrder[index+1:]...)
				st.peerOrder = append(st.peerOrder, id)
			}
			break
		}
		return PeerInfo{ID: existing.id, Remote: existing.remote, ConnectedAt: existing.connectedAt.UnixMilli()}, true
	}
	peer := &peerConn{id: id, remote: remote, connectedAt: time.Now(), conn: conn}
	st.peers[id] = peer
	st.peerOrder = append(st.peerOrder, id)
	return PeerInfo{ID: id, Remote: remote, ConnectedAt: peer.connectedAt.UnixMilli()}, true
}

func (st *sessionState) removePeer(epoch uint64, id string) (PeerInfo, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch {
		return PeerInfo{}, false
	}
	peer := st.peers[id]
	if peer == nil {
		return PeerInfo{}, false
	}
	delete(st.peers, id)
	for index, existing := range st.peerOrder {
		if existing == id {
			st.peerOrder = append(st.peerOrder[:index], st.peerOrder[index+1:]...)
			break
		}
	}
	return PeerInfo{ID: peer.id, Remote: peer.remote, ConnectedAt: peer.connectedAt.UnixMilli()}, true
}

func (st *sessionState) peersNow() []peerConnSnapshot {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]peerConnSnapshot, 0, len(st.peerOrder))
	for _, id := range st.peerOrder {
		peer := st.peers[id]
		if peer == nil {
			continue
		}
		out = append(out, peerConnSnapshot{ID: peer.id, Remote: peer.remote, Conn: peer.conn})
	}
	return out
}

// detachClient runs when a client or serial read loop ends. A generation
// mismatch means a disconnect already owns the state.
func (st *sessionState) detachClient(epoch uint64, conn io.ReadWriteCloser) (Status, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.epoch != epoch || st.conn != conn {
		return "", false
	}
	st.conn = nil
	st.status = StatusDisconnected
	st.epoch++
	return StatusDisconnected, true
}
