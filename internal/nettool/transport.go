package nettool

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"go.bug.st/serial"
)

const readBufferSize = 8192

var peerSequence atomic.Uint64

// readLoop records received bytes until the connection closes. For a server
// peer, peerID/peerRemote identify which client produced the message.
func (s *Service) readLoop(state *sessionState, epoch uint64, conn io.ReadWriteCloser, peerID, peerRemote string, server bool) {
	buffer := make([]byte, readBufferSize)
	var readErr error
	for {
		n, err := conn.Read(buffer)
		if n > 0 {
			data := append([]byte(nil), buffer[:n]...)
			s.record(state, Message{
				Direction: DirectionReceive,
				Data:      data,
				Peer:      peerRemote,
				Timestamp: time.Now().UnixMilli(),
			})
		}
		if err != nil {
			if isTimeout(err) {
				continue
			}
			readErr = err
			break
		}
	}

	if server {
		if _, ok := state.removePeer(epoch, peerID); ok {
			s.note(state, peerRemote, "客户端已断开: "+disconnectReason(readErr))
			s.emitStatus(state, StatusListening)
		}
		return
	}
	status, changed := state.detachClient(epoch, conn)
	if changed {
		s.note(state, "", "连接已断开: "+disconnectReason(readErr))
		s.emitStatus(state, status)
	}
}

func disconnectReason(err error) string {
	if err == nil {
		return "连接已关闭"
	}
	if errors.Is(err, io.EOF) {
		return "对端关闭连接"
	}
	return err.Error()
}

// acceptLoop keeps a TCP server listening and attaches every accepted client
// independently.
func (s *Service) acceptLoop(state *sessionState, epoch uint64, listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			if state.listenerCurrent(epoch) {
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
					s.note(state, "", "监听已停止: "+disconnectReason(err))
					s.emitStatus(state, StatusDisconnected)
				}
			}
			return
		}

		remote := conn.RemoteAddr().String()
		peerID := fmt.Sprintf("%s#%d", remote, peerSequence.Add(1))
		if _, ok := state.addPeer(epoch, peerID, remote, conn); !ok {
			conn.Close()
			return
		}
		s.note(state, remote, "客户端已连接: "+remote)
		s.emitStatus(state, StatusListening)
		go s.readLoop(state, epoch, conn, peerID, remote, true)
	}
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "timeout")
}

func openSerialPort(cfg SerialConfig) (serial.Port, error) {
	mode := &serial.Mode{
		BaudRate: cfg.BaudRate,
		DataBits: cfg.DataBits,
		StopBits: serialStopBits(cfg.StopBits),
		Parity:   serialParity(cfg.Parity),
	}
	port, err := serial.Open(cfg.Port, mode)
	if err != nil {
		return nil, err
	}
	if err := port.SetReadTimeout(200 * time.Millisecond); err != nil {
		port.Close()
		return nil, err
	}
	return port, nil
}

func serialPorts() ([]string, error) {
	ports, err := serial.GetPortsList()
	if err != nil {
		return nil, err
	}
	return ports, nil
}

func serialStopBits(value float64) serial.StopBits {
	switch value {
	case 2:
		return serial.TwoStopBits
	case 1.5:
		return serial.OnePointFiveStopBits
	default:
		return serial.OneStopBit
	}
}

func serialParity(value string) serial.Parity {
	switch value {
	case "odd":
		return serial.OddParity
	case "even":
		return serial.EvenParity
	default:
		return serial.NoParity
	}
}
