# Changelog / 更新日志

[English](#english) · [简体中文](#简体中文)

## English

### Unreleased

- [Filter the agent dashboard](docs/platforms.md#plan-around-resets) by quota status and tool name. Compare five-hour and weekly meters, jump from upcoming resets to agent rows, and export filtered calendar events locally.

### v1.6.0 Preview 2 — Public preview

- Merge `refactor/de-monolith` with `preview/v1.6.0-preview.1`, bringing modular handlers/CLI/dashboard modules, dashboard XSS escaping, and fail-closed settings preservation into v1.6.0.
- Harden SQLite backup/restore: set `PRAGMA busy_timeout`, move/remove stale `-wal`/`-shm` sidecars on restore, and stream atomic file copies.
- Fix `SessionStore.PasswordHash` data races, guard SMTP encryption against nil sessions (HTTP 503), stop `ChangePassword` from minting leaked session tokens, and re-encrypt secrets + invalidate sessions on `SetupApply` password changes.
- Enforce per-IP `LoginRateLimiter` on HTTP Basic Auth for `/api/*` and raise `WriteTimeout` to `120s` to cover 82–85s handoff transfers.

### v1.6.0 Preview 1 — Local candidate (not published)

- Keep selected quota, paired-window estimates and reset evidence on one account; missing or stale readings remain unknown. Explicit basis-point query parameters are additive to the existing HTTP API.
- Separate a recent quota observation from a verified live account. Show status and service failures instead of false online/refresh claims; prepare a local, reviewed handoff from an Agent row.
- Invalidate an old handoff when a new source is rejected or still loading. Require reviewed source and destination before sending; retain decisions and discarded approaches in the manual template.
- Away Mode records actual verifier pass/fail/unknown; missing durable start acknowledgement, uncertain settlement or failed verification cannot advance the DAG. Real unattended execution remains unavailable without a trusted hard-cap host.
- Report the extent of chronological quota-model validation separately from whether the historical estimate exists.


### [v1.5.0 Preview 1](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.5.0-preview.1)

- Select favorite tools and manage platforms across the Agent list and usage tabs. Restore previous visibility and polling preferences from the recycle bin.
- Pair a local EMIMAP desktop client by mutual consent. Share quota summaries and optionally register manual reservations.
- Preserve separate five-hour and weekly observation times in the summary API and serialize concurrent reservations.

### v1.4.2 Preview 2 — Public preview

[Release and checksums](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.4.2-preview.2) · [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.4.2-preview.2/OrbitRun-v1.4.2-preview.2-Windows-x64.zip) · [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.4.2-preview.2/OrbitRun-v1.4.2-preview.2-Linux-x64.tar.gz)

- Separate observed quota windows, local spending and task forecasts.
- Personal AI planning adds routing suggestions and experimental bounded authorization for Away Mode.
- Manual handoff and read-only checks remain available; unattended dispatch and real automatic cross-agent flows are not validated for this release.
- v1.3.1 remains the stable release.

### v1.3.1 — Stable

- Added a direct download for the optional HD desktop pet pack in Settings.
- Extract and import local `.opet` files manually. Native Linux pets require X11.

### v1.3.0 — Desktop entry and wallets

- Unified Windows and Linux/X11 pet launcher, with native-pixel rendering where practical and the existing frame rate.
- Console-free Windows background discovery and DSH detection without PATH.
- Separate DeepSeek and Kimi API wallets; manual MiniMax cash tracking.

[Release notes and verification](docs/RELEASE-v1.3.0.md)

### v1.2.0 — Private desktop preview

- Independent transparent Linux/X11 pet window: click to pause or resume, drag to move, middle-click for gestures and right-click to close.
- Windows native floating pets support OPET animation and static PNG/JPEG import.
- Fixed idle repaint after shape changes and separated waiting from explicit resume.
- Native Wayland and desktop dialogue bubbles were not included.

### v1.1.1 — Private localization test

- Language settings persist across desktop restarts and loopback port changes.
- Added Simplified and Traditional Chinese for settings, quota forecasts and reset status.

### v1.1.0 — Private desktop test

- Pets sit by default; optional roaming alternates 20–34 seconds of rest and 2.7–4.7 seconds of walking.
- Both preview buttons play a single gesture; stopping returns to rest. Speech and quota events do not trigger motion.
- Dialogue bubbles avoid overlap and retain speaker pointers; older walking-only packs remain compatible.
- In-app only; no model calls, animated OS overlay or bundled third-party character art.

### v1.0.0 — Desktop preview

- First release under OrbitRun's own version numbering, marked as a prerelease.
- Windows and Linux x64 packages built from one source revision, with checksum verification.
- Agent snapshots, exact-model context handoff and local context export.
- Optional DeepSeek Harness token activity and separately configured wallet balance.
- Local OPET animation preview; Windows retained native static-image import.
- Separated preview and stable downloads while retaining earlier links and history.
- Real provider accounts, native DSH SDK sessions and unlisted operating systems were not certified.

---

## 简体中文

### 尚未发布

- 「智能体」页新增[额度筛选与重置时间表](docs/platforms.md#plan-around-resets)。支持按名称搜索、分别对比五小时与七天额度、从重置事件定位工具，以及导出本地日历文件。

### v1.6.0 Preview 2 — 公开预览版

- 合流 `refactor/de-monolith` 与 `preview/v1.6.0-preview.1`，将模块化处理器/CLI/看板、Dashboard XSS 转义以及配置损坏防覆盖修复合入 v1.6.0。
- 加固 SQLite 备份与恢复：备份增加 `PRAGMA busy_timeout`，恢复时同步移走或清理残留 `-wal`/`-shm` 文件，并将文件复制改为流式原子替换。
- 修复 `SessionStore.PasswordHash` 数据竞争、SMTP 加密空指针（返回 503）、`ChangePassword` 误铸造泄漏会话令牌，以及 `SetupApply` 改密漏掉重加密与会话失效的问题。
- 为 `/api/*` 的 HTTP Basic Auth 接入按 IP 限流的 `LoginRateLimiter`，并将 `WriteTimeout` 提至 `120s` 以覆盖 82–85s 模型交接传输。

### v1.6.0 Preview 1 — 本地候选版（未公开发布）

- 本次所选额度、配对窗口任务估计及重置依据绑定同一账号；缺失/过期仍为未知。新增明确基点查询参数，兼容旧 HTTP API。
- 区分近期额度采样与已验证在线账号，真实展示服务失败及刷新结果；可从 Agent 行直接准备本地人工审阅交接。
- 新来源非法或还未读取时作废旧交接内容；发送前确认来源和目标，手动模板保留决策及排除方案。
- 暂离模式区分验收通过、失败与未知；缺少持久启动回执、费用未结算或验收失败不能进入后续 DAG 步骤。真实无人值守执行仍需可信硬封顶宿主。
- 历史预测结果是否存在，与时间留出回测表现分开报告。


### [v1.5.0 公开预览版 1](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.5.0-preview.1)

- 在智能体页选择常用工具，管理置顶、最小化、隐藏和采集状态。回收站保留设置与历史。
- 桌面端可与 EMIMAP 免注册配对。双方同意后共享额度摘要，可选手动预约。
- 摘要接口分别返回五小时和每周额度的读取时间，并处理并发预约。

### v1.4.2 Preview 2 公开预览版

[发行说明和校验文件](https://github.com/YuanYcc/OrbitRun/releases/tag/orbitrun-v1.4.2-preview.2) · [Windows x64](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.4.2-preview.2/OrbitRun-v1.4.2-preview.2-Windows-x64.zip) · [Linux x64](https://github.com/YuanYcc/OrbitRun/releases/download/orbitrun-v1.4.2-preview.2/OrbitRun-v1.4.2-preview.2-Linux-x64.tar.gz)

- 分开显示额度周期、读数时间、本地支出与任务预测。
- 个人 AI 规划加入调度建议和实验性暂离模式的有界授权。
- 保留手动交接和只读核对；无人值守派发、真实自动接管等尚未通过正式验收。
- 当前稳定版仍是 v1.3.1。

### v1.3.1 正式版

- 设置中新增可选高清桌宠包的直接下载入口。
- 解压后手动导入本机 `.opet` 文件；Linux 原生桌宠需要 X11。

### v1.3.0 桌面入口与钱包

- Windows 与 Linux/X11 统一桌宠启动入口，尽量采用原像素绘制并保留现有帧率。
- Windows 后台探测不弹控制台；DSH 不在 PATH 中也可识别常见安装。
- DeepSeek、Kimi API 钱包独立显示；MiniMax 现金支持手动记录。

[发行说明及测试范围](docs/RELEASE-v1.3.0.md)

### v1.2.0 私人桌面浮窗测试

- Linux/X11 支持独立透明桌宠窗口：单击暂停或继续、拖动移动、中键试动作、右键关闭。
- Windows 原生浮窗支持 OPET 动画及静态 PNG/JPEG 导入。
- 修复轮廓变化后的待机重绘，并区分等待与手动继续。
- 本版不包含原生 Wayland 支持及浮窗对白。

### v1.1.1 私人本地化测试

- 语言设置可跨客户端重启及本地端口变化保留。
- 补齐设置、额度预估和重置状态的简繁中文。

### v1.1.0 私人桌面测试

- 桌宠默认坐姿；开启走动后休息 20–34 秒，再走动 2.7–4.7 秒。
- 两个预览入口均可播放一次专属动作，停止后回到待机；台词和额度事件不触发动画。
- 台词气泡独立避让并保留指向，兼容旧走路素材包。
- 仅应用内运行，不调用模型、不新增系统动画浮窗、不内置第三方同人角色素材。

### v1.0.0 桌面预览版

- OrbitRun 独立版本编号后的首次发行，标记为预发行版。
- Windows 与 Linux x64 同源构建，分别提供安装包及校验。
- Agent 额度摘要、指定模型的上下文交接和本地导出。
- 可选 DeepSeek Harness Token 用量及单独配置的钱包余额。
- 本地 OPET 动画预览；Windows 保留原生浮窗静态图片导入。
- 正式版与预览版独立维护，保留历史版本及下载链接。
- 未认证真实服务商账号、原生 DSH SDK 会话或未列出的系统。

---

Verify release archives with the supplied SHA-256 checksums where available. Build and automated test results do not imply native runtime verification.

请使用发行版提供的 SHA-256 校验值（如有）验证下载。构建和自动测试通过不等同于实机验收通过。
