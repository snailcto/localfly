# LocalFly

> **中文 / English**

## 中文

LocalFly 是一个局域网传输工具，用于在两台安装了 LocalFly 的设备之间快速发送文字、图片和文件。设备通过 mDNS 自动发现，首次连接由对方确认；配对凭证保存在本机，重启或 DHCP 更换 IP 后会自动重新发现并恢复连接。无需账号、云服务或手动输入 IP。

### 功能

- 文字、图片、普通文件、多文件拖放和图片粘贴
- 会话历史、复制、下载、取消、重试和断开连接
- macOS 原生会话窗口、菜单栏和桌面悬浮助手
- 悬浮助手支持四边贴边半隐藏；复制内容后移入球体显示“发送”，单击发送，双击打开会话；拖入文件直接发送
- 收到新消息自动打开对应会话，可在偏好设置关闭
- 偏好设置中的“显示悬浮助手”开关，状态持久保存
- 简体中文、繁體中文、English；默认跟随系统语言
- 数据默认保存在当前用户主目录的 `~/.localfly`，SQLite 保存历史、设置和配对信息

### 平台

| 平台 | 运行方式 | 架构 | 原生悬浮助手 |
| --- | --- | --- | --- |
| macOS 12+ | AppKit / WebKit 原生应用 | Apple Silicon（含 M1）/ Intel 通用包 | 支持 |
| Windows | 独立程序 + 默认浏览器 | amd64 / arm64 | 尚未实现 |
| Linux | 独立程序 + 默认浏览器 | amd64 / arm64 | 尚未实现 |

`amd64` 即 `x86_64`，适用于 Intel 和 AMD 64 位处理器；`arm64` 适用于 ARM 64 位处理器。Windows 和 Linux 使用浏览器宿主，文件下载遵循浏览器行为。

### 快速开始

在两台设备启动 LocalFly，连接到可互访的同一局域网。设备列表会自动出现，点击设备发起连接，对方核对配对码并同意后即可传输。首次设备名称默认为当前系统用户名，可在偏好设置修改。

macOS 原生应用需要 Xcode Command Line Tools；Windows / Linux 便携包直接运行后会打开本地浏览器界面。无图形环境可以使用 `--headless`，终端按 Ctrl+C 退出。

### 从源码运行

需要 Go 1.25+：

```sh
CGO_ENABLED=0 go run .
CGO_ENABLED=0 go run . --headless
CGO_ENABLED=0 go run . --data-dir ./dev-data --name "测试设备"
```

macOS 原生桌面：

```sh
CGO_ENABLED=1 go run .
```

### 编译与发布包

```sh
# macOS Universal DMG
./scripts/build-macos.sh

# Windows/Linux amd64 与 arm64
./scripts/build-portable.sh
```

构建脚本会读取 PE、ELF 和 Mach-O 文件头，校验实际架构与包名一致。默认版本为 `1.0.0`。产物包含 MIT 协议和第三方依赖许可声明。

### 数据与安全

数据目录默认为当前用户主目录下的 `.localfly`，可用 `--data-dir` 覆盖。应用只使用局域网传输，身份和配对凭证保存在本机；请勿复制同一个身份目录到另一台设备。未完成接收写入 `tmp/`，取消或异常退出后会清理残留临时文件。

### 开源协议

原创代码使用 [MIT License](LICENSE)。第三方依赖遵循各自许可证，构建时会生成 `THIRD_PARTY_NOTICES.txt`。

更多内容： [需求](docs/requirements.md) · [技术规格](docs/spec.md) · [验收范围](docs/acceptance.md) · [贡献指南](CONTRIBUTING.md) · [安全说明](SECURITY.md)

## English

LocalFly is a fast local-network transfer tool for sending text, images, and files between two devices running LocalFly. Devices are discovered automatically with mDNS. The first connection requires approval by the other device; trusted credentials are stored locally, so the connection can be rediscovered after a restart or a DHCP address change. No account, cloud relay, or manual IP entry is required.

### Features

- Text, images, regular files, multi-file drag and drop, and pasted images
- Persistent conversation history with copy, download, cancel, retry, and disconnect
- Native macOS conversation window, menu bar item, and desktop floating assistant
- Edge snapping with partial hiding; move copied content over the orb to reveal **Send**, click to send, double-click to open the conversation, and drop files to send directly
- Automatically open the conversation for a received resource, with a preference to disable it
- A persistent **Show floating assistant** switch in Preferences
- Simplified Chinese, Traditional Chinese, and English; follows the system language by default
- Data stored in `~/.localfly` by default, with SQLite for history, settings, and pairing records

### Platforms

| Platform | Runtime | Architectures | Native floating assistant |
| --- | --- | --- | --- |
| macOS 12+ | Native AppKit / WebKit application | Universal Apple Silicon (including M1) / Intel | Supported |
| Windows | Standalone program + default browser | amd64 / arm64 | Not implemented yet |
| Linux | Standalone program + default browser | amd64 / arm64 | Not implemented yet |

`amd64` means `x86_64` for 64-bit Intel and AMD processors. `arm64` targets 64-bit ARM processors. Windows and Linux use the browser host, and downloads follow the browser's behavior.

### Quick start

Start LocalFly on both devices and connect them to the same reachable LAN. The device list appears automatically. Click a device to request pairing; after the other device verifies the pairing code and approves, transfers are available. The initial device name is the current OS username and can be changed in Preferences.

The native macOS application requires Xcode Command Line Tools. Portable Windows and Linux packages open the local browser UI. Use `--headless` on a machine without a graphical desktop and stop it with Ctrl+C.

### Run from source

Go 1.25+ is required:

```sh
CGO_ENABLED=0 go run .
CGO_ENABLED=0 go run . --headless
CGO_ENABLED=0 go run . --data-dir ./dev-data --name "Test device"
```

For the native macOS desktop host:

```sh
CGO_ENABLED=1 go run .
```

### Build packages

```sh
# macOS Universal DMG
./scripts/build-macos.sh

# Windows/Linux amd64 and arm64
./scripts/build-portable.sh
```

The build scripts inspect PE, ELF, and Mach-O headers to verify that the binary architecture matches its package name. The default version is `1.0.0`. Packages include the MIT license and third-party dependency notices.

### Data and security

The default data directory is `.localfly` in the current user's home directory; use `--data-dir` to override it. Transfers stay on the local network, and device identity and pairing credentials remain on the local machine. Do not copy the same identity directory to another device. Incomplete receives use `tmp/`, which is cleaned after cancellation or an abnormal exit.

### License

Original code is licensed under the [MIT License](LICENSE). Third-party dependencies retain their own licenses; builds generate `THIRD_PARTY_NOTICES.txt`.

More documentation: [requirements](docs/requirements.md) · [technical specification](docs/spec.md) · [acceptance scope](docs/acceptance.md) · [contributing](CONTRIBUTING.md) · [security](SECURITY.md)
