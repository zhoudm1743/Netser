# Netser

Netser 是一个使用 **Go + [meltemi](https://github.com/zhoudm1743/meltemi)** 编写的原生桌面网络调试工具。界面由 meltemi 自绘，不依赖 Wails、WebView、HTML 或 JavaScript。

支持 TCP 客户端、TCP 服务端、UDP 客户端、UDP 服务端、串口和 MQTT；内置 MCP 服务，Agent 可以通过本地端口直接操作会话、收发数据和管理订阅。

## 功能

| 能力 | 说明 |
| --- | --- |
| TCP 客户端 | 连接远程 TCP 服务，实时收发；文本/十六进制、行尾可选 |
| TCP 服务端 | 监听端口，支持多个客户端；可按“全部客户端”广播或指定对端发送 |
| UDP 客户端 | 绑定本地端口（0 为自动），发送到指定远端，接收并显示来源对端 |
| UDP 服务端 | 绑定监听端口，接收任意对端数据；可回复最近对端或指定对端 |
| 串口 | 枚举系统串口，配置波特率、数据位、停止位、校验位 |
| MQTT | MQTT 3.1.1，支持 Broker、Client ID、用户名/密码、TLS、Clean Session、KeepAlive、QoS、Retain；Payload 可留空，配合 Retain 可清除保留消息 |
| 自动重连 | TCP 客户端/串口/MQTT 支持断线自动重连，按 1/2/5/10/30/60 秒退避；新建默认开启，可右键切换；手动断开立即取消 |
| 状态时间线 | 连接、断开、重连、失败写入消息时间线；方向筛选可选“系统” |
| 会话管理 | 新建、复制、删除；配置持久化；启动自动选中上次会话；自动重连配置按会话保存 |
| 消息视图 | 时间、方向、对端/主题、字节数、内容；紧凑预览，完整内容看详情 |
| 搜索筛选 | 全量历史关键字过滤（文本/HEX/对端/主题）、方向筛选、MQTT 主题筛选；界面最多展示前 5000 条匹配 |
| 导出 | 流式导出全部消息或当前筛选结果（覆盖完整历史），带进度和实际条数 |
| 发送辅助 | 文本/十六进制、行尾（无/LF/CR/CRLF）、最近发送历史 |
| MQTT 工作流 | 独立发布面板、运行时订阅管理、按订阅主题过滤、主题/QoS/Retain 按会话保存 |
| 状态反馈 | 独立底部状态栏；错误、丢弃计数、MCP 监听状态不挤占工具栏 |
| 主题 | 明/暗两套样式，暗色表格使用深色表头 |
| MCP 服务 | Streamable HTTP + SSE，Token 鉴权，支持启停、改端口和重置 Token |
| 自检 | `--smoke` 跑通创建、连接、发送、接收，并校验筛选和导出 |

## 界面

主窗口由四部分组成：

- **左侧会话栏**：名称与连接状态；新建、删除；右键可连接、复制、删除、清空。
- **消息区**：工具栏包含消息计数、自动滚动、显示时间、十六进制显示、跳到最新、详情；第二行是搜索、方向/主题筛选、导出和清空。
- **发送区**：普通会话显示文本/十六进制、行尾和历史；MQTT 会话自动切换为“MQTT 发布”面板，包含主题、QoS、Retain 和发布按钮。
- **底部状态栏**：左侧显示最近状态，右侧显示丢弃消息数和 MCP 监听地址。

消息表格默认最多显示 2 行 / 180 字符，避免一条长报文占满屏幕；完整十六进制和文本在“详情”中查看，详情打开时内容默认全选，可直接 `Ctrl+C` 复制。

## 使用

1. 点击左上 **新建**，在“会话类型”下拉框中选择 TCP 客户端、TCP 服务端、UDP 客户端、UDP 服务端、串口或 MQTT，填写参数后创建。
2. 选中会话，点击右上 **连接**。TCP 服务端开始监听，UDP 服务端绑定端口，MQTT 连接 Broker 并订阅初始主题。新建 TCP 客户端、串口或 MQTT 会话时可勾选 **断线自动重连**；已有会话可在右键菜单切换。
3. TCP/串口/UDP 在发送区输入内容。勾选 **十六进制** 时输入形如 `48 65 6C 6C 6F`；行尾可选无/LF/CR/CRLF。TCP 服务端可选“全部客户端”或指定对端；UDP 服务端默认“自动选择”最近对端。
4. MQTT 连接后使用 **MQTT 发布** 面板：填写主题（留空使用会话默认发布主题）、选择 QoS、按需勾选 Retain，点击 **发布**。Payload 留空可发送零长度消息，配合 Retain 可清除 Broker 上的保留消息。工具栏 **订阅** 打开订阅管理，可运行时新增或取消主题；“全部主题”下拉框按订阅主题过滤消息。
5. 搜索框输入即过滤，清空即恢复全部；方向下拉立即生效；MQTT 还可按主题过滤。搜索和导出基于完整历史，不受界面 2000 条镜像限制；搜索结果最多显示前 5000 条，导出包含全部匹配。点击 **导出全部**，或在消息右键菜单选择 **导出筛选结果…**。
6. 选中消息后点击 **详情** 查看完整 HEX、文本、对端/主题、QoS 和 Retain。
7. **清空** 和 **删除会话** 都需要确认，只影响当前会话。
8. 消息历史仅保留在本次运行期间；需要留证时先导出 TXT。

### 会话行为

- 会话配置会持久化，重启后恢复为未连接状态。
- 启动时自动选中上次会话；删除当前会话后自动选中相邻会话。
- 每个会话独立保存发送草稿、十六进制、行尾以及 MQTT 主题/QoS/Retain，切换会话不会串状态。
- TCP 服务端选中的客户端断开后，对端下拉会显示“（已断开）”，发送按钮禁用，**不会自动退回广播**。
- TCP 客户端/串口/MQTT 开启自动重连后，意外断线按 1/2/5/10/30/60 秒退避重连；新建会话默认开启，可在会话右键菜单切换；手动断开、删除会话或应用退出会取消重连。
- 复制 MQTT 会话会清空 Client ID 并由新会话自动生成，避免两个在线客户端互踢。
- 连接、断开、重连、失败和取消重连都会写入消息时间线，方向筛选可选择“系统”。

### 快捷键

| 快捷键 | 操作 |
| --- | --- |
| `Ctrl+N` | 新建会话 |
| `Ctrl+K` | 连接 / 断开 / 停止监听 |
| `Ctrl+S` | 发送 / 发布 |
| `Ctrl+Shift+D` | 删除会话 |
| `Ctrl+Shift+L` | 清空当前会话消息 |
| `Ctrl+Shift+H` | 发送历史 |
| `Ctrl+E` | 跳到最新消息 |
| `Ctrl+Shift+F` | 应用当前筛选 |
| `Ctrl+Shift+E` | 导出全部消息 |
| `Ctrl+Q` | 退出 |

## MCP 服务

应用启动后默认在 `127.0.0.1:8756` 提供 MCP 服务：

- Streamable HTTP：`http://127.0.0.1:8756/mcp`
- 旧版 SSE：`http://127.0.0.1:8756/sse`

在应用内打开 **帮助 → MCP 服务…**：

- 查看运行状态和当前监听地址
- 用单一按钮 **启动服务 / 停止服务**
- 运行中地址只读；停止后可修改端口再启动
- 查看访问 Token、重置 Token
- 查看可用工具列表

所有 MCP 请求都必须携带 Token：

```http
Authorization: Bearer <token>
```

通用 MCP 客户端配置示例：

```json
{
  "mcpServers": {
    "netser": {
      "type": "http",
      "url": "http://127.0.0.1:8756/mcp",
      "headers": {
        "Authorization": "Bearer <在 MCP 服务窗口查看的 token>"
      }
    }
  }
}
```

启动参数（会覆盖配置）：

```bash
./dist/netser --mcp-addr 127.0.0.1:8756   # 自定义监听地址
./dist/netser --mcp-disable               # 本次启动关闭 MCP 服务
```

可用工具：

| 工具 | 作用 |
| --- | --- |
| `netser_list_sessions` | 列出会话 ID、类型、状态、地址、对端和订阅 |
| `netser_get_session` | 读取单个会话详情 |
| `netser_create_session` | 创建任意类型的会话 |
| `netser_connect` / `netser_disconnect` | 连接、断开或停止监听 |
| `netser_remove_session` | 删除会话及历史 |
| `netser_send` | TCP/串口/UDP 发送，支持文本/十六进制与行尾 |
| `netser_publish` | MQTT 发布，支持主题、QoS、Retain |
| `netser_subscribe` / `netser_unsubscribe` / `netser_list_subscriptions` | MQTT 订阅管理 |
| `netser_recent_messages` | 读取最近消息，返回文本和十六进制 |
| `netser_clear_messages` | 清空会话历史 |

Agent 创建的会话、连接状态、收发消息和清空操作会实时同步到桌面界面。

**安全说明**：服务默认只监听回环地址，Token 首次启动自动生成并保存在本机 `config.json`（文件权限 `0600`）。重置 Token 会重启服务并使旧客户端立即失效。不要把监听地址改为 `0.0.0.0` 暴露给不可信网络。

## 平台与限制

| 平台 | 状态 |
| --- | --- |
| Linux (X11) | 已在本机验证 |
| Windows 10/11 (amd64) | 已在 Windows 10 22H2 amd64 验证；需要 MinGW-w64 与 cgo |
| macOS | 不支持（meltemi 尚无 macOS 后端） |

已知限制：

- MQTT 基于 MQTT 3.1.1（paho），不支持 MQTT 5；自动重连默认在新建 TCP 客户端/串口/MQTT 会话时开启，可右键切换；手动断开后不会在后台恢复。
- Windows ARM64 暂无官方构建：发布流程只提供 amd64 产物。
- 消息历史只在本次运行期间保留，重启后不会恢复。
- 界面最多镜像 2000 条消息，切换会话回读最近 1000 条；搜索结果最多展示前 5000 条，导出仍包含全部匹配；事件队列满时底部状态栏会显示“已丢弃 N 条”，完整历史可用导出核对。
- Windows 下 meltemi 尚未实现输入法预编辑/候选框定位，已提交字符仍可输入。
- 原生文件对话框依赖桌面 portal；不可用时导出会返回明确错误。
- 会话配置和 MQTT 凭据以明文保存在本机 `config.json`，请勿在共享机器上保存生产凭据。
- meltemi 暂未暴露程序化剪贴板写入和控件聚焦接口；消息详情目前采用“打开即全选 + Ctrl+C”的方式复制。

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

Linux 下输入法由 meltemi 的 XIM 后端启用；自动化环境可设置 `NETSER_DISABLE_IME=1` 关闭。

## 数据与日志

- 配置：`os.UserConfigDir()/Netser/config.json`（原子写入，保留 `config.json.bak`；解析失败自动回退备份）
  - 主题、会话配置、MCP 地址/Token/启停状态、上次会话、窗口尺寸
  - 文件权限 `0600`
- 日志：`os.UserCacheDir()/Netser/logs/netser.log`（超过 5 MB 时重建）
- 消息：`os.UserCacheDir()/Netser/messages/run-*`（每个进程独立，退出时清理）

## 项目结构

```
Netser/
├── main.go                 # 入口：参数、日志、图标、meltemi 启动
├── desktop/                # meltemi UI 层
│   ├── app.go              # 应用状态、事件泵、搜索轮询
│   ├── window.go           # 主窗口、菜单、控件创建
│   ├── layout.go           # 按会话类型切换内容树
│   ├── actions.go          # 会话/连接/发送/删除/复制动作
│   ├── dialogs.go          # 新建会话、确认、详情、关于
│   ├── mqtt_ui.go          # MQTT 订阅管理对话框
│   ├── mcp.go              # MCP 服务生命周期与配置窗口
│   ├── reconnect.go        # 断线自动重连、退避与取消
│   ├── messages.go         # 消息表刷新
│   ├── filter.go           # 全量历史搜索、方向/主题筛选、对端选择
│   ├── export.go           # 全量/筛选结果流式导出
│   ├── send_history.go     # 发送历史、按会话保存的 composer 状态
│   ├── persistence.go      # 会话配置恢复/保存
│   ├── format.go           # 时间/十六进制/文本格式化
│   ├── theme.go            # 明暗主题、运行时布局高度
│   ├── config.go           # 配置原子读写、备份恢复
│   ├── smoke.go            # --smoke 端到端自检
│   └── styles/             # light.css / dark.css
├── internal/mcpserver/     # MCP 服务（Streamable HTTP/SSE + Token 鉴权 + 工具）
├── internal/nettool/       # 传输与存储核心
│   ├── types.go            # 会话、消息、事件模型
│   ├── service.go          # 会话 CRUD、连接、发送、历史
│   ├── state.go            # 带代际的会话运行状态
│   ├── transport.go        # TCP/串口读写循环
│   ├── udp.go              # UDP 绑定、收发与对端跟踪
│   ├── mqtt.go             # MQTT 连接、订阅、发布
│   ├── store.go            # SQLite（torm）消息存储
│   └── events.go           # 非阻塞事件队列
├── build/                  # 应用图标
├── build-local.sh
├── build-windows.bat
└── build-windows.sh
```

## 开发

```bash
go build ./...
go vet ./...
go test ./...
```

依赖版本：

- `github.com/zhoudm1743/meltemi v0.3.3`
- `github.com/modelcontextprotocol/go-sdk v1.9.0`
- `github.com/eclipse/paho.mqtt.golang v1.5.1`
- `github.com/zhoudm1743/torm v1.6.2-0.20261206120117-37ae4ae273d3`
- `modernc.org/sqlite v1.64.0`

实现说明：

- 会话运行状态由带 epoch 的 `sessionState` 管理，连接/断开与读写循环不会互相复活旧状态。
- 搜索/方向/主题筛选先即时过滤界面镜像，再由 SQLite 查询完整历史替换结果；搜索结果最多渲染 5000 条，导出不受此限制。
- 导出按页流式写入临时文件再重命名，内存占用与历史大小无关；失败不会留下半个目标文件。
- 消息存储使用 SQLite（torm + modernc.org/sqlite，纯 Go 驱动），每次进程启动创建独立 `run-*` 目录，退出时清理。
- SQLite 驱动通过 `github.com/zhoudm1743/torm/driver/sqlite` 按需注册，发布包不会链接 MySQL/PostgreSQL/SQL Server 驱动。
- 消息库使用 WAL + `synchronous=OFF`，因为历史仅在本次运行期间有效，以换取收包路径的写入吞吐。
- UI 使用按会话类型切换的内容树：普通、TCP 服务端、UDP 服务端、MQTT 各自只显示相关控件。
- 系统事件以 `DirectionSystem` 消息写入同一时间线，和收发数据一起搜索、筛选和导出。
- 自动重连由 UI 控制器按会话退避调度；只有曾经成功连接过的会话才会自动重连，恢复的已保存会话不会在启动时自动拨号。
- 配置写入使用临时文件 + rename，并保留上一份有效 `config.json.bak`，避免断电/崩溃导致配置归零。
- 表格排序显式关闭（`Sortable(false)`），因为 `Selected()` 直接作为内部切片的索引；排序会破坏这层映射。
- `--smoke` 使用本地 TCP 回显服务，验证创建、连接、发送、接收、筛选和导出。

## 许可证

MIT
