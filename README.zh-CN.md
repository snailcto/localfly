# LocalFly

> [English](README.md)

## 中文

![LocalFly desktop preview](docs/screenshots/localfly-overview.svg)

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
