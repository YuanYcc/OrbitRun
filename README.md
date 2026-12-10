<p align="center"><img src="docs/media/orbitrun-logo.svg" alt="OrbitRun logo" width="84" height="84"></p>

<h1 align="center">OrbitRun</h1>

<p align="center"><strong>See which AI coding agent has room for your next task.</strong><br>One local dashboard for quotas, reset times, and usage across Codex, Claude Code, Antigravity, and more.</p>

<p align="center">
  <a href="https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Windows-x64.zip"><img alt="Windows x64" src="https://img.shields.io/badge/Windows-x64-2563eb?style=flat-square"></a>
  <a href="https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Linux-x64.tar.gz"><img alt="Linux x64" src="https://img.shields.io/badge/Linux-x64-475569?style=flat-square"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/License-AGPL--3.0-0f766e?style=flat-square"></a>
  <a href="https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1"><img alt="Release: v1.3.1 stable" src="https://img.shields.io/badge/Release-v1.3.1%20stable-7c3aed?style=flat-square"></a>
</p>

<p align="center"><a href="#quick-download"><b>Quick download</b></a> · <a href="README.zh-CN.md">简体中文</a> · <a href="docs/README.md">Documentation</a></p>

<p align="center"><a href="docs/media/orbitrun-v1.3.0-linux.webp"><img src="docs/media/orbitrun-v1.3.0-linux.webp" alt="OrbitRun desktop app showing agent quotas and reset times" width="960"></a><br><sub>Actual Linux X11 screenshot from the v1.3.0 source build, with demo data.</sub></p>

<!-- Add Muse's approved promotional GIF here once the actual export is available. -->


> **v1.4.0 release line:** Reviewed manual handoff, local task grouping, and desktop refinements. See [v1.4.0 notes](docs/RELEASE-v1.4.0.md). The manual path does not contact a provider; automatic cross-agent relay is outside this release.

## What you can do

- **Check before you start.** Compare recorded quotas and when they reset. With enough samples, estimate whether your next task fits. Missing data stays unknown.
- **See usage and estimated cost.** Track usage history and reference API prices. Configured official DeepSeek and Kimi wallets can show balances separately from plan quotas; MiniMax cash is entered manually.
- **Switch tools without starting from scratch.** Write, review, and copy a handoff brief for the next agent. OrbitRun doesn't automatically transfer vendor sessions.
- **Bring your own desktop pet.** Open an optional local `.opet` from Settings → Desktop pets → Open pet on the desktop. Use the ZIP download link in Settings, or get the pack from the separate Pet release.

[Supported agents and data sources](docs/agents.md) · [Changelog](CHANGELOG.md) · [Release notes and verification](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1)

## Quick download

**v1.3.1 is the current stable desktop release.** Choose one client package; the HD Pet pack is optional.

| Download | Start here |
| --- | --- |
| [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Windows-x64.zip) | Extract and run `OrbitRun.exe`. Requires Microsoft Edge WebView2 Runtime. |
| [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Linux-x64.tar.gz) | Extract and run `OrbitRun`. Requires GTK 3 and WebKitGTK 4.1; desktop pets require X11. |
| [HD Pet Pack](https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/OrbitRun-Desktop-Pets-HD.zip) | Eight unofficial characters, each in detailed and chibi styles. Extract and select an `.opet` in Settings → Desktop pets. |

[All release files](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1) · [Client SHA-256](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/SHA256SUMS) · [Pet SHA-256](https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/Pet-SHA256SUMS) · [Separate Pet release](https://github.com/YuanYcc/OrbitRun/releases/tag/pet-pack-v1.0.0)

Linux X11 was tested in a graphical session. Windows builds and automated tests passed; hands-on Windows GUI testing is still pending.

## 中文

**开工之前，先看哪个 AI 编程 Agent 的额度还够。** OrbitRun 在一个本地面板里汇总 Codex、Claude Code、Antigravity 等工具的剩余额度、重置时间和使用历史。数据够时能估算下个任务是否跑得完，缺数据就显示未知。

- **额度和现金分开看：** 已配置的官方 DeepSeek、Kimi API 钱包可读余额；MiniMax 现金手动记录，不等于 Token Plan。API 标价估算不代表实际账单。
- **换 Agent 也能接着做：** 整理、审阅后手动复制交接摘要，不会自动迁移会话。
- **桌宠独立下载：** 两端用同一份 `.opet`，从「设置 → 桌宠 → 打开桌面桌宠」导入。高清包包含 8 个角色、精致和 Q 版共 16 个 `.opet`，不随客户端安装。

**v1.3.1 正式版：** [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Windows-x64.zip) · [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Linux-x64.tar.gz) · [Pet 素材](https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/OrbitRun-Desktop-Pets-HD.zip) · [更新日志](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1)

Linux 截图使用演示数据，桌宠在 X11 图形环境验证。Windows 已通过构建和自动测试，原生窗口仍待实机验收。

## Build and run

Requires the Go version in [go.mod](go.mod). The compatibility command and configuration names have not changed.

```sh
go build -o orbitrun ./cmd/onwatch
./orbitrun --help
./orbitrun doctor
./orbitrun agents
```

For a monitored dashboard, configure your provider using [the documented setup](docs/README.md#provider-setup). Keep credentials out of Git. The dashboard reads locally stored samples; enabled provider adapters may make requests to their service. For the desktop app, use the downloads above. The inherited installation scripts may still fetch upstream onWatch packages, so use the build above for source on this branch.

## Repository layout

| Path | Contents |
| --- | --- |
| [`cmd/onwatch/`](cmd/onwatch) | Go command and daemon entry points |
| [`internal/`](internal) | Provider integrations, quota history, pricing, and web UI |
| [`android/`](android) | Android companion source |
| [`extensions/`](extensions), [`gnome-extension/`](gnome-extension) | Editor and desktop integrations |
| [`docs/`](docs) | User guides, architecture, and development notes |
| [`tests/`](tests), [`scripts/`](scripts) | Tests and build tooling |

## License

OrbitRun's additions and the combined distribution use [AGPL-3.0](LICENSE). The upstream onWatch portions remain under [GPL-3.0](LICENSE-GPL-3.0); existing copyright and license notices are retained. See [licensing notes](docs/LICENSING.md).

## Acknowledgments

This project is an independently maintained and substantially enhanced derivative of onWatch. Special thanks to the original authors and contributors for providing the foundation for this project. This project follows its own development roadmap and is not officially affiliated with onWatch.

Upstream: [onWatch](https://github.com/onllm-dev/onwatch).

For the v1.4.0 scheduling redesign, thank you to the maintainers and contributors of these projects for sharing their designs:

- [AgentBridge](https://github.com/rodolfonobrega/agentbridge) · `@rodolfonobrega`
- [Agent Scheduler](https://github.com/takurot/agent-scheduler) · `@takurot`
- [Perpetual](https://github.com/SakethSripada/Perpetual-VSCode) · `@SakethSripada`
- [AgentSwap](https://github.com/bojieli/agentswap) · `@bojieli`
- [Runquay](https://github.com/dibyapp/runquay) · `@dibyapp`
- [Claudexor](https://github.com/razzant/claudexor) · `@razzant`
- [Agent Relay](https://github.com/bethvourc/agent--relay) · `@bethvourc`

These are design acknowledgments. OrbitRun implements its own changes; this list does not imply code contribution or affiliation.
