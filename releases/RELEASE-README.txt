# Netser v2.0.0 发布包

## 文件说明
- `netser-windows-amd64.exe` - Windows x64 可执行文件
- `netser-windows-amd64-v2.0.0.zip` - Windows x64 压缩包

## 使用方法
1. 下载对应架构的文件
2. 解压后双击运行 `netser-windows-amd64.exe`
3. 开始使用网络调试功能

## 功能特性
- TCP 客户端 / 服务端、UDP 客户端 / 服务端、串口、MQTT 3.1.1
- 消息表格、搜索筛选、详情查看、十六进制与文本收发、TXT 导出
- 内置 MCP 服务（Streamable HTTP + SSE，Token 鉴权），Agent 可操作会话
- 明暗主题、自动滚动、时间戳、发送历史

## 系统要求
- Windows 10 / 11 x64
- OpenGL 3.3 兼容驱动

构建时间: 2026/12/06
版本: v2.0.0

## 备注
- 本版本为 Go + meltemi 原生实现，不再依赖 WebView2。
- 配置、日志与 MCP Token 保存在当前用户目录（`%AppData%\Netser`、`%LocalAppData%\Netser`）。
- 仅提供 Windows amd64 构建；Linux 构建由 GitHub Actions 发布。
