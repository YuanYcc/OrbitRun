# 只看你在用的 Agent

**选择常用工具**位于「智能体」页。勾选常用的几项，点「应用选择」即可。可以一键选中当前检测到的工具，也可以保留尚未安装的工具。取消勾选只会隐藏工具，已有采集设置保持原样。

![在十项工具中勾选 Claude Code、Codex CLI 和 Gemini CLI](media/platform-center.webp)

## Plan around resets

### 在下一次重置前安排工作

当前源码新增「按额度筛选」「即将重置」和「工具对照」。下图使用模拟读数。已发布的 Preview 2 安装包仍使用原有界面。

![智能体页按窗口展示剩余额度和重置时间](screenshots/reset-planner.png)

1. 设置「最低剩余额度」，点环形图旁的状态，再输入工具名或平台名。点圆环或「清除筛选」恢复全部可见工具。筛选只影响当前页面，清除筛选后可继续调整顺序。
2. 在「即将重置」选择未来 6 小时、24 小时或 7 天。最早的三项默认展开，点「展开全部」查看更多。时间按设备所在时区显示。点击一项即可定位到对应工具。
3. 点「导出 .ics」保存当前筛选和时段内的所有重置事件，包括收起的条目。文件包含工具名、额度窗口和重置时间，不含余额、账号或聊天内容。导入日历后不会自动同步。若供应商调整重置时间，请核对已导入的条目。

五小时和七天窗口独立计时。所有适用窗口的近期读数都达到门槛且高于 1% 时，工具才会归入「额度达标」。任一近期读数低于门槛或不高于 1%，即归入「不足或用尽」。缺失或过期的读数不能证明额度达标。两个窗口均不适用的工具单独归类。日历仅采用最近 15 分钟内读取、带有明确未来重置时间的窗口。不同窗口互不推算。

### 对照常用工具，只导出需要的重置时间

![工具对照中选中 Claude Code 的七天窗口和 Codex CLI 的五小时窗口](screenshots/quota-comparison.png)

点「工具对照」并选择要比较的工具。打开时优先选中筛选结果的前两项，不够两项时从其他可见工具补齐。还可以添加第三个工具。对照不会更改工具顺序或筛选条件。

每一行对应一个工具。进度条上的竖线标出最低剩余额度。对照里可以同时查看读数时间、重置时刻和倒计时。已过重置时间的读数只作为历史记录展示。时间无效、数据源不可用和缺少读数都有单独提示。

勾选个别重置时刻后点「导出 .ics」。此处列出对照工具所有有效的未来重置，不受首页时段限制。若刷新时发现时间已变或读数失效，原勾选会取消。按 Esc 关闭对照并清空选择。

### Using the development build

On **Agents**, choose a status beside the ring, then search by tool or provider. The ring counts all visible tools. Selecting the ring clears the filters and restores reordering. Filtering preserves pins, visibility, polling preferences and the saved tool order.

**Upcoming resets** shows the next 6 hours, 24 hours or 7 days in your device's time zone. Select a reset to focus its agent. **Show all** expands the list beyond the first three entries. **Export .ics** saves every matching reset, including collapsed entries, as a one-minute event marked free. The local calendar file carries the tool name, window and UTC time. It omits balances, account details and conversations. Recheck imported events if a reset changes. The export is a snapshot.

All applicable windows must have recent readings at or above the threshold and above 1% for an agent to pass. Any recent reading below the threshold or at most 1% takes precedence. Missing or stale readings cannot establish a pass. Tools with no applicable windows are counted separately. The planner only schedules explicit future resets from readings at most 15 minutes old. Five-hour and weekly readings are evaluated independently. No provider call, automatic handoff or reservation is initiated by the planner.

**Compare tools** opens with the first two matching agents, filling any spare slot from other visible tools. Pick up to three agents to see when each window was recorded, how its remaining percentage compares to the threshold marker, and when it resets. Historical readings are labelled separately. The checkboxes cover every confirmed future reset for the tools you choose, independently of the dashboard time range.

Select individual reset times and use **Export .ics** to save just those events. A changed reset time or expired reading clears its check mark. Press **Esc** to close the comparison and discard selections. The tool order and dashboard filters stay intact.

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

To check the planner, use a fresh disposable instance with the same setup as above. The browser test supplies synthetic agent readings, checks keyboard focus, inspects filtered and individually selected calendar exports, and checks all four languages on desktop and narrow screens.

```sh
ORBITRUN_TEST_URL=http://127.0.0.1:9211 ORBITRUN_DISPOSABLE_TEST=1 \
  node tests/browser/reset-planner.spec.cjs < /path/to/test-password
```
