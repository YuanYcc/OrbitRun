<p align="center"><img src="docs/media/orbitrun-logo.svg" alt="OrbitRun logo" width="84" height="84"></p>

<h1 align="center">OrbitRun</h1>

<p align="center"><strong>An open-source multi-agent management and orchestration platform for developers.</strong><br>面向开发者的开源多 Agent 综合管理与调度平台。</p>

**[v1.6.0 Preview 2](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.6.0-preview.2)** · [Source tar.gz / 源码](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/OrbitRun-v1.6.0-preview.2-source.tar.gz) · [SHA256SUMS](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/SHA256SUMS)

[Choose your agents](docs/platforms.md), minimize rows, pause polling or restore a tool from the recycle bin. [Pair with EMIMAP](docs/emimap.md) to see quotas on the same computer without an account.

在「智能体」页[选择常用工具](docs/platforms.md)，置顶、最小化、隐藏或暂停采集。移入回收站后仍保留设置与历史。与 [EMIMAP 0.5.1 桌面客户端](https://github.com/YuanYcc/EMIMAP/releases/tag/v0.5.1-preview.1) 在同一台电脑上运行时，可免注册[本机配对](docs/emimap.md)。

| Release / 版本 | Windows x64 | Linux x64 |
| :-- | :-- | :-- |
| **[v1.6.0 Preview 2](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.6.0-preview.2)** · preview / 预览版 | [Download ZIP](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/OrbitRun-v1.6.0-preview.2-Windows-x64.zip) | [Download tar.gz](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/OrbitRun-v1.6.0-preview.2-Linux-x64.tar.gz) |
| **[v1.3.1](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1)** · stable / 稳定版 | [Download ZIP](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Windows-x64.zip) | [Download tar.gz](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Linux-x64.tar.gz) |

Back up your local database and settings before trying the preview. 试用预览版前，请先备份本地数据库和配置。

[Discord 社区](https://discord.gg/q4ASSZUcb) · [GitHub Issues](https://github.com/YuanYcc/OrbitRun/issues) · [全部发行 / All releases](https://github.com/YuanYcc/OrbitRun/releases) · [简体中文](#简体中文)

**New in source** · [Filter agents by remaining quota](docs/platforms.md#plan-around-resets), check the next 6 hours, 24 hours or 7 days, and save matching resets to your calendar.

**开发版新功能** · 在「智能体」页[按剩余额度筛选](docs/platforms.md#plan-around-resets)，查看未来 6 小时、24 小时或 7 天的重置时间，导出到日历。

[![Agent quota filters and upcoming resets with sample data / 额度筛选与近期重置时间，使用示例数据](docs/screenshots/reset-planner.png)](docs/platforms.md#plan-around-resets)

## What OrbitRun does

OrbitRun brings quota management, task scheduling, and context handoff together for coding agents such as Codex, Claude Code, and Antigravity. **It does not provide AI models or subscriptions.** Connect the third-party tools and accounts you already use.

- **Monitor usage and quotas.** Compare reported limits, usage and reset times. Each available quota window shows its own observation time; missing data stays unknown.
- **Plan and hand off work.** Organize local task drafts, review a brief and pass it to another agent manually. OrbitRun also offers read-only receipt checks.
- **Experiment with planning and forecasting in the preview.** Get routing suggestions and task-usage estimates from available history. Estimates are not official balances. Away Mode exposes bounded authorization and an audit view; the published client does **not** dispatch real agents unattended.

## 简体中文

OrbitRun 把 Codex、Claude Code、Antigravity 等编程 Agent 的额度管理、任务调度和上下文交接集中在一个工作台。**OrbitRun 不提供模型服务或订阅**，请自行接入已有的第三方工具和账户。

- **统一额度管理**：对比用量、可用额度和重置时间。分别标注各额度周期的读数时间，拿不到数据就显示未知。
- **任务调度与上下文交接**：整理本地任务草稿、确认交接内容后手动交给另一 Agent。支持只读核对回执。
- **个人 AI 规划、额度预测与实验性暂离模式（预览版）**：给出调度建议，并从可用历史数据估计任务用量；预测不等于官方余额。暂离模式提供有界授权与审计界面，当前公开包**不支持无人值守派发真实 Agent**。

## Getting started / 开始使用

- **Windows:** Extract the ZIP and run `OrbitRun.exe` (requires WebView2 Runtime). 解压后运行 `OrbitRun.exe`，需安装 WebView2 Runtime。
- **Linux:** Extract and run `./OrbitRun` (requires GTK 3 and WebKitGTK 4.1). 解压后运行 `./OrbitRun`，需要 GTK 3 和 WebKitGTK 4.1。
- **Optional desktop pets / 可选桌宠：** [HD Pet Pack / 高清桌宠 ZIP](https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/OrbitRun-Desktop-Pets-HD.zip) · [Pet release / 素材说明](https://github.com/YuanYcc/OrbitRun/releases/tag/pet-pack-v1.0.0)。Linux 原生桌宠需要 X11；素材包不包含客户端。 Native Linux pets require X11; the pack is not an installer.

[Documentation / 使用文档](docs/README.md) · [Agents and data sources / 数据来源](docs/agents.md) · [Changelog / 更新日志](CHANGELOG.md) · [Roadmap / 路线图](docs/ROADMAP.md) · [Support the project / 支持项目](docs/SUSTAINABILITY.md)

## Community / 社区反馈

Share bugs, feature requests and your experience on [Discord](https://discord.gg/q4ASSZUcb) or [GitHub Issues](https://github.com/YuanYcc/OrbitRun/issues). For bugs, include your OS, OrbitRun and agent versions, and steps to reproduce. Please remove credentials and private chat text.

欢迎在 [Discord](https://discord.gg/q4ASSZUcb) 或 [GitHub Issues](https://github.com/YuanYcc/OrbitRun/issues) 反馈 Bug、功能建议和使用体验。报告问题时请注明系统、OrbitRun 与 Agent 版本及复现步骤，勿上传凭据或聊天原文。

## Build from source / 从源码构建

Use x86-64 Linux with Git, a C compiler, zip, unzip and the Go version in [go.mod](https://github.com/YuanYcc/OrbitRun/blob/orbitrun-v1.6.0-preview.2/go.mod). 构建桌面预览版需要 Linux x64、Git、C 编译器、zip、unzip 和预览标签指定的 Go 工具链。

```sh
git clone --depth 1 --branch orbitrun-v1.6.0-preview.2 https://github.com/YuanYcc/OrbitRun.git
cd OrbitRun
./app.sh --build-desktop
```

The [desktop packaging script](https://github.com/YuanYcc/OrbitRun/blob/orbitrun-v1.6.0-preview.2/scripts/release/build-desktop-preview.sh) requires a clean Git checkout and writes both archives and `SHA256SUMS` to `dist/`. 请从干净的 Git 工作区构建，Windows 和 Linux 压缩包及校验文件将写入 `dist/`。

## License and credits / 许可证与致谢

OrbitRun is independently maintained and derived from [onWatch](https://github.com/onllm-dev/onwatch). Thanks to its authors and contributors. OrbitRun follows its own roadmap and is not officially affiliated with onWatch. OrbitRun 独立维护，基于 onWatch 演进，非 onWatch 官方项目，感谢原作者及贡献者。

OrbitRun's additions and combined distribution use [AGPL-3.0](LICENSE); upstream onWatch portions remain [GPL-3.0](LICENSE-GPL-3.0). Existing copyright and license notices are retained. OrbitRun 新增部分及组合发行采用 AGPL-3.0，上游部分保留 GPL-3.0 与原有版权、许可声明。

[Licensing details / 许可详情](docs/LICENSING.md) · [Acknowledgments / 详细致谢](docs/ACKNOWLEDGMENTS.md)
