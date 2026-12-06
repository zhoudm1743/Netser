package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"strings"

	"github.com/zhoudm1743/Netser/internal/mcpserver"
	"github.com/zhoudm1743/meltemi/ui"
)

// startMCP opens the embedded MCP listener if it is enabled and not running.
func (a *App) startMCP() {
	a.mcpMu.Lock()
	if a.mcpDisabled || a.mcpServer != nil || strings.TrimSpace(a.mcpAddr) == "" {
		a.mcpMu.Unlock()
		return
	}
	server, err := mcpserver.Start(a.svc, a.mcpAddr, Version, a.mcpToken)
	if err != nil {
		a.mcpErr = err.Error()
		a.mcpMu.Unlock()
		log.Printf("MCP 服务启动失败: %v", err)
		a.updateMCPIndicator()
		return
	}
	a.mcpServer = server
	a.mcpErr = ""
	a.mcpMu.Unlock()
	log.Printf("MCP 服务已启动: %s", server.URL())
	a.updateMCPIndicator()
}

func (a *App) stopMCP() {
	a.mcpMu.Lock()
	server := a.mcpServer
	a.mcpServer = nil
	a.mcpMu.Unlock()
	if server != nil {
		if err := server.Close(); err != nil {
			log.Printf("关闭 MCP 服务失败: %v", err)
		}
	}
	a.updateMCPIndicator()
}

// updateMCPIndicator keeps the bottom status bar in sync with the listener.
func (a *App) updateMCPIndicator() {
	if a.mcpStatusLabel == nil {
		return
	}
	running, addr, _, _ := a.mcpSnapshot()
	if running {
		a.mcpStatusLabel.SetText("MCP " + addr)
	} else {
		a.mcpStatusLabel.SetText("MCP 已停止")
	}
}

func (a *App) mcpSnapshot() (running bool, addr, url, errText string) {
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	addr = a.mcpAddr
	errText = a.mcpErr
	if a.mcpServer != nil {
		return true, a.mcpServer.Addr(), a.mcpServer.URL(), ""
	}
	return false, addr, "", errText
}

func (a *App) saveMCPSettings() {
	a.settings.MCPAddr = a.mcpAddr
	a.settings.MCPDisabled = a.mcpDisabled
	a.settings.MCPToken = a.mcpToken
	saveConfig(a.settings)
}

func newMCPToken() string {
	buffer := make([]byte, 24)
	if _, err := rand.Read(buffer); err != nil {
		return ""
	}
	return hex.EncodeToString(buffer)
}

func (a *App) mcpTokenNow() string {
	a.mcpMu.Lock()
	defer a.mcpMu.Unlock()
	return a.mcpToken
}

