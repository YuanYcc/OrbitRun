# OrbitRun

[English](README.md) · [下载](https://github.com/YuanYcc/OrbitRun/releases) · [更新日志](CHANGELOG.md) · [文档](docs/README.md)

**管理你已经在用的编程 Agent。** OrbitRun 把 Codex、Claude Code、Antigravity 等工具的额度记录、重置时间和使用历史汇总到本地面板，不替代这些官方工具。

OrbitRun 独立维护，由 onllm-dev 及其贡献者开发的 [onWatch](https://github.com/onllm-dev/onwatch) 提供项目基础。

## 开发版新功能

在「智能体」页[按剩余额度筛选](docs/platforms.md#plan-around-resets)，查看未来 6 小时、24 小时或 7 天的重置时间。点一条记录即可定位到对应工具，也能把筛选结果导出到本地日历。这项功能需从当前源码构建。

[![用示例读数展示额度筛选与近期重置时间](docs/screenshots/reset-planner.png)](docs/platforms.md#plan-around-resets)

## [v1.6.0 Preview 2](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.6.0-preview.2)

在「智能体」页[选择常用工具](docs/platforms.md)，置顶、最小化、隐藏、暂停采集或移入回收站。恢复后原设置与历史仍在。在同一台电脑上运行 [EMIMAP 0.5.1 桌面客户端](https://github.com/YuanYcc/EMIMAP/releases/tag/v0.5.1-preview.1)，双方授权后即可[免注册查看额度](docs/emimap.md)。

## 下载与启动

**[v1.6.0 Preview 2](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.6.0-preview.2)** · [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/OrbitRun-v1.6.0-preview.2-Windows-x64.zip) · [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/OrbitRun-v1.6.0-preview.2-Linux-x64.tar.gz) · [源码 tar.gz](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/OrbitRun-v1.6.0-preview.2-source.tar.gz) · [SHA256SUMS](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.6.0-preview.2/SHA256SUMS) · [从源码构建](#从源码构建)

**[稳定版 v1.3.1](https://github.com/YuanYcc/OrbitRun/releases/tag/v1.3.1)** · [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Windows-x64.zip) · [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/v1.3.1/OrbitRun-v1.3.1-Linux-x64.tar.gz)

试用预览版前，请先备份本地数据库和配置。完整解压桌面包后，按下表启动。

| 平台 | 启动方式 |
| --- | --- |
| Windows x64 | 解压后打开 `OrbitRun.exe`。桌面窗口需要 Microsoft Edge WebView2 Runtime。 |
| Linux x64 | 解压后在图形会话中运行包内程序。Ubuntu 24.04 如缺运行库，可安装 GTK 3 和 WebKitGTK 4.1：`sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0`。 |

两套构建来自同一源码提交。各平台的功能差异和验证范围见[更新日志](CHANGELOG.md)；交叉编译通过不代表已在实体桌面运行。包内不带动画审片视频或第三方动作数据。

## 主要功能

- **看额度和重置窗口。** 百分比仅对应各服务自己的窗口，不是可直接横比的 Token 余额，也不保证任务跑得完。过期或缺失数据不会算作可用额度。[支持的 Agent 与数据源](docs/agents.md)。
- **手动把工作交给指定模型。** 在本地预览、删改并标注目标模型，再复制或另存交接稿，自己到目标客户端使用。手动交接不会发送正文；跨 Agent 自动接力不在 1.4.0 的发布范围内。[模型交接说明](docs/integrations/MODEL-HANDOFF.md)。
- **手动接入 DeepSeek Harness。** 本地 Token 用量和可选的账户余额是两项独立数据；未配置或不受支持的字段显示为未知。[接入说明](docs/integrations/deepseek-harness/README.md)。
- **自定义外观，按需开启桌宠。** 在**设置 → 桌宠**导入并预览本机 `.opet`。符合条件的 Windows 或 Linux/X11 环境也能打开独立浮窗；不内置角色包，暂不支持原生 Wayland 浮窗。[桌宠说明](docs/integrations/DESKTOP-PETS.md)。

面板的本地数据留在设备上；启用的适配器可访问对应服务。模型交接前请检查发送内容，不要把账号密钥提交到 Git。

## 从源码构建

构建桌面预览版需要 Linux x64、Git、C 编译器、zip、unzip 和 [go.mod](https://github.com/YuanYcc/OrbitRun/blob/orbitrun-v1.6.0-preview.2/go.mod) 指定的 Go 工具链。请从干净的 Git 工作区构建，Windows 和 Linux 压缩包及 `SHA256SUMS` 将写入 `dist/`。

```sh
git clone --depth 1 --branch orbitrun-v1.6.0-preview.2 https://github.com/YuanYcc/OrbitRun.git
cd OrbitRun
./app.sh --build-desktop
```

在 Linux 上也可以单独构建基础 CLI。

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
| [`tests/`](tests)、[`scripts/`](scripts) | 测试与构建工具 |
| [`android/`](android)、[`extensions/`](extensions)、[`gnome-extension/`](gnome-extension) | 伴侣端和扩展源码，不在本次发包范围内 |

[发布流程](docs/RELEASE-PROCESS.md)规定了版本号、日志、双端打包和核验方式。

## 致谢与许可证

OrbitRun 独立维护，基于 [onWatch](https://github.com/onllm-dev/onwatch) 改进，不是上游的官方产品。原始英文致谢保留在 [README](README.md#acknowledgments)。

感谢以下七个项目的维护者和贡献者。你们公开的设计、实现或文档，为 v1.4.0 的调度重设计提供了参考：

- [AgentBridge](https://github.com/rodolfonobrega/agentbridge) · `@rodolfonobrega`
- [Agent Scheduler](https://github.com/takurot/agent-scheduler) · `@takurot`
- [Perpetual](https://github.com/SakethSripada/Perpetual-VSCode) · `@SakethSripada`
- [AgentSwap](https://github.com/bojieli/agentswap) · `@bojieli`
- [Runquay](https://github.com/dibyapp/runquay) · `@dibyapp`
- [Claudexor](https://github.com/razzant/claudexor) · `@razzant`
- [Agent Relay](https://github.com/bethvourc/agent--relay) · `@bethvourc`

这是设计参考致谢。相关改动由 OrbitRun 独立实现，不代表上述作者参与了 OrbitRun 的代码贡献，也不代表项目之间存在官方合作。

新增代码和组合发行采用 [AGPL-3.0](LICENSE)，上游部分继续遵循 [GPL-3.0](LICENSE-GPL-3.0)。详见[许可证说明](docs/LICENSING.md)。
