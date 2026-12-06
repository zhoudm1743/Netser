package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

type config struct {
	DarkMode     bool                    `json:"darkMode"`
	MCPAddr      string                  `json:"mcpAddr,omitempty"`
	MCPDisabled  bool                    `json:"mcpDisabled,omitempty"`
	MCPToken     string                  `json:"mcpToken,omitempty"`
	LastSession  string                  `json:"lastSession,omitempty"`
	WindowWidth  int                     `json:"windowWidth,omitempty"`
	WindowHeight int                     `json:"windowHeight,omitempty"`
	Sessions     []nettool.SessionConfig `json:"sessions,omitempty"`
}

const defaultMCPAddr = "127.0.0.1:8756"

func configPath() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Netser", "config.json")
}

func loadConfig() config {
	var cfg config
	data, err := os.ReadFile(configPath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg
}

func saveConfig(cfg config) {
	path := configPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(path, data, 0o600); err == nil {
		_ = os.Chmod(path, 0o600)
	}
}
