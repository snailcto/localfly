# LocalFly 技术规格

## 架构与平台

- Go 1.25：HTTPS 传输、mDNS 自动发现、SQLite、流式文件任务和本地 HTTP UI。
- `modernc.org/sqlite`：标准 SQLite 文件，无 C 工具链要求。WAL、外键、busy timeout=5000ms、连接串行化；已存在数据库不更换 schema。路径使用 file URI 编码，兼容 Unicode、空格和 Windows 盘符。
- macOS 开启 CGO 时使用 AppKit / WKWebView；Windows、Linux 以及 macOS 无 CGO 时自动启动默认浏览器。无图形环境可使用 `--headless` 并手动访问输出的本地 UI 地址。
- HTML / CSS / JavaScript 由 Go embed 打包，无 Node 或运行时 CDN 依赖。
- `internal/platform` 分平台提供非阻塞排他文件锁及磁盘空间检查：Unix flock / statfs；Windows LockFileEx / GetDiskFreeSpaceEx。进程退出自动释放锁。

## 存储与身份

入口通过 os.UserHomeDir 获取当前用户主目录，默认目录为 `.localfly`，不依赖工作目录或程序目录。--data-dir 可覆盖并转为绝对路径。

- `localfly.db`：settings、peers、messages。
- `identity.pem` / `identity-key.pem`：首次创建的独立 TLS 身份；更新保留。
- `sent/<message-id>/<name>`：完整发送快照，支持历史打开与整文件重试。
- `received/<message-id>/<name>`：完整接收文件。
- `tmp/`：接收与快照临时内容，中断清理，启动时删除遗留。
- `localfly.log`、`.lock`；macOS 原生宿主另保存 `ui-state.json`。

Unix 目录权限 0700、文件 0600；Windows 使用当前用户目录 ACL。数据不做静态加密，不能复制同一身份给对端。数据库与私钥绝不进入 Git 或分发包。

## 发现与信任

mDNS 服务 `_localfly._tcp.local.`，实例及 DNS 主机名基于稳定设备 ID。TXT 提供设备 ID、名称与版本，仅用作寻址线索；配对后固定验证 TLS 证书。私有或链路本地 IPv4 接口用于广播和发现。

每 12 秒开始新一轮浏览以更新旧 IP；每 2 秒检测接口、地址和名称，变化后重新广播。离线启动和解析错误自动重试。每个发现条目尝试所有可用 IPv4，最多 8 个并行探测，成功后按稳定 ID 合并并更新地址，保留历史及配对。

首次配对使用双方证书计算相同六位配对码，需人工核对和同意。申请 120 秒过期。接受仅允许原始申请身份提交；证书变化不能继承信任。已配对设备每 3 秒心跳，地址变化后重新发现恢复，无需固定 IP。

主动断开会通知对端撤销配对并取消该设备的传输。对端离线时可能暂留旧凭证，但无法向本机发送；再次上线后可同步未配对状态。历史保留。

## 网络及本地接口

HTTPS：`GET /v1/info`、`POST /v1/pair`、`POST /v1/pair-result`、`GET /v1/ping`、`POST /v1/disconnect`、`POST /v1/text`、`POST /v1/file`。身份与配对之外的接口必须验证已配对客户端证书，使用 TLS 1.3。

文件请求体为二进制流，base64url JSON 请求头提供元数据。验证资源 ID、文件名、普通文件类型、长度和磁盘空间。仅接受 basename；按 ID 存储，重试幂等，不覆盖其他同名文件。

本地 UI 仅监听 127.0.0.1 随机端口，临时令牌换取会话 cookie，并执行同源校验。API 提供状态、消息分页、上传、配对、名称 / 偏好设置、取消 / 重试和文件下载。原生桥接仅允许本地主框架，禁止外部导航。

设备名称 trim 后非空、UTF-8 最多 100 字节、无换行和 NUL；默认系统用户名，可持久修改并重新广播。设置事务合并写入，不覆盖未指定字段。

## 任务与消息

