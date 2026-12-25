# 贡献指南

欢迎修复缺陷、改进交互和补充平台支持。提交问题时说明系统、架构、版本、复现步骤及预期行为；日志请先去除本地 UI 访问令牌、设备证书指纹、用户名、IP 和文件内容。不提交 `~/.localfly`、数据库、证书私钥或真实会话截图。

1. 使用 Go 1.25+；macOS 原生宿主另需 Xcode Command Line Tools。
2. 运行 `go fmt ./...`、`go test ./...`、`go vet ./...`、`node --check web/app.js`、`node --check web/i18n.js` 与 `node --test scripts/test-i18n.cjs`。并发逻辑在支持 C 编译器的环境补跑 `go test -race ./...`。
3. 使用独立 `--data-dir` 测试，不改变日常设备身份和历史。`dev-data/` 已忽略。
4. 平台系统调用放入带 build tag 的实现；Windows / Linux 便携构建应继续支持 `CGO_ENABLED=0`。
5. 行为变化同步更新文档，附上相关验证和未覆盖的平台范围。避免提交二进制、录屏、个人路径和构建缓存。

首次在 GitHub 发布：保留 `LICENSE`，按实际项目填写 GitHub 仓库地址，然后推送源码。现有 `build/`、`dist/`、`output/`、IDE 设置及运行数据不进入 Git；安装包通过 Release 附件分发。不要使用 `git add -f` 强行加入这些目录。

提交贡献即表示你有权提交这些内容，并同意它们使用本项目 MIT 协议。安全问题请参阅 SECURITY.md，避免在公开 Issue 披露私密数据。

## 翻译

语言资源在 `internal/i18n/locales/`，由 Go 内嵌，网页与 macOS 原生菜单共用。修改文案请同步三份 JSON 的键，保留 `{0}`、`%d`、`%@` 等占位符及其顺序。只给界面文字添加 `data-i18n` / `t()` / `LFText()` 标记，不能翻译用户的消息、文件名或设备名。

增加新语言时还需更新 `i18n.Valid`、语言列表 / 匹配规则及偏好设置选项。运行 i18n 的 Go 测试和上述 Node 测试；在界面实际切换并检查重启保留、长文本布局和原生菜单。