// showMCPConfig opens the MCP settings dialog: start/stop the listener, change
// the bind address and inspect the exposed tools.
func (a *App) showMCPConfig() {
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}

	a.mcpMu.Lock()
	addr := a.mcpAddr
	a.mcpMu.Unlock()

	addrInput := ui.Input(&addr).Class("field").Placeholder(defaultMCPAddr)
	statusLabel := ui.Label("").Class("fieldLabel")
	addrHint := ui.Label("").Class("hint")
	httpLabel := ui.Label("").Class("hint")
	sseLabel := ui.Label("").Class("hint")
	formStatus := ui.Label("").Class("formStatus")
	tokenText := a.mcpTokenNow()
	tokenArea := ui.TextArea(&tokenText).Class("tokenArea")
	tokenArea.SetValue(tokenText)

	var toggleBtn *ui.ButtonWidget
	refresh := func() {
		running, currentAddr, url, errText := a.mcpSnapshot()
		if running {
			statusLabel.SetText("● 运行中 · " + currentAddr)
			addrHint.SetText("如需修改地址，请先停止服务")
			httpLabel.SetText("Streamable HTTP: " + url)
			sseLabel.SetText("SSE: " + strings.TrimSuffix(url, "/mcp") + "/sse")
			formStatus.SetText("")
			addrInput.SetEnabled(false)
			toggleBtn.SetText("停止服务")
		} else {
			statusLabel.SetText("○ 已停止")
			addrHint.SetText("启动后监听此地址")
			httpLabel.SetText("Streamable HTTP: —")
			sseLabel.SetText("SSE: —")
			formStatus.SetText(errText)
			addrInput.SetEnabled(true)
			toggleBtn.SetText("启动服务")
		}
	}

	var modal *ui.ModalWidget

	toggleBtn = ui.Button("启动服务").Class("primary")
	toggleBtn.OnClick(func() {
		running, _, _, _ := a.mcpSnapshot()
		if running {
			a.stopMCP()
			a.mcpMu.Lock()
			a.mcpDisabled = true
			a.mcpMu.Unlock()
			a.saveMCPSettings()
			refresh()
			return
		}
		next := strings.ReplaceAll(strings.TrimSpace(addrInput.Value()), " ", "")
		if next == "" {
			formStatus.SetText("请输入监听地址，例如 127.0.0.1:8756")
			return
		}
		a.mcpMu.Lock()
		a.mcpAddr = next
		a.mcpDisabled = false
		a.mcpMu.Unlock()
		a.startMCP()
		a.saveMCPSettings()
		refresh()
	})

	resetBtn := ui.Button("重置 Token").Class("danger")
	resetBtn.OnClick(func() {
		running, _, _, _ := a.mcpSnapshot()
		if running {
			a.stopMCP()
		}
		a.mcpMu.Lock()
		a.mcpToken = newMCPToken()
		tokenText = a.mcpToken
		a.mcpMu.Unlock()
		tokenArea.SetValue(tokenText)
		a.saveMCPSettings()
		if running {
			a.startMCP()
		}
		refresh()
		message := "Token 已重置，请更新 Agent 配置"
		if _, _, _, errText := a.mcpSnapshot(); errText != "" {
			message += "；" + errText
		}
		formStatus.SetText(message)
	})

	closeBtn := ui.Button("关闭")
	closeBtn.OnClick(func() { modal.Close() })

	tools := strings.Join([]string{
		"netser_list_sessions       列出会话",
		"netser_get_session         读取会话详情",
		"netser_create_session      创建 TCP/UDP/串口/MQTT 会话",
		"netser_connect             连接或开始监听",
		"netser_disconnect          断开或停止监听",
		"netser_remove_session      删除会话",
		"netser_send                非 MQTT 发送数据",
		"netser_publish             MQTT 发布",
		"netser_subscribe           MQTT 新增订阅",
		"netser_unsubscribe         MQTT 取消订阅",
		"netser_list_subscriptions  列出 MQTT 订阅",
		"netser_recent_messages     读取最近消息",
		"netser_clear_messages      清空消息历史",
	}, "\n")
	toolsValue := tools
	toolsArea := ui.TextArea(&toolsValue).Class("mcpTools")
	toolsArea.SetValue(tools)
	toolsArea.SetEnabled(false)

	content := ui.Column(
		ui.Label("MCP 服务").Class("modalTitle"),
		statusLabel,
		field("监听地址", addrInput),
		addrHint,
		ui.Row(toggleBtn, resetBtn, closeBtn).Gap(8),
		httpLabel,
		sseLabel,
		field("访问 Token", tokenArea),
		ui.Label("请求头：Authorization: Bearer <token>；可选中复制，如需更换请点“重置 Token”").Class("hint"),
		ui.Label("可用工具").Class("fieldLabel"),
		toolsArea,
		formStatus,
		ui.Label("默认只监听回环地址；该端口可控制本机会话，请勿暴露到不可信网络。").Class("hint"),
	).Padding(16).Gap(8)

	panel := ui.Label("").ID("mcpPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
	refresh()
}
