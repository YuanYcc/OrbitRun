# OrbitRun

[English](README.md) · [下载](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.0) · [更新日志](CHANGELOG.md) · [文档](docs/README.md)

**管理你已经在用的编程 Agent。** OrbitRun 把 Codex、Claude Code、Antigravity 等工具的额度记录、重置时间和使用历史汇总到本地面板，不替代这些官方工具。

OrbitRun 独立维护，由 onllm-dev 及其贡献者开发的 [onWatch](https://github.com/onllm-dev/onwatch) 提供项目基础。

## 下载与启动

[v1.3.0](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.0) 是桌面预发行版，与 `main` 的源码线分开。GitHub 自动生成的 “Source code” 是源码，不是客户端。

| 下载 | 怎么用 |
| --- | --- |
| [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Windows-x64.zip) | 解压后运行 `OrbitRun.exe`，需要 WebView2 Runtime。 |
| [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Linux-x64.tar.gz) | 解压后运行 `OrbitRun`，需要 GTK 3 和 WebKitGTK 4.1；桌面浮窗需要 X11。 |
| [Pet 素材](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Pet-Starter.zip) | 两端通用的机器人入门包，不是客户端。解压后在「设置 → 桌宠 → 打开桌面桌宠」选择 `.opet`。 |

[更新日志与验证范围](https://github.com/YuanYcc/OrbitRun/blob/ce20cb7a38526d6102106cf497c84f6a495a8515/docs/RELEASE-v1.3.0.md) · [Pet 使用说明](https://github.com/YuanYcc/OrbitRun/tree/preview/desktop-v1.3.0/Pet) · [客户端 SHA-256](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/SHA256SUMS) · [Pet SHA-256](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/Pet-SHA256SUMS)

两个客户端由同一源码提交构建。Linux X11 桌宠已在图形会话测试；Windows 构建和自动测试通过，桌面窗口和多屏还没实机验收。

## 主要功能

- **看额度和重置窗口。** 百分比仅对应各服务自己的窗口，不是可直接横比的 Token 余额，也不保证任务跑得完。过期或缺失数据不会算作可用额度。[支持的 Agent 与数据源](docs/agents.md)。
- **把选中的上下文交接到指定模型。** 可本地导出；发送到配置好的服务之前可审阅并确认，调用服务需要凭据且可能产生费用。[模型交接说明](docs/integrations/MODEL-HANDOFF.md)。
- **手动接入 DeepSeek Harness。** 本地 Token 用量和可选的账户余额是两项独立数据；未配置或不受支持的字段显示为未知。[接入说明](docs/integrations/deepseek-harness/README.md)。
- **让桌宠走上系统桌面。** 在「设置 → 桌宠 → 打开桌面桌宠」选择本机 `.opet`；应用内预览是另一个入口。公开 Pet 入门包仅包含项目机器人的演示素材。
- **本地用量和现金余额分开看。** DSH 不必在 PATH 上才能检测，本机 Token 统计需主动开启。已配置的官方 DeepSeek 和 Kimi API 钱包可读现金和赠额；MiniMax 现金需手动记录，与 Token Plan 分开。

面板的本地数据留在设备上；启用的适配器可访问对应服务。模型交接前请检查发送内容，不要把账号密钥提交到 Git。

## 从源码构建

使用 [go.mod](go.mod) 声明的 Go 工具链。在 Linux 构建基础 CLI：

```sh
go build -o orbitrun ./cmd/onwatch
./orbitrun --help
./orbitrun doctor
./orbitrun agents
```

Windows 原生预览的构建命令是 `go build -tags orbitdesktop -ldflags="-H windowsgui" -o OrbitRun.exe ./cmd/onwatch`。Linux 桌面版需 C 编译器：`CGO_ENABLED=1 go build -tags orbitdesktop -o orbitrun ./cmd/onwatch`，GTK 和 WebKitGTK 在运行时加载。不带平台标签的是 CLI 和本地面板。旧命令名 `onwatch`、配置变量及 Go 模块路径保持兼容。继承的安装脚本可能仍下载上游构建，请勿用它们代替此 Release。详见[文档索引及服务配置](docs/README.md#provider-setup)。

## 仓库目录

| 路径 | 内容 |
| --- | --- |
| [`cmd/onwatch/`](cmd/onwatch) | 命令行、面板和桌面入口 |
| [`internal/`](internal) | 服务集成、额度数据、模型交接与界面 |
| [`docs/`](docs) | 用户文档、接入方式和维护记录 |
| [`Pet/`](Pet) | 两端通用的 Pet 入门素材与用法 |
| [`tests/`](tests)、[`scripts/`](scripts) | 测试与构建工具 |
| [`android/`](android)、[`extensions/`](extensions)、[`gnome-extension/`](gnome-extension) | 伴侣端和扩展源码，不在本次发包范围内 |

[发布流程](docs/RELEASE-PROCESS.md)规定了版本号、日志、双端打包和核验方式。

## 致谢与许可证

OrbitRun 独立维护，基于 [onWatch](https://github.com/onllm-dev/onwatch) 改进，不是上游的官方产品。原始英文致谢保留在 [README](README.md#acknowledgments)。新增代码和组合发行采用 [AGPL-3.0](LICENSE)，上游部分继续遵循 [GPL-3.0](LICENSE-GPL-3.0)。详见[许可证说明](docs/LICENSING.md)。
