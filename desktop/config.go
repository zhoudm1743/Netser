package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/zhoudm1743/Netser/internal/nettool"
)

type config struct {
	DarkMode bool                    `json:"darkMode"`
	Sessions []nettool.SessionConfig `json:"sessions,omitempty"`
}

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
	_ = os.WriteFile(path, data, 0o644)
}
