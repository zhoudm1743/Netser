package desktop

import (
	"fmt"
	"log"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

// reconnectDelay is the backoff schedule for automatic reconnects.
func reconnectDelay(attempt int) time.Duration {
	switch {
	case attempt <= 1:
		return time.Second
	case attempt == 2:
		return 2 * time.Second
	case attempt == 3:
		return 5 * time.Second
	case attempt == 4:
		return 10 * time.Second
	case attempt == 5:
		return 30 * time.Second
	default:
		return 60 * time.Second
	}
}

// scheduleReconnect arms a backoff timer after an unexpected disconnect.
// Restored sessions never auto-connect: everConnected must be true.
func (a *App) scheduleReconnect(id string) {
	if a.stopping || a.manualDisconnect[id] || a.reconnecting[id] || !a.everConnected[id] {
		return
	}
	if _, pending := a.reconnectTimers[id]; pending {
		return
	}
	snapshot, ok := a.findSnapshot(id)
	if !ok || !snapshot.AutoReconnect || snapshot.Status != nettool.StatusDisconnected {
		return
	}
	switch snapshot.Kind {
	case nettool.KindTCPClient, nettool.KindSerial, nettool.KindMQTT:
	default:
		return
	}

	attempt := a.reconnectAttempts[id] + 1
	a.reconnectAttempts[id] = attempt
	delay := reconnectDelay(attempt)
	if id == a.current {
		a.setStatus(fmt.Sprintf("%s: %d 秒后执行第 %d 次重连", snapshot.Name, int(delay/time.Second), attempt))
	}
	if err := a.svc.RecordSystem(id, fmt.Sprintf("%d 秒后执行第 %d 次重连", int(delay/time.Second), attempt)); err != nil {
		log.Printf("记录重连事件失败: %v", err)
	}
	a.reconnectTimers[id] = time.AfterFunc(delay, func() {
		a.post(func() { a.runReconnect(id) })
	})
}

func (a *App) runReconnect(id string) {
	delete(a.reconnectTimers, id)
	if a.stopping || a.manualDisconnect[id] {
		return
	}
	snapshot, ok := a.findSnapshot(id)
	if !ok || !snapshot.AutoReconnect || !a.everConnected[id] || snapshot.Status != nettool.StatusDisconnected {
		return
	}

	a.reconnecting[id] = true
	if id == a.current {
		a.setStatus("正在重连: " + snapshot.Name)
	}
	go func() {
		err := a.svc.Connect(id)
		if err != nil {
			a.post(func() {
				a.reconnecting[id] = false
				if a.stopping || a.manualDisconnect[id] {
					return
				}
				if id == a.current {
					a.setStatus("重连失败: " + err.Error())
				}
				a.scheduleReconnect(id)
			})
			return
		}
		a.post(func() {
			a.reconnecting[id] = false
			if id == a.current {
				a.setStatus("已重新连接: " + snapshot.Name)
			}
		})
	}()
}

// reconnectConnected stops a pending retry and clears the manual marker. The
// backoff counter is only reset after the connection has stayed up for a
// while, so a flapping link keeps increasing its delay instead of retrying
// every second.
func (a *App) reconnectConnected(id string) {
	if timer := a.reconnectTimers[id]; timer != nil {
		timer.Stop()
		delete(a.reconnectTimers, id)
	}
	a.reconnecting[id] = false
	a.everConnected[id] = true
	a.manualDisconnect[id] = false
	if a.reconnectAttempts[id] == 0 {
		return
	}
	a.stopStableReconnect(id)
	a.reconnectStable[id] = time.AfterFunc(10*time.Second, func() {
		a.post(func() {
			if snapshot, ok := a.findSnapshot(id); ok && snapshot.Status == nettool.StatusConnected {
				a.reconnectAttempts[id] = 0
			}
			delete(a.reconnectStable, id)
		})
	})
}

func (a *App) stopStableReconnect(id string) {
	if timer := a.reconnectStable[id]; timer != nil {
		timer.Stop()
		delete(a.reconnectStable, id)
	}
}

// toggleAutoReconnect flips the current session's reconnect policy from the
// session context menu.
func (a *App) toggleAutoReconnect() {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	switch snapshot.Kind {
	case nettool.KindTCPClient, nettool.KindSerial, nettool.KindMQTT:
	default:
		a.setStatus("该会话类型不支持自动重连")
		return
	}
	next := !snapshot.AutoReconnect
	if err := a.svc.SetAutoReconnect(snapshot.ID, next); err != nil {
		a.serviceError("设置自动重连失败", err)
		return
	}
	a.refreshSessions()
	a.persistSessions()
	if !next {
		a.cancelReconnect(snapshot.ID)
		a.setStatus("已关闭自动重连: " + snapshot.Name)
		return
	}
	a.setStatus("已开启自动重连: " + snapshot.Name)
	if snapshot.Status == nettool.StatusDisconnected {
		a.scheduleReconnect(snapshot.ID)
	}
}

func (a *App) cancelReconnect(id string) {
	if timer := a.reconnectTimers[id]; timer != nil {
		timer.Stop()
		delete(a.reconnectTimers, id)
	}
	a.stopStableReconnect(id)
	delete(a.reconnectAttempts, id)
	delete(a.reconnecting, id)
}

func (a *App) forgetReconnect(id string) {
	a.cancelReconnect(id)
	delete(a.manualDisconnect, id)
	delete(a.everConnected, id)
}

func (a *App) stopReconnects() {
	a.stopping = true
	for id, timer := range a.reconnectTimers {
		timer.Stop()
		delete(a.reconnectTimers, id)
	}
	for id, timer := range a.reconnectStable {
		timer.Stop()
		delete(a.reconnectStable, id)
	}
}
