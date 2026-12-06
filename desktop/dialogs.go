package desktop

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

func (a *App) presentModal(modal *ui.ModalWidget) {
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}
	a.modal = modal
	modal.OnClose(func() {
		if a.modal == modal {
			a.modal = nil
		}
	})
	if err := a.win.ShowModal(modal); err != nil {
		a.modal = nil
		a.serviceError("打开对话框失败", err)
	}
}

type sessionForm struct {
	tab int

	name       string
	host       string
	clientPort string
	serverPort string
	timeout    string

	serialPort string
	baudRate   string
	dataBits   string
	stopBits   string
	parity     string

	mqttBroker       string
	mqttPort         string
	mqttClientID     string
	mqttUsername     string
	mqttPassword     string
	mqttTopics       string
	mqttPubTopic     string
	mqttTLS          bool
	mqttSkipVerify   bool
	mqttCleanSession bool
}

func (a *App) showNewSession() {
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}

	name := ""
	host := "127.0.0.1"
	clientPort := "8080"
	serverPort := "8080"
	timeout := "5"
	serialPort := ""
	baudRate := "9600"
	dataBits := "8"
	stopBits := "1"
	parity := "无校验"
	tab := 0

	mqttBroker := ""
	mqttPort := "1883"
	mqttClientID := ""
	mqttUsername := ""
	mqttPassword := ""
	mqttTopics := ""
	mqttPubTopic := ""
	mqttTLS := false
	mqttSkipVerify := false
	mqttCleanSession := true

	ports, err := a.svc.SerialPorts()
	if err != nil || len(ports) == 0 {
		ports = []string{"(未检测到串口)"}
	}

	nameInput := ui.Input(&name).Class("field").Placeholder("例如：调试板 A")
	hostInput := ui.Input(&host).Class("field").Placeholder("127.0.0.1")
	clientPortInput := ui.Input(&clientPort).Class("field").Placeholder("8080")
	serverPortInput := ui.Input(&serverPort).Class("field").Placeholder("8080")
	timeoutInput := ui.Input(&timeout).Class("field").Placeholder("5")
	serialInput := ui.Select(&serialPort, ports...).Class("field").Placeholder("选择串口")
	baudSelect := ui.Select(&baudRate, "4800", "9600", "19200", "38400", "57600", "115200").Class("field")
	dataSelect := ui.Select(&dataBits, "5", "6", "7", "8").Class("fieldNarrow")
	stopSelect := ui.Select(&stopBits, "1", "1.5", "2").Class("fieldNarrow")
	paritySelect := ui.Select(&parity, "无校验", "奇校验", "偶校验").Class("fieldNarrow")

	mqttBrokerInput := ui.Input(&mqttBroker).Class("fieldHalf").Placeholder("mqtt.example.com")
	mqttPortInput := ui.Input(&mqttPort).Class("fieldSmall").Placeholder("1883")
	mqttClientInput := ui.Input(&mqttClientID).Class("field").Placeholder("留空自动生成")
	mqttUserInput := ui.Input(&mqttUsername).Class("fieldHalf").Placeholder("用户名")
	mqttPassInput := ui.Password(&mqttPassword).Class("fieldHalf").Placeholder("密码")
	mqttTopicsInput := ui.Input(&mqttTopics).Class("field").Placeholder("topic/a, topic/b/#")
	mqttPubInput := ui.Input(&mqttPubTopic).Class("field").Placeholder("topic/test")
	tlsCheck := ui.Checkbox("TLS", &mqttTLS).OnChange(func(value bool) {
		if value && mqttPort == "1883" {
			mqttPort = "8883"
			mqttPortInput.SetValue(mqttPort)
		} else if !value && mqttPort == "8883" {
			mqttPort = "1883"
			mqttPortInput.SetValue(mqttPort)
		}
	})

	tcpClientPage := ui.Column(
		field("主机地址", hostInput),
		field("端口", clientPortInput),
		field("超时时间(秒)", timeoutInput),
	).Gap(8)
	tcpServerPage := ui.Column(
		field("监听端口", serverPortInput),
	).Gap(8)
	serialPage := ui.Column(
		field("串口", serialInput),
		field("波特率", baudSelect),
		ui.Row(
			field("数据位", dataSelect),
			field("停止位", stopSelect),
			field("校验位", paritySelect),
		).Gap(8),
	).Gap(8)
	mqttPage := ui.Column(
		ui.Row(
			field("Broker", mqttBrokerInput),
			field("端口", mqttPortInput),
		).Gap(8),
		field("Client ID", mqttClientInput),
		ui.Row(
			field("用户名", mqttUserInput),
			field("密码", mqttPassInput),
		).Gap(8),
		field("订阅主题（逗号分隔）", mqttTopicsInput),
		field("默认发布主题", mqttPubInput),
		ui.Row(
			tlsCheck,
			ui.Checkbox("跳过证书校验", &mqttSkipVerify),
			ui.Checkbox("Clean Session", &mqttCleanSession),
		).Gap(10),
	).Gap(8)

	formStatus := ui.Label("").Class("formStatus")
	var modal *ui.ModalWidget

	cancelBtn := ui.Button("取消").OnClick(func() {
		modal.Close()
	})
	createBtn := ui.Button("创建").Class("primary")
	createBtn.OnClick(func() {
		form := sessionForm{
			tab:  tab,
			name: name, host: host, clientPort: clientPort, serverPort: serverPort, timeout: timeout,
			serialPort: serialPort, baudRate: baudRate, dataBits: dataBits, stopBits: stopBits, parity: parity,
			mqttBroker: mqttBroker, mqttPort: mqttPort, mqttClientID: mqttClientID,
			mqttUsername: mqttUsername, mqttPassword: mqttPassword,
			mqttTopics: mqttTopics, mqttPubTopic: mqttPubTopic,
			mqttTLS: mqttTLS, mqttSkipVerify: mqttSkipVerify, mqttCleanSession: mqttCleanSession,
		}
		cfg, err := buildSessionConfig(form)
		if err != nil {
			formStatus.SetText(err.Error())
			return
		}
		if _, err := a.createSession(cfg); err != nil {
			formStatus.SetText(err.Error())
			return
		}
		modal.Close()
	})

	content := ui.Column(
		ui.Label("新建会话").Class("modalTitle"),
		field("会话名称", nameInput),
		ui.Tabs(&tab,
			ui.Tab("TCP 客户端", tcpClientPage),
			ui.Tab("TCP 服务端", tcpServerPage),
			ui.Tab("串口", serialPage),
			ui.Tab("MQTT", mqttPage),
		),
		formStatus,
		ui.Row(cancelBtn, createBtn).Gap(8),
	).Padding(16).Gap(10)

	panel := ui.Label("").ID("sessionPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
}

