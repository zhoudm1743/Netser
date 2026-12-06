package desktop

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

type smokeState struct {
	mu        sync.Mutex
	done      bool
	err       error
	started   time.Time
	sessionID string
	listener  net.Listener
}

// startSmoke schedules the end-to-end smoke: it creates a real TCP echo
// server, creates and connects a client session through the same UI paths,
// sends a payload, waits for the receive event to reach the message table
// and quits. All UI steps run on the UI thread via Post.
func (a *App) startSmoke() {
	state := &smokeState{started: time.Now()}
	a.smoke = state

	time.AfterFunc(300*time.Millisecond, func() {
		a.post(func() { a.smokeBegin(state) })
	})
	time.AfterFunc(20*time.Second, func() {
		a.post(func() { a.finishSmoke(state, errors.New("smoke: 超时")) })
	})
}

func (a *App) smokeBegin(state *smokeState) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		a.finishSmoke(state, fmt.Errorf("smoke: 启动回显服务失败: %w", err))
		return
	}
	state.listener = listener
	go echoServer(listener)

	time.AfterFunc(300*time.Millisecond, func() {
		a.post(func() { a.smokeCreate(state) })
	})
	time.AfterFunc(1500*time.Millisecond, func() {
		a.post(func() { a.smokeSend(state) })
	})
	time.AfterFunc(2300*time.Millisecond, func() {
		a.post(func() { a.smokeCheck(state) })
	})
}

func (a *App) smokeCreate(state *smokeState) {
	if state.done {
		return
	}
	if state.listener == nil {
		a.finishSmoke(state, errors.New("smoke: 回显服务未启动"))
		return
	}

	host, portText, err := net.SplitHostPort(state.listener.Addr().String())
	if err != nil {
		a.finishSmoke(state, fmt.Errorf("smoke: 解析回显地址失败: %w", err))
		return
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		a.finishSmoke(state, fmt.Errorf("smoke: 解析回显端口失败: %w", err))
		return
	}

	snapshot, err := a.createSession(nettool.SessionConfig{
		Name:    "smoke-echo",
		Kind:    nettool.KindTCPClient,
		Host:    host,
		Port:    port,
		Timeout: 3 * time.Second,
	})
	if err != nil {
		a.finishSmoke(state, fmt.Errorf("smoke: 创建会话失败: %w", err))
		return
	}
	state.sessionID = snapshot.ID

	go func() {
		if err := a.svc.Connect(snapshot.ID); err != nil {
			a.failSmoke(state, fmt.Errorf("smoke: 连接失败: %w", err))
		}
	}()
}

func (a *App) smokeSend(state *smokeState) {
	if state.done || state.sessionID == "" {
		return
	}
	id := state.sessionID
	go func() {
		if err := a.svc.Send(id, "ping", false); err != nil {
			a.failSmoke(state, fmt.Errorf("smoke: 发送失败: %w", err))
		}
	}()
}

func (a *App) smokeCheck(state *smokeState) {
	if state.done {
		return
	}
	for _, message := range a.messages {
		if message.Direction != nettool.DirectionReceive || !strings.Contains(string(message.Data), "ping") {
			continue
		}

		a.filterDirection = "接收"
		a.filterText = "ping"
		a.applyFilter(true)
		if len(a.filtered) != 1 || a.filtered[0].Direction != nettool.DirectionReceive {
			a.finishSmoke(state, errors.New("smoke: 筛选结果不正确"))
			return
		}

		snapshot, ok := a.currentSnapshot()
		if !ok {
			a.finishSmoke(state, errors.New("smoke: 导出前会话丢失"))
			return
		}
		path := filepath.Join(os.TempDir(), "netser-smoke-export.txt")
		if err := writeExport(path, snapshot, a.messages); err != nil {
			a.finishSmoke(state, fmt.Errorf("smoke: 导出失败: %w", err))
			return
		}
		data, err := os.ReadFile(path)
		os.Remove(path)
		if err != nil || !strings.Contains(string(data), "ping") {
			a.finishSmoke(state, errors.New("smoke: 导出内容不正确"))
			return
		}

		a.finishSmoke(state, nil)
		return
	}
	if time.Since(state.started) < 8*time.Second {
		time.AfterFunc(250*time.Millisecond, func() {
			a.post(func() { a.smokeCheck(state) })
		})
		return
	}
	a.finishSmoke(state, errors.New("smoke: 未收到回显数据"))
}

func (a *App) failSmoke(state *smokeState, err error) {
	a.post(func() { a.finishSmoke(state, err) })
}

func (a *App) finishSmoke(state *smokeState, err error) {
	state.mu.Lock()
	if state.done {
		state.mu.Unlock()
		return
	}
	state.done = true
	state.err = err
	sessionID := state.sessionID
	listener := state.listener
	state.mu.Unlock()

	if listener != nil {
		listener.Close()
	}
	if sessionID != "" {
		_ = a.svc.Remove(sessionID)
	}

	if err != nil {
		log.Printf("SMOKE FAIL: %v", err)
		a.setStatus("SMOKE FAIL: " + err.Error())
	} else {
		log.Printf("SMOKE PASS")
		a.setStatus("SMOKE PASS")
	}
	a.uiApp.Quit()
}

func (a *App) smokeResult() error {
	if a.smoke == nil {
		return nil
	}
	a.smoke.mu.Lock()
	defer a.smoke.mu.Unlock()
	if !a.smoke.done {
		return errors.New("smoke: 未完成")
	}
	return a.smoke.err
}

func echoServer(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func(conn net.Conn) {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}(conn)
	}
}
