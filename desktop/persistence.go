package desktop

import (
	"log"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

// restoreSessions recreates saved sessions as disconnected entries before the
// window is built.
func (a *App) restoreSessions() {
	for _, cfg := range a.settings.Sessions {
		if _, err := a.svc.Create(cfg); err != nil {
			log.Printf("恢复会话 %q 失败: %v", cfg.Name, err)
		}
	}
}

// persistSessions saves the current session configurations. Message history
// stays app-lifetime and is not persisted.
func (a *App) persistSessions() {
	settings := a.settings
	settings.LastSession = a.current
	settings.Sessions = make([]nettool.SessionConfig, 0, len(a.sessions))
	for _, snapshot := range a.sessions {
		settings.Sessions = append(settings.Sessions, nettool.SessionConfig{
			Name:          snapshot.Name,
			Kind:          snapshot.Kind,
			Host:          snapshot.Host,
			Port:          snapshot.Port,
			Timeout:       snapshot.Timeout,
			AutoReconnect: snapshot.AutoReconnect,
			Serial:        snapshot.Serial,
			UDP:           snapshot.UDP,
			MQTT:          snapshot.MQTT,
		})
	}
	a.settings = settings
	saveConfig(settings)
}