func field(label string, widget ui.Component) ui.Component {
	return ui.Column(
		ui.Label(label).Class("fieldLabel"),
		widget,
	).Gap(3)
}

func buildSessionConfig(form sessionForm) (nettool.SessionConfig, error) {
	timeoutSeconds, err := strconv.Atoi(strings.TrimSpace(form.timeout))
	if err != nil || timeoutSeconds < 1 {
		return nettool.SessionConfig{}, errors.New("超时时间必须是正整数")
	}
	if timeoutSeconds > 60 {
		timeoutSeconds = 60
	}

	cfg := nettool.SessionConfig{
		Name:    strings.TrimSpace(form.name),
		Timeout: time.Duration(timeoutSeconds) * time.Second,
	}

	switch form.tab {
	case 0:
		cfg.Kind = nettool.KindTCPClient
		cfg.Host = strings.TrimSpace(form.host)
		value, err := strconv.Atoi(strings.TrimSpace(form.clientPort))
		if err != nil {
			return cfg, errors.New("端口必须是数字")
		}
		cfg.Port = value

	case 1:
		cfg.Kind = nettool.KindTCPServer
		value, err := strconv.Atoi(strings.TrimSpace(form.serverPort))
		if err != nil {
			return cfg, errors.New("端口必须是数字")
		}
		cfg.Port = value

	case 2:
		cfg.Kind = nettool.KindSerial
		if strings.HasPrefix(form.serialPort, "(") {
			return cfg, errors.New("未检测到可用串口")
		}
		baud, err := strconv.Atoi(form.baudRate)
		if err != nil {
			return cfg, errors.New("波特率必须是数字")
		}
		bits, err := strconv.Atoi(form.dataBits)
		if err != nil {
			return cfg, errors.New("数据位必须是数字")
		}
		stop, err := strconv.ParseFloat(form.stopBits, 64)
		if err != nil {
			return cfg, errors.New("停止位必须是数字")
		}
		parityValue, ok := map[string]string{
			"无校验": "none",
			"奇校验": "odd",
			"偶校验": "even",
		}[form.parity]
		if !ok {
			return cfg, errors.New("请选择校验位")
		}
		cfg.Serial = nettool.SerialConfig{
			Port:     form.serialPort,
			BaudRate: baud,
			DataBits: bits,
			StopBits: stop,
			Parity:   parityValue,
		}

	case 3:
		cfg.Kind = nettool.KindMQTT
		port, err := strconv.Atoi(strings.TrimSpace(form.mqttPort))
		if err != nil {
			return cfg, errors.New("MQTT 端口必须是数字")
		}
		cfg.MQTT = nettool.MQTTConfig{
			Broker:       form.mqttBroker,
			Port:         port,
			ClientID:     form.mqttClientID,
			Username:     form.mqttUsername,
			Password:     form.mqttPassword,
			UseTLS:       form.mqttTLS,
			SkipVerify:   form.mqttSkipVerify,
			Topics:       form.mqttTopics,
			PubTopic:     form.mqttPubTopic,
			CleanSession: form.mqttCleanSession,
			KeepAlive:    30,
		}

	default:
		return cfg, errors.New("请选择会话类型")
	}
	return cfg, nil
}

