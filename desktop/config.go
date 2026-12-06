package desktop

import (
	"encoding/json"
	"log"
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
	path := configPath()
	if cfg, ok := readConfigFile(path); ok {
		return cfg
	}
	if cfg, ok := readConfigFile(path + ".bak"); ok {
		log.Printf("配置已损坏，已从备份恢复: %s.bak", path)
		return cfg
	}
	return config{}
}

func readConfigFile(path string) (config, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return config{}, false
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Printf("解析配置 %s 失败: %v", path, err)
		return config{}, false
	}
	return cfg, true
}

func saveConfig(cfg config) {
	path := configPath()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		log.Printf("序列化配置失败: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("创建配置目录失败: %v", err)
		return
	}

	// Keep the last valid version as a fallback. A corrupt current file is
	// not copied over a good backup.
	if old, err := os.ReadFile(path); err == nil && len(old) > 0 {
		var previous config
		if json.Unmarshal(old, &previous) == nil {
			if err := os.WriteFile(path+".bak", old, 0o600); err != nil {
				log.Printf("写入配置备份失败: %v", err)
			}
		}
	}

	if err := writeConfigAtomic(path, data); err != nil {
		log.Printf("保存配置失败: %v", err)
	}
}

func writeConfigAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(name)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
