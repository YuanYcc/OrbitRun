# OrbitRun

**Manage the coding agents you already use.** OrbitRun puts recorded quotas, reset times, and usage history for Codex, Claude Code, Antigravity, and other tools in one local dashboard. It does not replace the official agents.

Use the quota comparison to see which recent snapshots meet a minimum remaining percentage. Each provider's percentage refers to its own quota window, not an equivalent token budget or a prediction that a task will finish. Stale data, missing values, or unknown reset times do not qualify. See [supported agents and data sources](docs/agents.md) · [中文说明](#中文).

## Build and run

Requires the Go version in [go.mod](go.mod). The compatibility command and configuration names have not changed.

```sh
go build -o orbitrun ./cmd/onwatch
./orbitrun --help
./orbitrun doctor
./orbitrun agents
```

For a monitored dashboard, configure your provider using [the documented setup](docs/README.md#provider-setup). Keep credentials out of Git. The dashboard reads locally stored samples; enabled provider adapters may make requests to their service. This repository does not yet publish its own installation binaries. The inherited installation scripts may still fetch upstream onWatch packages, so use the build above for this OrbitRun source.

## Repository layout

| Path | Contents |
| --- | --- |
| [`cmd/onwatch/`](cmd/onwatch) | Go command and daemon entry points |
| [`internal/`](internal) | Provider integrations, quota history, pricing, and web UI |
| [`android/`](android) | Android companion source |
| [`extensions/`](extensions), [`gnome-extension/`](gnome-extension) | Editor and desktop integrations |
| [`docs/`](docs) | User guides, architecture, and development notes |
| [`tests/`](tests), [`scripts/`](scripts) | Tests and build tooling |

## Acknowledgments

This project is an independently maintained and substantially enhanced derivative of onWatch. Special thanks to the original authors and contributors for providing the foundation for this project. This project follows its own development roadmap and is not officially affiliated with onWatch.

Upstream: [onWatch](https://github.com/onllm-dev/onwatch).

## License

OrbitRun's additions and the combined distribution use [AGPL-3.0](LICENSE). The upstream onWatch portions remain under [GPL-3.0](LICENSE-GPL-3.0); existing copyright and license notices are retained. See [licensing notes](docs/LICENSING.md).

## 中文

OrbitRun 把你已经在用的编程 Agent 放到同一个工作台。先看额度、重置时间和最近记录，再决定去哪一个官方工具开工。额度百分比只代表该 Agent 自己的窗口，不能当成跨模型的任务成本。暂无数据时显示未知。

上面的构建命令会生成 `orbitrun`。旧命令名 `onwatch`、配置变量和数据位置继续兼容。当前 GitHub 导入的是源码，不是已经发包的正式版。见[文档索引](docs/README.md)和[实验性功能说明](docs/EXPERIMENTAL.md)。

<!-- Source snapshot: 76a8554b3c001b346ad20c7707f7f9fc7bdab0d6 -->
