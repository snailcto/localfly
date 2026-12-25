# 验证范围

自动化检查与真实设备验收分开记录，不将交叉编译成功当作平台实机验收。

## 可重复检查

- `CGO_ENABLED=0 go test ./...`：无 C 工具链的业务、SQLite、文件锁和磁盘接口测试。
- `CGO_ENABLED=1 go test -race ./...`：配对与信任、文字 / 文件双向传输、取消、临时内容清理、历史、发现换址与设置的竞态检查。
- `go vet ./...`、`node --check web/app.js`、`node --check web/i18n.js`、`node --test scripts/test-i18n.cjs`。
- `scripts/test-native-clipboard.sh`：macOS 原生组件，独立临时剪贴板、模拟发送回调，不联网发送。验证单击 / 双击分流、回车与自定义测试快捷键、四边贴边与自动恢复、拖入直接发送和失败重试；还验证语言切换保留用户内容，悬浮球开关取消待发送单击。实际桌面权限及快捷键占用可能影响该测试。
- `scripts/build-portable.sh`：Windows / Linux 的 amd64、arm64 无 CGO 构建，读取 PE / ELF 头验证真实目标架构，并收集依赖许可。
- `scripts/build-macos.sh`：arm64 / x86_64 原生构建、通用程序、签名完整性与 DMG。

SQLite 测试覆盖 Unicode、空格、路径保留字符、WAL、外键、busy timeout 及数据库重开保留。平台锁测试覆盖第二进程锁拒绝与释放后恢复。

语言测试覆盖系统语言匹配、完整词典及占位符一致性、设置验证与重启保留、旧悬浮球显示偏好迁移。Node 测试覆盖明确标记翻译、占位符、失败重试及避免重复写入。

GitHub Actions 在三个操作系统分别执行测试。工作流首次上传前尚无云端运行结果；请在发布 Release 前检查实际运行日志。

## 1.0.0 本地验证结果

- 隔离网页中实际验证英文 / 繁体中文 / 跟随系统切换及刷新保留；macOS 原生开关和菜单语言通过隔离组件回归验证。

- macOS 上 `CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...`、go vet、前端语法与模块校验通过。
- Linux arm64 容器中完整 core、i18n 与 platform 测试通过；真实组播测试按默认配置跳过，容器仅使用回环网络。
- Linux arm64 原生与 amd64 仿真程序通过启动、带会话验证的本地 API / 词典、含中文空格的用户主目录、第二实例锁拒绝、SIGTERM 正常退出及重启身份保留检查；系统语言识别、手动覆盖、隐藏助手设置的重启保留及恢复跟随系统均通过。
- Windows / Linux 的 amd64、arm64 均已构建为便携 ZIP，并验证校验和、压缩包完整性、许可证和 Linux 可执行权限。Windows 测试程序可交叉编译，但本机没有执行 Windows 实机测试或 PowerShell 脚本。
- macOS Universal 1.0.0 已构建，包含 arm64 / x86_64，应用签名完整性和 DMG 镜像校验通过。
- 本机安装已更新至 1.0.0 并正常启动，原生窗口与网页加载日志正常；本次窗口自动化未能取得应用窗口，开关的鼠标点击验收未完成，显示 / 隐藏行为由独立 NSPanel 组件测试覆盖。

## 需人工验证

按 [acceptance.md](acceptance.md) 在真实机器检查：跨系统双向发现与配对、DHCP 换址、网络权限 / 防火墙、多 GB 文件、取消 / 断网恢复。Windows / Linux 的浏览器、下载路径与平台最低系统版本需分别验收。

macOS 专项：原生标题栏拖动、历史回到最新按钮、悬浮球贴边后使用再隐藏、跨屏、全屏空间、单击发送与双击仅打开。真实桌面验证不能由模拟事件或离屏渲染替代。

macOS 分发默认 ad-hoc 签名；Apple Developer ID 签名、公证及 Gatekeeper 在正式发布环境单独验证。Windows Authenticode 签名目前未配置。
