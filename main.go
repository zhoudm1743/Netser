package main

import (
	"bytes"
	_ "embed"
	"flag"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/zhoudm1743/Netser/desktop"
	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

//go:embed build/appicon.png
var iconPNG []byte

func main() {
	smoke := flag.Bool("smoke", false, "运行一次端到端 UI 冒烟测试后退出")
	mcpAddr := flag.String("mcp-addr", "", "MCP 服务监听地址；留空使用配置，默认 127.0.0.1:8756")
	mcpDisable := flag.Bool("mcp-disable", false, "禁用 MCP 服务")
	flag.Parse()

	closeLog, err := setupLogging()
	if err != nil {
		log.Printf("日志初始化失败: %v", err)
	} else {
		defer closeLog()
	}

	icon, err := decodeIcon()
	if err != nil {
		log.Fatalf("加载图标失败: %v", err)
	}

	uiApp := ui.New()
	if runtime.GOOS == "linux" && os.Getenv("NETSER_DISABLE_IME") == "" {
		if err := uiApp.EnableIME(); err != nil {
			log.Printf("启用输入法失败: %v", err)
		}
	}

	service, err := nettool.New()
	if err != nil {
		log.Fatalf("初始化网络服务失败: %v", err)
	}
	defer service.Close()

	app := desktop.New(uiApp, service, icon, *mcpAddr, *mcpDisable)
	if err := app.Run(*smoke); err != nil {
		log.Fatalf("运行失败: %v", err)
	}
}

func decodeIcon() (image.Image, error) {
	return png.Decode(bytes.NewReader(iconPNG))
}

func setupLogging() (func(), error) {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "Netser", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	path := filepath.Join(dir, "netser.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 5<<20 {
		_ = os.Remove(path)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	log.SetOutput(io.MultiWriter(os.Stderr, file))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return func() { file.Close() }, nil
}
