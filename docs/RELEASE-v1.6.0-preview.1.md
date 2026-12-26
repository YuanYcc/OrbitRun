# OrbitRun v1.6.0 Preview 1 / 本地候选

This is a local preview candidate based on the public main commit `dd6eedb18df7871e49f933cd045bc920dfc924bd`, not a new release published on GitHub. The public stable release and existing preview download links are unchanged. See the accompanying verification report for exact test and build evidence.

## Changes

- Keep quota and paired manual estimates on one account. Missing quota is unknown, not zero; one account's available balance is never borrowed from another. GET `task_cost_bps` and `weekly_cost_bps` explicitly use integer basis points. Existing GET percentage-point parameters and manual queue fraction units remain compatible.
- Make stale observations and failure to load quota visible. Quota observations do not attest a live authenticated session. Opening the handoff editor from an Agent row selects only a provider label; it does not send a task or verify a target account.
- Clear a previous conversation and prevent late results from restoring it when file selection starts or fails. Explicitly show the selected source for reviewed sends and exports. Manual handoff remains owner-edited, not proof of native execution.
- Distinguish known verifier rejection from missing terminal verification; preserve unsettled amounts. Advancement requires durable native start acknowledgement plus matching terminal evidence, known cost and successful verifier outcome, all within the original constraints. No fallback or automatic retry is introduced.
- `sounding predict` adds `validation_state` alongside estimated P50/P90 and chronological holdout metrics. This is descriptive historical backtesting, not a guaranteed model or authority to spend.

## Limits

- No real provider account or paid API is required to test these changes. The stock desktop still cannot enable bounded unattended execution without a trusted local host that actually implements hard caps and original-turn evidence. Never equate a draft, queued task, quota sample or terminal receipt alone to permission to execute.
- Native Windows execution and desktop display acceptance require the corresponding OS/session. A cross-built Windows executable or Chromium test is not equivalent to native WebView2 acceptance. Linux desktop requires the supported GTK/WebKitGTK environment; native desktop pets require X11.
- Existing authorization rules, manual handoff scope, privacy restrictions and upstream attribution remain intact. See [LICENSE](../LICENSE), [platforms](platforms.md), [experimental features](EXPERIMENTAL.md), and [EMIMAP](emimap.md).

---

基于公开 main 的本地 v1.6.0 Preview 1 候选版，未创建 GitHub 发行版，旧稳定版及公开预览下载地址不变。实际测试、构建及未验证项请参照随包验收说明。

## 改进

- **额度不串号**：选定周期的样本、重置时间、配对窗口任务预算估算只使用同一账号。新增整数 `_bps` 基点查询参数，既有百分比与预约小数接口保持兼容。
- **真实状态**：明确区分近期额度样本、过期数据、加载失败、未验证账号；从 Agent 行可进入手动交接，只选择目标工具标签，不自动发送。
- **交接来源一致**：重新选择文件即作废旧内容，失败和迟到请求不能恢复旧待发送内容。发送前确认实际来源和目标；手动交接可记录决策、排除方案及修正。
- **暂离证据可靠**：已通过、明确失败、证据未知分别显示；未结算保持原预算占用。只有原授权、持久原任务启动回执、匹配结束证据、确切费用与验收通过均成立时才可进入下一步；不增设自动重试或换模型。
- **预测可信度分层**：有历史估计不等于有足够回测，回测不保证未来消耗，更不能作为付款授权。

## 已知限制

默认桌面未接入可信且可硬封顶的无人值守执行宿主，暂离真实自动派发仍不可用。未调用真实收费服务。Windows 交叉编译和 Chromium 离线测试不代表 Windows 原生 WebView2 验收；Linux 原生桌面依赖 GTK/WebKitGTK，桌宠需要 X11。

许可证与上游署名：[LICENSE](../LICENSE)。
