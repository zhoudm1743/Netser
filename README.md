# Netser

Netser 是一个使用 **Go + [meltemi](https://github.com/zhoudm1743/meltemi)** 编写的原生桌面网络调试工具，支持 TCP 客户端、TCP 服务端、UDP 客户端、UDP 服务端、串口和 MQTT。界面由 meltemi 自绘，不再使用 Wails、WebView、HTML 或 JavaScript。

## 功能

- **TCP 客户端**：连接远程 TCP 服务，实时收发
- **TCP 服务端**：监听端口，支持多个客户端；消息带对端地址，可发送给全部或指定客户端
- **UDP 客户端**：绑定本地端口（0 为自动），发送到指定远端，接收来源对端的数据报
- **UDP 服务端**：绑定监听端口，接收任意对端的数据报，可回复最近对端或顶部选择的对端
- **串口**：枚举系统串口，配置波特率、数据位、停止位、校验位
- **MQTT**：MQTT 3.1.1 客户端，支持 Broker、Client ID、用户名/密码、TLS、Clean Session、KeepAlive；连接后自动订阅初始主题，运行时可增删订阅
- **会话管理**：左侧会话栏展示名称与状态；添加、连接/断开、删除；会话配置持久化，重启恢复为未连接
- **消息视图**：时间、方向、对端/主题、字节数、内容；表格自动换行，支持多行报文，发送/接收方向用颜色区分；MQTT 消息显示主题、QoS、Retain
- **搜索与导出**：按关键字（文本/HEX/对端/主题）、方向或 MQTT 主题筛选；导出当前会话全部消息为 TXT
- **发送**：文本/十六进制、行尾（无/LF/CR/CRLF）、最近发送历史（Ctrl+H）、快捷发送；MQTT 使用独立的“发布”面板，可设置主题、QoS 和 Retain
- **显示选项**：自动滚动跟随；手动选行自动暂停；Ctrl+E 跳到最新；显示时间、十六进制显示
- **主题**：明/暗两套样式，暗色表格使用深色表头；配置持久化
- **工作台布局**：左侧会话栏、中间消息日志、底部常驻发送面板；MQTT 会话自动切换为发布面板，订阅管理与主题筛选位于消息工具栏
- **原生菜单与快捷键**：新建、连接、发送、清除、筛选、导出等
- **右键菜单**：会话表可连接/断开、删除、清空；消息表可查看详情、导出、清空当前会话
- **顶部瞬时通知**：连接、发送等失败提示
- **自检**：`--smoke` 会跑通创建、连接、发送、接收，并校验筛选和导出内容

## 平台

| 平台 | 状态 |
| --- | --- |
| Linux (X11) | 已在本机验证 |
| Windows 10/11 (amd64) | 支持构建；需要 MinGW-w64 与 cgo |
| macOS | 不支持（meltemi 尚无 macOS 后端） |

已知限制：

- Windows 下 meltemi 尚未实现输入法预编辑/候选框定位，已提交的字符仍可输入。
- 原生文件对话框依赖桌面 portal；不可用时导出会返回明确错误。
- 消息历史只在本次运行期间保留；需要留证时使用“导出”保存为 TXT。
- MQTT 目前基于 MQTT 3.1.1（paho），不支持 MQTT 5；断线后不会自动重连，需要手动点击连接。
- MQTT 用户名/密码随会话配置保存在本机 `config.json` 中（明文），请勿在共享机器上保存生产凭据。

## 环境要求

- Go 1.26 或更高版本
- cgo（`CGO_ENABLED=1`）和 C 编译器
- OpenGL 3.3 兼容驱动

Linux 还需要 X11/OpenGL/DBus 开发库：

```bash
sudo apt install build-essential pkg-config xorg-dev libgl1-mesa-dev libdbus-1-dev
```

Windows 需要 MinGW-w64 gcc 在 `PATH` 中，并设置 `CGO_ENABLED=1`。

## 构建与运行

Linux：

```bash
./build-local.sh
./dist/netser
```

或直接：

```bash
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/netser .
```

Windows：

```bat
build-windows.bat
dist\netser.exe
```

在 Linux 上交叉编译 Windows 版本（需要 `x86_64-w64-mingw32-gcc`）：

```bash
./build-windows.sh
```

运行自检：

```bash
DISPLAY=:0 ./dist/netser --smoke
```

Linux 下输入法由 meltemi 的 XIM 后端启用；如需在自动化环境里关闭输入法，可设置 `NETSER_DISABLE_IME=1`。

## 使用

1. 点击左侧 **新建**，在弹窗中选择 TCP 客户端、TCP 服务端、UDP 客户端、UDP 服务端、串口或 MQTT，填写参数后创建；配置会保存，重启后恢复为未连接。
2. 选中会话，点击右上 **连接**。TCP 服务端可同时接入多个客户端，状态会显示客户端数量。
3. 在底部发送面板输入文本；勾选 **十六进制** 时输入形如 `48 65 6C 6C 6F` 的数据；行尾可选无/LF/CR/CRLF，Ctrl+H 打开最近发送历史。TCP 服务端可在“全部客户端/具体对端”之间选择发送目标；UDP 服务端默认“自动选择”最近对端，也可指定具体对端。
4. MQTT 会话连接后，底部显示 **MQTT 发布** 面板：填写主题（留空使用默认发布主题）、选择 QoS、按需勾选 Retain，然后点击 **发布**。工具栏的 **订阅** 可打开订阅管理，运行时添加或取消主题；主题下拉框用于按订阅主题过滤消息。
5. UDP 客户端填写远端主机/端口，发送默认发往该地址；UDP 服务端只需监听端口，接收任意对端数据后可在顶部“自动选择/具体对端”中切换回复目标。
6. 消息会出现在中间表格，支持多行报文和发送/接收颜色；选中一行后点击 **详情** 可看到完整十六进制、文本、对端/主题和 QoS。
7. 搜索框输入关键字后点击 **筛选**（或 Ctrl+Shift+F），可再配合“全部/发送/接收”方向筛选；MQTT 还可按主题筛选；点击 **导出** 或 Ctrl+Shift+E 保存当前会话全部消息为 TXT。
8. 手动选中旧消息会暂停自动跟随；Ctrl+E 或 **跳到最新** 恢复跟随。
9. **清空** 需要确认，只清空当前会话的历史。

## 项目结构

```
Netser/
├── main.go                 # 入口：日志、图标、meltemi 启动
├── desktop/                # meltemi UI 层
│   ├── app.go              # 应用状态、事件泵
│   ├── window.go           # 主窗口、菜单、控件创建
│   ├── layout.go           # 按会话类型切换内容树（MQTT 发布面板 / 服务端对端选择）
│   ├── mqtt_ui.go          # 订阅管理对话框
│   ├── actions.go          # 会话/连接/发送动作
│   ├── messages.go         # 消息表刷新
│   ├── dialogs.go          # 新建会话、确认、详情、关于
│   ├── filter.go           # 关键字/方向筛选、对端选择
│   ├── export.go           # 导出 TXT（原生保存对话框）
│   ├── send_history.go     # 发送历史、行尾、跳到最新
│   ├── persistence.go      # 会话配置恢复/保存
│   ├── format.go           # 时间/十六进制/文本格式化
│   ├── theme.go            # 明暗主题、运行时布局高度
│   ├── config.go           # 主题 + 会话配置持久化
│   ├── smoke.go            # --smoke 端到端自检
│   └── styles/             # light.css / dark.css
├── internal/nettool/       # 传输与存储核心
│   ├── types.go            # 会话、消息、事件模型
│   ├── service.go          # 会话 CRUD、连接、发送、历史
│   ├── state.go            # 带代际的会话运行状态
│   ├── transport.go        # TCP/串口读写循环
│   ├── udp.go              # UDP 客户端/服务端绑定、收发与对端跟踪
│   ├── mqtt.go             # MQTT 连接、订阅、发布
│   ├── store.go            # bbolt 消息存储
│   └── events.go           # 非阻塞事件队列
├── build/                  # 应用图标
├── build-local.sh
├── build-windows.bat
└── build-windows.sh
```

## 数据与日志

- 配置：`os.UserConfigDir()/Netser/config.json`（主题 + 会话配置）
- 日志：`os.UserCacheDir()/Netser/logs/netser.log`（超过 5 MB 时重建）
- 消息：`os.UserCacheDir()/Netser/messages/run-*`（每个进程独立，退出时清理；消息历史仅本次运行）

## 开发

```bash
go build ./...
go vet ./...
```

meltemi 当前以 `github.com/zhoudm1743/meltemi v0.3.2` 引入。

表格排序在 Netser 中显式关闭（`Sortable(false)`），因为 `Selected()` 被当作内部会话/筛选后消息切片的索引；启用排序会改变显示顺序，破坏这层映射。消息表使用 0.3.2 的自动换行、富文本单元格与 `ScrollTo`，实现多行消息、方向颜色和“只滚动不改选中”的自动跟随。

## 许可证

MIT