设备：discovered → requesting / pending → paired online ↔ offline → disconnected。
消息：queued → sending / receiving → sent / received；失败为 failed，取消为 cancelled。启动把未完成消息标为 failed。

最多两个文件同时发送、四个同时接收。每个任务独立 context，取消关闭请求体并解除阻塞读。接收先写 tmp，检查长度并 sync 后原子移动，再标记 received；残缺文件不进入可用列表。发送先保存完整快照，已完成快照取消后仍保留。文件失败支持整文件重试，不提供断点续传。

前端每秒读取状态；消息内容未变化时不重复重绘列表。进度单独更新。历史游标分页，保留滚动位置；距底部超过 110px 显示“回到最新消息”，点击滚动到底部，底部隐藏。

## 本地化与偏好设置

版本从首次公开发行 1.0.0 开始。`internal/i18n/locales/*.json` 内嵌简体中文、繁体中文和英文，共享给网页和 macOS 原生控件。macOS 读取 AppleLanguages，Windows 读取 GetUserPreferredUILanguages，Linux 按 LC_ALL / LC_MESSAGES / LANG 及 LANGUAGE 解析，启动时缓存；不支持语言回退英文。

SQLite settings 的 language 默认 system，可设 zh-CN / zh-TW / en；show_assistant 默认 true。POST /api/preferences 使用指针字段进行事务合并；GET /api/locale 通过本地会话验证后返回解析语言及词典。前端只翻译显式标记，避免周期性重复 DOM 写入；原生浮球的逻辑状态保留原始标识，绘制时翻译。

悬浮助手开关放入偏好设置，侧栏无独立入口。状态传播至 NSPanel 与菜单栏，重启恢复；首次升级在没有数据库设置时读取 ui-state.json 的 floatHidden 兼容旧显示偏好。关闭时清理悬停状态、临时回车注册及待触发单击，保留正在传输的任务。

## macOS 原生宿主

顶部为真正的系统标题栏，避免 WebView 截获拖动手势变成选中文字。主窗口关闭不退出，菜单栏可恢复。收到完整资源后按 auto_open_received 设置打开对应会话并定位最新，默认开启；重复传输、失败与旧历史不触发。

悬浮球为 104×104pt 透明面板内的 66pt 玉绿色圆球，球体偏移 19pt。位于普通窗口之上，支持跨桌面和全屏辅助空间。拖到可用屏幕边缘 28pt 内吸附，仅露出 17pt；浮窗坐标与显示器保存。鼠标或外部拖放进入时暂时展开，移开 / 拖放结束恢复原边缘；手动拖球解除贴边并按目标显示器重新决定吸附。

复制不后台弹窗；悬停时检查类型与在线目标，只在球内显示“发送”。单击延迟 NSEvent.doubleClickInterval 发送，双击取消待发送动作并打开会话。回车仅在鼠标在球上且准备可发送时临时注册，离开释放。全局快捷键默认 Control + Option + Command + V，Carbon 注册，可自定义并报告冲突。文件 / 图片 / 文字拖放直接发送，无确认卡片。

Windows / Linux 浏览器宿主不提供原生悬浮球、全局快捷键、菜单栏或关闭标签页退出；界面隐藏对应设置。文件打开及保存使用浏览器默认行为。进程在终端 Ctrl+C 退出并等待任务清理。

## 分发与验证

macOS 在本机 SDK 上构建 arm64 / amd64 后 lipo 为 Universal app，附许可证及依赖声明，签名后生成 DMG。默认 ad-hoc；Developer ID 与公证由发布环境提供。

Windows / Linux 便携程序 CGO_ENABLED=0 显式指定 GOOS / GOARCH 编译 amd64 / arm64（amd64 即 x86_64）。打包前读取 PE / ELF / Mach-O 真实头信息检查目标架构，防止误用宿主架构。构建脚本和 GitHub Actions 生成分发产物，不将二进制写入 Git，不自动发布 Release。依赖声明自动收集 Go 和模块许可，缺失时失败。

检查命令、已覆盖范围和人工步骤参见 validation.md 与 acceptance.md。
