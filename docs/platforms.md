# 只看你在用的 Agent

**选择常用工具**位于「智能体」页。勾选常用的几项，点「应用选择」即可。可以一键选中当前检测到的工具，也可以保留尚未安装的工具。取消勾选只会隐藏工具，已有采集设置保持原样。

![在十项工具中勾选 Claude Code、Codex CLI 和 Gemini CLI](media/platform-center.webp)

## 收起、隐藏和恢复

每个工具右上角的「…」可直接操作。进入「平台管理」还能搜索编程工具和其他额度来源，切换「已显示」「已隐藏」「回收站」。

| 操作 | 显示变化 | 自动采集 |
| --- | --- | --- |
| 置顶、取消置顶 | 置顶组排在前面，组内可调整顺序 | 保持原设置 |
| 最小化、展开 | 在智能体页收成摘要或恢复详情 | 保持原设置 |
| 隐藏、重新显示 | 暂时移出智能体列表和相关的额度页签 | 保持原设置 |
| 暂停采集、允许采集 | 历史额度仍可查，注意最后读取时间 | 停止该平台自动轮询，恢复需已有可用配置 |
| 移入回收站 | 二次确认后移出列表，保留账号配置与历史 | 停止自动轮询 |
| 恢复 | 还原原先的隐藏、置顶和最小化状态 | 恢复之前的设置，原来暂停的仍暂停 |

- 可在移除后的提示中点「撤销」，也可稍后从「回收站」恢复。原先隐藏的工具恢复后位于「已隐藏」。
- 操作针对平台下的全部账号。选择常用工具不影响其他额度来源。DeepSeek Harness 读取本机数据，没有自动轮询开关。隐藏与回收均保留凭据和数据，若需撤销第三方凭据，请在相应服务中操作。
- 平台设置保存在当前 OrbitRun 数据库。共享同一实例的使用者会看到相同设置。两个窗口同时操作时，旧页面会提示重新核对。若提示采集启动失败，检查平台配置和运行日志。
- 停止自动轮询不会终止已发到第三方的请求，也不阻止本机检测、用户手动读取或已配置的外部写入。

## 与 EMIMAP 配对

桌面版在智能体列表上方显示 **EMIMAP 本机授权**。开关默认关闭。开启后，在同一个系统用户下启动 EMIMAP 0.5.1 桌面版，进入「控制台 → OrbitRun」，点「重新检查」后确认只读连接。无需注册、开放公网端口或填写管理员密码。

要允许手动预约，先了解[实验功能](EXPERIMENTAL.md)。在桌面资料目录的 `.env` 中设置 `ONWATCH_EXPERIMENTAL=1` 并重启，随后在 EMIMAP 单独授权写入。每次预约都需用户确认。连接不派发真实任务。关闭本机授权可立即使现有连接密钥失效。详见[连接范围及安全说明](emimap.md)。

## Try the development build

In **Agents**, choose your tools or use each row’s menu to pin, minimize, hide, pause polling or move a platform to the recycle bin. Restoring it preserves previous settings and history. Preferences apply to the current database. Desktop users can separately enable [local EMIMAP access](emimap.md).

From a clean checkout on x86-64 Linux with Go 1.26.11, a C compiler, zip and unzip, run `./app.sh --build-desktop`. The two desktop archives and checksums are under `dist/`. Get [v1.5.0 Preview 1](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.5.0-preview.1) for these features.

For isolated browser verification, start a **disposable** empty instance with the login name `runner`, install Playwright with Chromium outside the app, and pass the password via standard input. The following test changes platform settings and checks reloads and narrow screens.

```sh
ORBITRUN_TEST_URL=http://127.0.0.1:9211 ORBITRUN_DISPOSABLE_TEST=1 \
  node tests/browser/platform-center.spec.cjs < /path/to/test-password
```
