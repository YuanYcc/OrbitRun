# 每任务额度预测 MVP

这条命令在一项**新任务开始前**，用同类历史任务的实际额度增量预测它的消耗。它与「已有余额 − 填写的预算」以及「按当前速度估算重置前总消耗」不同。输出是额度窗口的百分比变化，不是任务完成进度、美元成本或调度授权。

这是离线手工数据入口。只接受显式提供的本地文件，不读 Agent 登录目录、不调用模型、不写用户配置。当前没有自动接入真实平台测量，不能用系统总额度、令牌量或虚构记录填出某个任务的结果。

```sh
onwatch sounding predict --history measurements.json \
  --platform codex --account local-alias --model exact-model-name \
  --task-type tests --window five_hour
```

输入一个 JSON 数组，最多 1 MiB、1000 条。以下只演示格式，不是实测，也不足以产生预测：

```json
[{
  "platform":"codex", "account":"local-alias", "model":"exact-model-name",
  "task_type":"tests", "window":"five_hour",
  "started_at":"2026-01-01T08:00:00Z", "finished_at":"2026-01-01T08:30:00Z",
  "before_reset_at":"2026-01-01T12:00:00Z", "after_reset_at":"2026-01-01T12:00:00Z",
  "before_used_bps":2000, "after_used_bps":2350, "attribution":"isolated_task"
}]
```

- 仅在这段时间内该额度账户确实只跑了此任务，且前后都读取到同一窗口真实用量时，填 `isolated_task`。账户可以用稳定的本地别名，不填实际账号、提示词或密钥。每个额度窗分别一条记录。350 bps 等于 3.5 个百分点。
- 五个字段必须完全匹配。完成时间严格早于预测截止点、未跨重置、读数有效且不与同账号同窗口的任何已提供记录重叠，才计入样本。历史可附上无法归因的并发任务的起止时间，以便剔除冲突；读数未知就留空，不填 0。
- 至少 10 条才输出 P50 和 P90 经验分位数（nearest-rank），不是 90% 命中承诺。保守估计不作为发起任务的依据；样本稀少、不再有代表性或窗口显示精度低时，误差可能很大。
- 回测从最近最多 20 个可评分任务逐个往前看，每次只训练在该任务开始前已完成的记录；报告 P90 覆盖条数，并将 P50 的平均绝对误差与「直接用上一个同类任务消耗」对比。没有可回测记录就不报误差；`--as-of` 允许复核历史切点。真实校准要有真测数据，目前测试使用合成样本。
- `validation_state` 独立于 `available`：`unavailable`（样本不足）、`unvalidated`（已有估计但无留出点）、`limited`（1–9 个留出点）、`degraded`（至少 10 个留出点、但 P90 实测覆盖不足 90% 或 P50 平均绝对误差劣于上一条基线）、`validated`（至少 10 个留出点且达到上述经验指标）。最后一种也只描述本次输入历史的经验表现，不是统计置信保证、真实账户余额或授权依据。
