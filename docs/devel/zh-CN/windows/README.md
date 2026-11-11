## Windows 编译与使用手册

本手册介绍如何将 `harness chat`（连接 `oai-chat-apiserver` 的全屏 IM 聊天 TUI）编译为 Windows 可执行程序，并做到**双击即可进入聊天界面**、体验与 Linux 终端保持一致。

### 1. 支持情况概览

`harness chat` 的 TUI 链路对 Windows 友好，无需 CGO、无需安装额外系统依赖：

| 维度 | 说明 |
|---|---|
| 交叉编译 | `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 即可编译，无需 Windows 交叉编译器 |
| 本地存储 | 纯 Go 的 `modernc.org/sqlite`，数据落盘到 `%USERPROFILE%\.harness\harness.db` |
| TUI 框架 | `charm.land/bubbletea/v2` 自带 Windows VT（虚拟终端）支持，自动开启 raw 模式 |
| 渲染 | 全 ANSI（lipgloss / glamour markdown / 半块图片），Windows Terminal 原生支持 |
| 中文显示 | 程序启动时自动把控制台码页切到 UTF-8（`internal/harness/cmd/console_windows.go`） |
| 剪贴板 | OSC52 + `clip.exe` 原生 fallback（`internal/harness/chat/tui/clipboard.go`） |

### 2. 前置条件

**运行时（目标 Windows 机器）：**

- 推荐使用 **Windows Terminal**（Win11 默认自带）。这是体验与 Linux 一致的前提——真彩、emoji、框线、OSC52 剪贴板均与 Linux 终端一致。
- 旧版 conhost 也能运行（程序已自动切换 UTF-8 码页），但 emoji/字符宽度可能略差，属终端自身限制。

**编译时（Linux / macOS / Windows 任选其一）：**

- Go 1.x（与仓库 `go.mod` 一致），`CGO_ENABLED=0` 由构建命令指定。

### 3. 编译

在仓库根目录执行以下任一方式：

```bash
# 方式一：直接交叉编译（单条命令）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o harness.exe ./cmd/harness

# 方式二：走现有构建体系（产物在 _output/platforms/windows/amd64/harness.exe）
make build PLATFORM=windows_amd64

# 方式三：一键打包（含双击启动器，产物在 dist/harness-windows-amd64/）
./scripts/build-windows.sh
```

`scripts/build-windows.sh` 会自动完成：交叉编译 → 拷贝双击启动器 `harness-chat.cmd` 与使用说明 → 打 `harness-windows-amd64.zip`。

> 构建体系已原生支持 Windows：`scripts/make-rules/common.mk` 的 `PLATFORMS` 含 `windows_amd64`；`golang.mk` 在 `GOOS=windows` 时自动追加 `.exe` 后缀。

### 4. 安装与首次登录

1. 将 `harness.exe` 与 `harness-chat.cmd` 放在**同一目录**（启动器通过 `%~dp0` 定位 exe，不依赖 PATH）。直接使用 `scripts/build-windows.sh` 打包出的目录即可。
2. 首次使用需先登录 `oai-chat-apiserver`（只需一次，token 与 server 地址会写入 `%USERPROFILE%\.harness\harness.db`）：

   ```bat
   harness.exe chat login --server http://localhost:8081 --user admin --password admin123
   ```

   登录成功后，后续 `harness chat` 无需再带 `--server`（`chat.go` 会读取落盘的配置）。

### 5. 双击使用

- **双击 `harness-chat.cmd`** 即可进入聊天界面。
- 首次（未登录）双击：启动器会提示先登录并 `pause` 保持窗口，不会一闪而过。
- 已登录后双击：直接进入聊天 TUI。
- 登录后但服务端不可达：窗口保持并给出排查引导。

如需桌面快捷方式：右键 `harness-chat.cmd` → 发送到 → 桌面快捷方式。

### 6. 剪贴板配置

复制消息优先走 OSC52；Windows Terminal 需在「设置 → 交互 → 应用程序可访问剪贴板」勾选（新版默认开启）。程序同时用 `clip.exe` 作原生 fallback，未开启 OSC52 时仍可复制。

### 7. 故障排查

| 现象 | 原因与处理 |
|---|---|
| 双击后窗口一闪而过 | 启动器仅在 `harness.exe chat` 返回非零时 `pause`；若 exe 与 cmd 不在同一目录，双击 cmd 会找不到 exe 直接退出。请确认两者同目录，或改用打包脚本产物 |
| 中文乱码 | 在旧 conhost 下且码页未生效。请优先改用 Windows Terminal；程序已内置 UTF-8 码页切换 |
| 提示未登录 | 先执行 `harness.exe chat login --server <url> --user <name> --password <pwd>` |
| 连不上服务端 | 确认 `oai-chat-apiserver` 已启动、`--server` 地址正确 |
| 复制失效 | 开启 Windows Terminal 的「应用程序可访问剪贴板」，或确认 `clip.exe` 可用 |
| emoji/字符宽度异常 | 旧 conhost 限制，改用 Windows Terminal |

### 8. 与 Linux 终端一致性的边界

- **功能与交互**（会话列表、消息视图、命令补全、快捷键、图片半块渲染、剪贴板）在 Windows Terminal 下与 Linux 一致。
- **唯一外部差异**：需使用 Windows Terminal 这一现代终端；旧 conhost 的 emoji/字符宽度可能略差。
- 首次登录仍需先跑一次 `chat login`；后续双击即可免配置进入。

> 说明：`docs/devel/zh-CN/windows/` 对应的启动器与打包脚本位于 `deploy/windows/` 与 `scripts/build-windows.sh`，源码中的平台分文件（`console_windows.go`、`console_other.go`）已随仓库一起构建。
