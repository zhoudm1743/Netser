# Netser v2.0.4 发布包

## 文件说明
- `netser-windows-amd64.exe` - Windows x64 可执行文件
- `netser-windows-amd64-v2.0.4.zip` - Windows x64 压缩包

## 使用方法
1. 下载对应架构的文件
2. 解压后双击运行 `netser-windows-amd64.exe`
3. 开始使用网络调试功能

## 功能特性
- TCP 客户端 / 服务端、UDP 客户端 / 服务端、串口、MQTT 3.1.1（含 TLS）
- 全量历史搜索、流式导出、消息详情与 TXT 留证
- 断线自动重连（1/2/5/10/30/60 秒退避）与系统时间线
- MQTT 空 payload 清除 retained；复制会话自动生成新 Client ID
- 配置原子写与 `.bak` 自动恢复
- 内置 MCP 服务（Streamable HTTP + SSE，Token 鉴权），Agent 可操作会话
- 明暗主题、自动滚动、时间戳、发送历史

## 修复
- 底部状态栏在长状态文本或窗口缩放时被挤压、移出窗口的问题
- 状态栏固定到底部，右侧 MCP 信息和丢弃计数始终保留空间

## 系统要求
- Windows 10 / 11 x64
- OpenGL 3.3 兼容驱动

构建时间: 2026/12/06
版本: v2.0.4

## 备注
- 本版本为 Go + meltemi 原生实现，不依赖 WebView2。
- 配置、日志与 MCP Token 保存在当前用户目录（`%AppData%\Netser`、`%LocalAppData%\Netser`）。
- 消息历史仅在本次运行期间保留，使用临时 SQLite 库，退出时清理。
- 仅提供 Windows amd64 构建；Linux 构建由 GitHub Actions 发布。
