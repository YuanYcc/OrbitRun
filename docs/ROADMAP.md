# OrbitRun development roadmap / 开发路线

[English](#english) · [简体中文](#简体中文)

## English

OrbitRun is an independently maintained derivative of onWatch. Its goal is to evolve from a local AI usage dashboard into a quota-aware, cross-provider coding-agent workspace. This is a living roadmap, not a promise of delivery dates.

### Current progress — 2026-12-09

| Area | Status | Evidence and next step |
| --- | --- | --- |
| Quota and usage dashboard | Released | Compare recorded usage, reset times and estimates; unknown data remains unknown. |
| Desktop clients | Released | v1.3.1 Windows and Linux packages; native Windows GUI acceptance remains pending. |
| Manual context handoff | Available / improving | Prepare, review and export handoff briefs; improve import verification. |
| Local scheduling | Preview | Task drafts, queue and offline execution receipts; verify persistence and recovery. |
| Agent discovery and execution | In development | Improve local discovery and validate real execution adapters with user authorization. |
| Quota-aware continuation | Partial / offline | Validate checkpoints, target selection and real provider handoff before enabling automation. |
| Personal AI planning | Preview / offline | Validate task decomposition and dependency handling before live model execution. |
| Independent cross-review | Preview / offline | Validate review, repair and acceptance workflows with real providers. |
| Cross-platform acceptance | Pending | Complete native Windows and Linux end-to-end checks and publish matching source and checksums. |

The v1.4.2 preview work is not equivalent to a production-ready autonomous scheduler. See [CHANGELOG](../CHANGELOG.md) and [README](../README.md) for the published release status.

### Next milestones

1. Complete local agent discovery, explicit authorization and real execution verification.
2. Validate quota-aware scheduling, checkpoints, interruption recovery and cross-agent continuation.
3. Connect personal AI planning to supported provider APIs and verify task allocation.
4. Validate independent review, repair and final acceptance across models.
5. Complete native desktop testing, documentation, reproducible release instructions and matching source distribution.

### Longer-term direction

Improve provider compatibility, localization, accessibility, resource forecasting and portable handoff formats. Prefer small, verifiable releases and transparent limitations over unverified feature claims. Keep credentials local where practical, require explicit authorization for execution, and avoid silently migrating vendor sessions.

See [project sustainability](SUSTAINABILITY.md) for maintenance and support priorities.

## 简体中文

OrbitRun 是基于 onWatch 独立维护和发展的开源项目，目标是从本地 AI 用量面板发展为具备额度感知能力的跨供应商编程 Agent 工作台。本路线图持续更新，不承诺固定交付日期。

### 当前进度（2026-12-09）

| 模块 | 状态 | 进展与下一步 |
| --- | --- | --- |
| 额度与用量面板 | 已发布 | 汇总已记录的额度、重置时间及估算；缺失数据保持未知。 |
| 桌面客户端 | 已发布 | v1.3.1 提供 Windows、Linux 包；Windows 原生界面实机验收仍待完成。 |
| 手动上下文交接 | 已有 / 改进中 | 整理、审阅、导出交接摘要，完善导入核验。 |
| 本地任务调度 | 预览 | 任务草稿、队列及离线执行回执；继续验证持久化和恢复。 |
| Agent 识别与执行 | 开发中 | 完善本地识别，在用户授权下验证真实执行适配。 |
| 额度感知与任务接力 | 部分实现 / 离线 | 验证检查点、目标选择和真实供应商交接后再启用自动化。 |
| 个人 AI 规划 | 预览 / 离线 | 验证任务拆分和依赖管理，再接入真实模型执行。 |
| 独立交叉审查 | 预览 / 离线 | 使用真实供应商验证审查、修复及验收流程。 |
| 跨平台验收 | 待完成 | 完成 Windows、Linux 原生端到端测试，发布对应源码及校验值。 |

v1.4.2 预览阶段不代表自主调度已经达到生产可用水平。公开发行状态以[更新日志](../CHANGELOG.md)和[项目介绍](../README.md)为准。

### 下一阶段里程碑

1. 完成本地 Agent 识别、明确授权与真实执行验证。
2. 验证额度感知调度、检查点、中断恢复与跨 Agent 接力。
3. 接入个人 AI 规划所需的供应商 API，验证任务分配。
4. 验证多模型独立审查、修复与最终验收。
5. 完成原生桌面测试、文档、可复现发行说明及对应源码公开。

### 长期方向

持续完善供应商兼容性、本地化、无障碍、资源预测与可移植交接格式。优先小步发布、可验证结果及透明的功能限制。尽可能在本地管理凭据，执行须明确授权，不静默迁移供应商会话。

维护与资助方向见[项目可持续发展](SUSTAINABILITY.md)。