func (a *App) showConfirm(title, message string, onConfirm func()) {
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}

	var modal *ui.ModalWidget
	cancelBtn := ui.Button("取消")
	confirmBtn := ui.Button("确定").Class("danger")
	cancelBtn.OnClick(func() { modal.Close() })
	confirmBtn.OnClick(func() {
		modal.Close()
		onConfirm()
	})

	content := ui.Column(
		ui.Label(title).Class("modalTitle"),
		ui.Label(message),
		ui.Row(cancelBtn, confirmBtn).Gap(8),
	).Padding(18).Gap(12)

	panel := ui.Label("").ID("confirmPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
}

func (a *App) showMessageDetail() {
	index := a.messageTable.Selected()
	if index < 0 || index >= len(a.filtered) {
		a.setStatus("请先选择一条消息")
		return
	}
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}

	message := a.filtered[index]
	title := fmt.Sprintf("%s · %s · %d 字节",
		directionLabel(message.Direction),
		formatTimestamp(message.Timestamp, true),
		message.ByteLength(),
	)
	text := formatDetail(message)
	area := ui.TextArea(&text).Class("detailArea")
	area.SetValue(text)
	area.SetSelection(0, 0)

	var modal *ui.ModalWidget
	closeBtn := ui.Button("关闭").Class("primary")
	closeBtn.OnClick(func() { modal.Close() })

	content := ui.Column(
		ui.Label(title).Class("modalTitle"),
		area,
		ui.Row(closeBtn).Gap(8),
	).Padding(16).Gap(10)

	panel := ui.Label("").ID("detailPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
}

func (a *App) showAbout() {
	if a.modal != nil {
		a.setStatus("请先关闭当前对话框")
		return
	}

	var modal *ui.ModalWidget
	closeBtn := ui.Button("关闭").Class("primary")
	closeBtn.OnClick(func() { modal.Close() })

	content := ui.Column(
		ui.Label("Netser").Class("modalTitle"),
		ui.Label("版本 "+Version),
		ui.Label("原生 Go + meltemi 网络调试工具"),
		ui.Label("支持 TCP 客户端、TCP 服务端、串口和 MQTT"),
		ui.Row(closeBtn).Gap(8),
	).Padding(20).Gap(10)

	panel := ui.Label("").ID("aboutPanel")
	modal = ui.Modal(ui.Stack(panel, content))
	a.presentModal(modal)
}
