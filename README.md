<p align="center"><img src="docs/media/orbitrun-logo.svg" alt="OrbitRun logo" width="84" height="84"></p>

<h1 align="center">OrbitRun</h1>

<p align="center"><strong>An open-source multi-agent management and orchestration platform for developers.</strong><br>面向开发者的开源多 Agent 综合管理与调度平台。</p>

**On main** · [Choose just the agents you use](docs/platforms.md), pin or minimize them, pause polling and restore removed platforms. Desktop builds also offer [optional local EMIMAP pairing](docs/emimap.md).

**开发版** · [选择常用平台](docs/platforms.md)，置顶、最小化、隐藏、暂停采集或移入回收站。恢复时保留配置与历史。桌面版支持 [EMIMAP 免注册配对](docs/emimap.md)。下列已发布的安装包早于这次更新。

| Release / 版本 | Windows x64 | Linux x64 |
| :-- | :-- | :-- |
| **[v1.4.2 Preview 2](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.4.2-preview.2)** · latest preview / 最新预览 | [Download ZIP](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.4.2-preview.2/OrbitRun-v1.4.2-preview.2-Windows-x64.zip) | [Download tar.gz](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.4.2-preview.2/OrbitRun-v1.4.2-preview.2-Linux-x64.tar.gz) |
| **[v1.3.1](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1)** · stable / 稳定版 | [Download ZIP](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Windows-x64.zip) | [Download tar.gz](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Linux-x64.tar.gz) |

[Discord 社区](https://discord.gg/q4ASSZUcb) · [GitHub Issues](https://github.com/YuanYcc/OrbitRun/issues) · [全部发行 / All releases](https://github.com/YuanYcc/OrbitRun/releases) · [简体中文](#简体中文)

<p align="center"><a href="docs/media/orbitrun-preview2-linux.webp"><img src="docs/media/orbitrun-preview2-linux.webp" alt="OrbitRun Preview 2 Agents workspace showing separate five-hour and weekly quota windows" width="1000"></a><br><sub>Actual Preview 2 dashboard from the published Linux package, without provider accounts connected. / 最新预览版 Linux 发行包实拍，未接入第三方账号。</sub></p>

## What OrbitRun does

OrbitRun brings quota management, task scheduling, and context handoff together for coding agents such as Codex, Claude Code, and Antigravity. **It does not provide AI models or subscriptions.** Connect the third-party tools and accounts you already use.

- **Monitor usage and quotas.** Compare reported limits, usage and reset times. In Preview 2, each available quota window shows its own observation time; missing data stays unknown.
- **Plan and hand off work.** Organize local task drafts, review a brief and pass it to another agent manually. Preview 2 also offers read-only receipt checks.
- **Experiment with planning and forecasting in Preview 2.** Get routing suggestions and task-usage estimates from available history. Estimates are not official balances. Away Mode exposes bounded authorization and an audit view; the published client does **not** dispatch real agents unattended.

## 简体中文

OrbitRun 把 Codex、Claude Code、Antigravity 等编程 Agent 的额度管理、任务调度和上下文交接集中在一个工作台。**OrbitRun 不提供模型服务或订阅**，请自行接入已有的第三方工具和账户。

- **统一额度管理**：对比用量、可用额度和重置时间。Preview 2 分别标注各额度周期的读数时间，拿不到数据就显示未知。
- **任务调度与上下文交接**：整理本地任务草稿、确认交接内容后手动交给另一 Agent。Preview 2 支持只读核对回执。
- **个人 AI 规划、额度预测与实验性暂离模式（Preview 2）**：给出调度建议，并从可用历史数据估计任务用量；预测不等于官方余额。暂离模式提供有界授权与审计界面，当前公开包**不支持无人值守派发真实 Agent**。

## Getting started / 开始使用

- **Windows:** Extract the ZIP and run `OrbitRun.exe` (requires WebView2 Runtime). 解压后运行 `OrbitRun.exe`，需安装 WebView2 Runtime。
- **Linux:** Extract and run `./OrbitRun` (requires GTK 3 and WebKitGTK 4.1). 解压后运行 `./OrbitRun`，需要 GTK 3 和 WebKitGTK 4.1。
- **Optional desktop pets / 可选桌宠：** [HD Pet Pack / 高清桌宠 ZIP](https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/OrbitRun-Desktop-Pets-HD.zip) · [Pet release / 素材说明](https://github.com/YuanYcc/OrbitRun/releases/tag/pet-pack-v1.0.0)。Linux 原生桌宠需要 X11；素材包不包含客户端。 Native Linux pets require X11; the pack is not an installer.

[Documentation / 使用文档](docs/README.md) · [Agents and data sources / 数据来源](docs/agents.md) · [Changelog / 更新日志](CHANGELOG.md) · [Roadmap / 路线图](docs/ROADMAP.md) · [Support the project / 支持项目](docs/SUSTAINABILITY.md)

## Community / 社区反馈

Share bugs, feature requests and your experience on [Discord](https://discord.gg/q4ASSZUcb) or [GitHub Issues](https://github.com/YuanYcc/OrbitRun/issues). For bugs, include your OS, OrbitRun and agent versions, and steps to reproduce. Please remove credentials and private chat text.

欢迎在 [Discord](https://discord.gg/q4ASSZUcb) 或 [GitHub Issues](https://github.com/YuanYcc/OrbitRun/issues) 反馈 Bug、功能建议和使用体验。报告问题时请注明系统、OrbitRun 与 Agent 版本及复现步骤，勿上传凭据或聊天原文。

## Build from source / 从源码构建

Use the Go version in [go.mod](go.mod). 使用 `go.mod` 指定的 Go 版本；兼容命令和配置名称不变。

```sh
go build -o orbitrun ./cmd/onwatch
./orbitrun --help
```

For desktop builds, use the matching release source and its [release packaging script](https://github.com/YuanYcc/OrbitRun/blob/orbitrun-v1.4.2-preview.2/scripts/release/build-desktop-preview.sh) where available. The inherited installer may still fetch upstream onWatch; use the GitHub downloads above for OrbitRun. 桌面版请使用发行页的同版本源码；上游安装脚本可能下载 onWatch，请优先使用上面的 OrbitRun 安装包。

## License and credits / 许可证与致谢

OrbitRun is independently maintained and derived from [onWatch](https://github.com/onllm-dev/onwatch). Thanks to its authors and contributors. OrbitRun follows its own roadmap and is not officially affiliated with onWatch. OrbitRun 独立维护，基于 onWatch 演进，非 onWatch 官方项目，感谢原作者及贡献者。

OrbitRun's additions and combined distribution use [AGPL-3.0](LICENSE); upstream onWatch portions remain [GPL-3.0](LICENSE-GPL-3.0). Existing copyright and license notices are retained. OrbitRun 新增部分及组合发行采用 AGPL-3.0，上游部分保留 GPL-3.0 与原有版权、许可声明。

[Licensing details / 许可详情](docs/LICENSING.md) · [Acknowledgments / 详细致谢](docs/ACKNOWLEDGMENTS.md)
