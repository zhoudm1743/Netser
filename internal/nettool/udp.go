package nettool

import (
	"fmt"
	"net"
	"strconv"
	"time"
)

// connectUDP binds the local UDP socket and starts the receive loop. The
// remote endpoint is optional: it is only the default send target.
func (s *Service) connectUDP(state *sessionState, epoch uint64, cfg SessionConfig) error {
	conn, err := net.ListenPacket("udp", ":"+strconv.Itoa(cfg.UDP.LocalPort))
	if err != nil {
		return s.abortConnect(state, epoch, fmt.Errorf("绑定 UDP 端口失败: %w", err))
	}
	status := StatusConnected
	if cfg.Kind == KindUDPServer {
		status = StatusListening
	}
	if !state.commitUDP(epoch, conn, status) {
		conn.Close()
		return fmt.Errorf("连接已取消")
	}
	s.emitStatus(state, status)
	if cfg.Kind == KindUDPServer {
		s.note(state, "", "UDP 已绑定 "+conn.LocalAddr().String())
	} else {
		target := net.JoinHostPort(cfg.UDP.RemoteHost, strconv.Itoa(cfg.UDP.RemotePort))
		s.note(state, target, fmt.Sprintf("UDP 已连接，本地 %s，默认远端 %s", conn.LocalAddr().String(), target))
	}
	go s.udpReadLoop(state, epoch, conn)
	return nil
}

func (s *Service) udpReadLoop(state *sessionState, epoch uint64, conn net.PacketConn) {
	buffer := make([]byte, 65535)
	for {
		n, addr, err := conn.ReadFrom(buffer)
		if n > 0 {
			remote := addr.String()
			before := len(state.peersNow())
			if _, ok := state.addPeer(epoch, remote, remote, nil); ok && len(state.peersNow()) > before {
				s.emitStatus(state, state.currentStatus())
			}
			s.record(state, Message{
				Direction: DirectionReceive,
				Data:      append([]byte(nil), buffer[:n]...),
				Peer:      remote,
				Timestamp: time.Now().UnixMilli(),
			})
		}
		if err != nil {
			status, changed := state.detachUDP(epoch, conn)
			if changed {
				s.note(state, "", "UDP 已关闭: "+disconnectReason(err))
				s.emitStatus(state, status)
			}
			return
		}
	}
}

// sendUDP writes one datagram. An empty target falls back to the configured
// remote endpoint, then to the most recently active peer.
func (s *Service) sendUDP(state *sessionState, target string, payload []byte, isHex bool) error {
	conn := state.udpNow()
	if conn == nil {
		return fmt.Errorf("连接未建立")
	}

	address := target
	if address == "" {
		cfg := state.config()
		if cfg.UDP.RemoteHost != "" {
			address = net.JoinHostPort(cfg.UDP.RemoteHost, strconv.Itoa(cfg.UDP.RemotePort))
		} else {
			peers := state.peersNow()
			if len(peers) > 0 {
				address = peers[len(peers)-1].Remote
			}
		}
	}
	if address == "" {
		return fmt.Errorf("请先填写远端地址或等待对端数据")
	}

	remote, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return fmt.Errorf("远端地址无效: %w", err)
	}
	written, err := conn.WriteTo(payload, remote)
	if err != nil {
		return fmt.Errorf("发送失败: %w", err)
	}
	if written < len(payload) {
		return fmt.Errorf("仅发送 %d/%d 字节", written, len(payload))
	}
	s.recordSend(state, remote.String(), payload, isHex)
	return nil
}
