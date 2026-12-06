# Netser 构建指南

Netser 现在是纯 Go 原生应用，依赖 meltemi（GLFW + OpenGL 自绘），构建时需要 cgo 和 C 编译器。

## 环境要求

- Go 1.26+
- `CGO_ENABLED=1`
- C 编译器
- OpenGL 3.3 兼容驱动

Linux 额外依赖：

```bash
sudo apt install build-essential pkg-config xorg-dev libgl1-mesa-dev libdbus-1-dev
```

Windows 额外依赖：

- MinGW-w64 gcc（POSIX 线程、UCRT 版本）在 `PATH` 中
- `CGO_ENABLED=1`

## 本地构建

### Linux

```bash
./build-local.sh
./dist/netser
```

等价命令：

```bash
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/netser .
```

### Windows

在 Windows 终端运行：

```bat
build-windows.bat
dist\netser.exe
```

脚本会带上 `-H=windowsgui`，避免启动时弹出控制台窗口；日志写入用户缓存目录。

### 从 Linux 交叉编译 Windows

安装 MinGW-w64 后：

```bash
./build-windows.sh
```

### 运行自检

```bash
DISPLAY=:0 ./dist/netser --smoke
```

`--smoke` 会启动本地 TCP 回显服务，创建并连接一个客户端会话，发送 `ping`，确认收到回显后退出。成功时输出 `SMOKE PASS` 并返回 0。

Linux 自动化环境可设置 `NETSER_DISABLE_IME=1` 跳过 meltemi 的 XIM 初始化。

## GitHub Actions 发布

工作流：`.github/workflows/release.yml`

触发方式：

- 推送 `v*` 标签
- 在 Actions 页面手动触发 `Release Build`

产物：

- `netser-linux-amd64.tar.gz`
- `netser-windows-amd64.zip`

工作流会：

1. Linux 安装 X11/OpenGL/DBus 开发库
2. Windows 通过 MSYS2 UCRT64 安装 MinGW-w64
3. 运行 `go vet ./...`
4. 构建并打包
5. 标签触发时创建 GitHub Release 并上传产物

macOS 已不在支持范围内：meltemi 当前没有 macOS 后端。

## 版本号

当前版本常量在 `desktop/app.go` 的 `Version`，窗口标题和关于对话框都会读取它。发布时：

1. 修改 `desktop/app.go` 的 `Version`
2. 可选修改 `README.md` 中的说明
3. 提交并创建标签：

```bash
git tag -a v1.0.2 -m "Release v1.0.2"
git push origin v1.0.2
```

## 常见问题

### `cgo: C compiler not found`

确认 `CGO_ENABLED=1`，并安装 gcc/clang。Windows 需要 MinGW-w64。

### Linux 编译缺少头文件

安装 `xorg-dev libgl1-mesa-dev libdbus-1-dev`；不同发行版包名略有差异。

### `go: module github.com/zhoudm1743/meltemi ... requires go >= 1.26`

升级 Go 到 1.26 或更高版本；项目 `go.mod` 已声明 `go 1.26.0`。

### 无法创建窗口

meltemi 使用 GLFW + OpenGL。确认有可用的 X11 显示（`DISPLAY`）和 OpenGL 3.3 驱动；Windows 需要可用的显卡驱动。

### Windows 运行时没有日志

发布构建使用 `-H=windowsgui`，控制台不可见。查看 `%LocalAppData%\Netser\logs\netser.log`。
