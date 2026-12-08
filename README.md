# OrbitRun

**A local dashboard for AI coding-agent quotas, reset times, and usage history.**

This project is an independently maintained and substantially enhanced derivative of onWatch. Special thanks to the original authors and contributors for providing the foundation for this project. This project follows its own development roadmap and is not officially affiliated with onWatch.

Upstream: [onWatch](https://github.com/onllm-dev/onwatch) · [中文说明](#中文) · [Documentation](docs/README.md)

OrbitRun keeps the onWatch daemon, SQLite storage, and provider adapters. It adds a quota-reset countdown, task-fit estimates based on local samples, model list-price estimates, manual Codex refresh, and a coding-agent overview. Missing quota or reset information stays unknown; estimated prices are not invoices. See the [supported agents and data sources](docs/agents.md).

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

## License

OrbitRun's additions and the combined distribution use [AGPL-3.0](LICENSE). The upstream onWatch portions remain under [GPL-3.0](LICENSE-GPL-3.0); existing copyright and license notices are retained. See [licensing notes](docs/LICENSING.md).

## 中文

OrbitRun 是 onWatch 的独立衍生项目，主要用来查看编程代理的额度、重置时间和使用历史。它增加了按本地样本估算本次任务是否够用、公开标价估算、Codex 手动刷新和代理汇总。没有样本时不猜额度，标价不等于实际账单。

上面的构建命令会生成 `orbitrun`。旧命令名 `onwatch`、配置变量和数据位置继续兼容。当前 GitHub 导入的是源码，不是已经发包的正式版。见[文档索引](docs/README.md)和[实验性功能说明](docs/EXPERIMENTAL.md)。

<!-- Source snapshot: 76a8554b3c001b346ad20c7707f7f9fc7bdab0d6 -->
