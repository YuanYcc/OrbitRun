# OrbitRun

**A local dashboard for AI coding-agent quotas, reset times, and usage history.**

This project is an independently maintained and substantially enhanced derivative of onWatch. Special thanks to the original authors and contributors for providing the foundation for this project. This project follows its own development roadmap and is not officially affiliated with onWatch.

Upstream: [onWatch](https://github.com/onllm-dev/onwatch) · [中文说明](#中文) · [Documentation](docs/README.md)

OrbitRun keeps the onWatch daemon, SQLite storage, and provider adapters. It adds a quota-reset countdown, task-fit estimates based on local samples, model list-price estimates, manual Codex refresh, and a coding-agent overview. Missing quota or reset information stays unknown; estimated prices are not invoices. See the [supported agents and data sources](docs/agents.md).

## Download v1.3.0 · Desktop preview

[OrbitRun v1.3.0](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.0) is a desktop prerelease. These downloads do not replace the source version on this branch.

| Download | How to start |
| --- | --- |
| [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Windows-x64.zip) | Extract and launch `OrbitRun.exe`. Requires WebView2 Runtime. |
| [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Linux-x64.tar.gz) | Extract and launch `OrbitRun`. Requires GTK 3 and WebKitGTK 4.1; the desktop overlay requires X11. |
| [Pet starter pack](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Pet-Starter.zip) | Optional, same file on both platforms. Extract and open the included `.opet` in Settings → Desktop pets → Open pet on the desktop. |

[Release notes](https://github.com/YuanYcc/OrbitRun/blob/ce20cb7a38526d6102106cf497c84f6a495a8515/docs/RELEASE-v1.3.0.md) · [Pet guide](https://github.com/YuanYcc/OrbitRun/tree/preview/desktop-v1.3.0/Pet) · [Client checksums](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/SHA256SUMS) · [Pet checksum](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/Pet-SHA256SUMS)

Linux X11 pet behavior was tested in a graphical session. Windows builds and automated checks passed; hands-on Windows GUI testing is still pending. The public Pet starter includes only OrbitRun's sample robot.

## Build and run

Requires the Go version in [go.mod](go.mod). The compatibility command and configuration names have not changed.

```sh
go build -o orbitrun ./cmd/onwatch
./orbitrun --help
./orbitrun doctor
./orbitrun agents
```

For a monitored dashboard, configure your provider using [the documented setup](docs/README.md#provider-setup). Keep credentials out of Git. The dashboard reads locally stored samples; enabled provider adapters may make requests to their service. For the desktop preview, use the downloads above. The inherited installation scripts may still fetch upstream onWatch packages, so use the build above for source on this branch.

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

上面的构建命令会生成 `orbitrun`。旧命令名 `onwatch`、配置变量和数据位置继续兼容。这个分支仍是原源码线，桌面预发行版在独立分支。见[文档索引](docs/README.md)和[实验性功能说明](docs/EXPERIMENTAL.md)。

### v1.3.0 桌面预发行下载

| 下载 | 怎么用 |
| --- | --- |
| [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Windows-x64.zip) | 解压后运行 `OrbitRun.exe`，需要 WebView2 Runtime。 |
| [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Linux-x64.tar.gz) | 解压后运行 `OrbitRun`，需要 GTK 3 和 WebKitGTK 4.1；桌面浮窗需要 X11。 |
| [Pet 素材](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/OrbitRun-v1.3.0-Pet-Starter.zip) | 两端通用的机器人入门包，不是客户端。解压后在「设置 → 桌宠 → 打开桌面桌宠」选择 `.opet`。 |

桌宠素材与客户端分开下载。公开素材只含项目自有机器人。Linux X11 图形环境已验证桌宠操作；Windows 构建与自动测试通过，尚未进行真人桌面操作验收。

[更新日志与验证范围](https://github.com/YuanYcc/OrbitRun/blob/ce20cb7a38526d6102106cf497c84f6a495a8515/docs/RELEASE-v1.3.0.md) · [Pet 使用说明](https://github.com/YuanYcc/OrbitRun/tree/preview/desktop-v1.3.0/Pet) · [客户端 SHA-256](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/SHA256SUMS) · [Pet SHA-256](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.0/Pet-SHA256SUMS)

<!-- Source snapshot: 76a8554b3c001b346ad20c7707f7f9fc7bdab0d6 -->
