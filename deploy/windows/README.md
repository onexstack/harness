# harness chat（Windows）

在 Windows 上运行 `harness chat` 全屏 IM 聊天 TUI，并与 Linux 终端体验保持一致。

## 前置条件

- **Windows Terminal**（Win11 默认自带）——真彩、emoji、框线、OSC52 剪贴板均与 Linux 终端一致。
  旧版 conhost 也能运行（程序已自动切换 UTF-8 码页），但 emoji/字符宽度可能略差。
- 已构建出 `harness.exe`，且与本目录的 `harness-chat.cmd` 放在**同一目录**下。

## 使用

1. 首次使用，先登录 oai-chat-apiserver（只需一次，token 与 server 地址会落盘到 `%USERPROFILE%\.harness\harness.db`）：

   ```bat
   harness.exe chat login --server http://localhost:8081 --user admin --password admin123
   ```

2. 之后**双击 `harness-chat.cmd`** 即可直接进入聊天界面（无需再带 `--server`）。

3. 未登录 / 服务端不可达时，启动器会保持窗口并给出引导，不会一闪而过。

## 桌面快捷方式

右键 `harness-chat.cmd` → 发送到 → 桌面快捷方式；或直接把它复制到桌面双击。

## 剪贴板

复制消息走 OSC52；Windows Terminal 需在「设置 → 交互 → 应用程序可访问剪贴板」勾选
（Windows Terminal 新版默认开启）。程序同时用 `clip.exe` 作原生 fallback。

## 构建

在 Linux / macOS 上交叉编译并打包（含启动器）：

```bash
# 仅构建 exe（走现有构建体系）
make build PLATFORM=windows_amd64   # 产物: _output/platforms/windows/amd64/harness.exe

# 打包 exe + 启动器到 dist/harness-windows-amd64/
./scripts/build-windows.sh
```
