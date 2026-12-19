# Contributing to OrbitRun

Thanks for helping improve OrbitRun, a local desktop dashboard for the coding agents people already use. OrbitRun follows its own roadmap and builds on [onWatch](https://github.com/onllm-dev/onwatch); thank you to its original authors and contributors. See [Licensing](../docs/LICENSING.md) for the notices that must be preserved.

## Build and test locally

Fork [OrbitRun](https://github.com/YuanYcc/OrbitRun), clone your fork, and work on a branch. Use the Go version in [go.mod](../go.mod). You do not need an API key for builds, offline features, or tests that use fixtures or mock providers.

```sh
go build ./cmd/onwatch
go test ./internal/agents ./internal/handoff ./internal/web ./internal/i18n ./internal/desktoppet ./cmd/onwatch
node --test tests/js/appearance-session.test.js tests/js/pet-studio.test.cjs tests/js/pet-personalities.test.cjs
```

- **Windows desktop:** Run `go build -tags orbitdesktop -ldflags="-H windowsgui" -o OrbitRun.exe ./cmd/onwatch`. The window uses Microsoft Edge WebView2 Runtime.
- **Linux desktop:** Run `CGO_ENABLED=1 go build -tags orbitdesktop -o OrbitRun ./cmd/onwatch`. You'll need a C compiler for the build and GTK/WebKitGTK at runtime. Native desktop pets require X11; see the [Linux desktop pet notes](../docs/pets/LINUX-X11.zh-CN.md).
- **Provider integrations:** See [model handoff setup](../docs/integrations/MODEL-HANDOFF.md). Use fake credentials and local mock services in automated tests. Never commit a real key, `.env`, or private agent transcript.

## Open an issue or pull request

- Include your OS, OrbitRun version, whether you used the desktop window or browser dashboard, and the steps to reproduce. Remove private data from screenshots and logs.
- Keep pull requests focused and include tests for the user-facing behavior. For layout changes, show before/after screenshots, including a narrow window when relevant. State what you ran and distinguish cross-builds from actual Windows or Linux runs.
- Update the relevant docs and the **Unreleased** section of the [changelog](../CHANGELOG.md). Keep upstream license and copyright notices intact.

## 中文简要指南

Fork OrbitRun 后在新分支开发，使用 `go.mod` 指定的 Go 版本。只编译、测试离线功能或运行模拟服务商测试，不需要填写 API 密钥。上面列出了 Windows 和 Linux 的桌面构建命令；Linux 原生桌宠目前需要 X11。

反馈问题时请附上系统、版本、使用入口和复现步骤，并遮掉密钥与私人对话。提交 PR 时请写明实际跑过的测试；界面改动请附截图，并在更新日志的「未发布」一节补上用户能感知的变化。
