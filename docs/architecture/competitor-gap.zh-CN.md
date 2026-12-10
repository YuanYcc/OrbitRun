# OrbitRun 调度能力差距矩阵 · V1.4.0-Release

以下是公开仓库固定版本取证。读过源码和测试不等于执行过测试；文档版仓库不能证明运行行为。OrbitRun 一栏说的是本地测试线，不是已经公开的稳定版。没有取用竞品代码、文案或素材。

| 项目及证据 | 可借鉴及成熟度 | OrbitRun 现有能力和差距 | 成本、风险及优先级 | 许可初步判断 |
|---|---|---|---|---|
| [AgentBridge 合同](https://github.com/rodolfonobrega/agentbridge/blob/2a9b15e3cbdfcb560fba9cc3761cb09a51c0f976/CONTRACT.md)、[路由](https://github.com/rodolfonobrega/agentbridge/blob/2a9b15e3cbdfcb560fba9cc3761cb09a51c0f976/src/quota/routing.ts) | 可取消等待、额度查询、Adapter 事件、worktree 均有代码；另有主动额度和故障切换验收源码。 | 有监控注册表及模型路由配置，但没有统一的原生执行回执或可取消的额度等待。 | 中高，优先取 Adapter 契约与取消语义（P0）；不先做 MCP 或统一代理，避免认证、转发与成本范围膨胀。 | MIT；若未来复用具体文件，保留版权许可并复核依赖。 |
| [Agent Scheduler 执行](https://github.com/takurot/agent-scheduler/blob/55eb947779ad9ebe0d10409cd68ed64458f83706/src/subsched/scheduler.py)、[集成测试](https://github.com/takurot/agent-scheduler/blob/55eb947779ad9ebe0d10409cd68ed64458f83706/tests/integration/test_scheduler_phase1.py) | 持久化队列、租约、依赖解除、重启冷却及 Git 隔离有实现和测试；主动容量监控未接通。 | 有实验文件队列与交接工作树，缺少统一任务事务、并发租约和可核实的中断恢复。 | 高，优先拿租约、重启后不重跑思想（P0/P1），不把预估重置当作已恢复。 | MIT，同上。 |
| [Perpetual 额度回退](https://github.com/SakethSripada/Perpetual-VSCode/blob/48461e6fc193774f518881674fb65e63c05ef94c/crates/am-core/src/fallback.rs)、[云交接](https://github.com/SakethSripada/Perpetual-VSCode/blob/48461e6fc193774f518881674fb65e63c05ef94c/crates/am-core/src/cloud_handoff.rs) | 有可用端点回退选择、重置/网络唤醒、静默与保存交接的实现；[复杂度路由](https://github.com/SakethSripada/Perpetual-VSCode/issues/15)、[跨任务感知](https://github.com/SakethSripada/Perpetual-VSCode/issues/18) 仍作为公开需求。 | 有窗口比较和本地导出，缺乏在途预算检查、确认停止、检查点和续跑。 | 高，先做本地周期感知与安全暂停（P0/P1）；云交接另议，不通过轮换账号规避额度。 | MIT，另有 NOTICE；移植前核对每个文件和附加声明。 |
| [AgentSwap 跨端迁移](https://github.com/bojieli/agentswap/blob/8b3bba0c102dc971c5a19479c97486d098829d21/cmd/agentswap/teleport.go)、[迁移测试](https://github.com/bojieli/agentswap/blob/8b3bba0c102dc971c5a19479c97486d098829d21/e2e/teleport_test.go) | 本地会话转换、试运行、归档、按目标 ID 启动有代码及测试；裸 CLI 不自动恢复；隐含状态不可移植。 | 有本地导入/导出、显式目标与过滤，跨 Harness 原生续跑还未验证。 | 高，先把可移植交接格式与现实支持模式分开（P0）；不写未授权的私有会话格式、不做账号轮换。 | MIT，同上。 |
| [Runquay 调度](https://github.com/dibyapp/runquay/blob/a16f35b6dc291469ca57be64ea859feba13f3cb5/orchestration.py)、[测试](https://github.com/dibyapp/runquay/blob/a16f35b6dc291469ca57be64ea859feba13f3cb5/tests/test_orchestration.py) | 有阶段审批、检查点、范围化续跑、有界修复；未核实计费的平台逐次审批，避免默认消费。 | OrbitRun 的规则只授权一次条件接力，尚无完整分阶段审批和失败重试生命周期。 | 中高，先借鉴逐段回执、非默认付费与作用域化审批（P0），交叉审查延后。 | MIT，具体路径与依赖仍需核验。 |
| [Claudexor 额度路由](https://github.com/razzant/claudexor/blob/ebd7b77fe14946363a13786070c5209d7274d7a5/packages/budget/src/router.ts)、[审查分组](https://github.com/razzant/claudexor/blob/ebd7b77fe14946363a13786070c5209d7274d7a5/packages/orchestrator/src/reviewerPanel.ts) | 有账号/模型级额度门槛、未知计费区分、异构审查和续跑输入拼接；[Windows 构建兼容](https://github.com/razzant/claudexor/issues/803) 仍有报告。 | OrbitRun 已分短窗/周窗及钱包，缺少精确模型能力/成本匹配，未做多模型审查。 | 中高，先做确定性预算和拒绝理由（P0）；异构审查 P1。 | MIT，具体路径与依赖仍需核验。 |
| [Agent Relay README](https://github.com/bethvourc/agent--relay/blob/605f9e1811d9a4954b3bda23d41a9168c17b5b6a/README.md)、[变更日志](https://github.com/bethvourc/agent--relay/blob/605f9e1811d9a4954b3bda23d41a9168c17b5b6a/CHANGELOG.md) | 公开仓库主要是文档、Issue 模板和发布信息；能力路由、审批记忆、任务图及 MCP 多列实验/默认关闭，运行实现未验证。 | 已有部分交接内容及试验规则，未验证长期任务会话可持续恢复。 | 低成本借鉴检查点结构，不把文档声明当工程事实（P1/P2）。 | Apache-2.0 只确认到公开文档仓库；不能据此推定分发产品源码可复用。 |

许可只用于划清边界。暂时全用独立实现、不复制任何公开代码；只有逐文件审核通过才讨论复用。当前保留 onWatch 原许可和声明。GNU 许可正文及组合条件见 [GPLv3](https://www.gnu.org/licenses/gpl-3.0.html) 和 [AGPLv3](https://www.gnu.org/licenses/agpl-3.0.html)，不以仓库徽章替代文件审计。

## 实际开发任务

- **P0-01 候选评估。** 现有采样在精确目标账号/模型的作用域内校验；所有适用窗口及预算均过才给可候选。可解释拒绝原因；不关系统服务或调用供应商。
- **P0-02 任务持久状态。** 先保护首次领取、有效范围、停止与检查点；启动前持久化唯一运行身份，恢复时核对 Adapter 回执。不能确认是否已执行就停在待核查，不重复运行。
- **P0-03 两端接续。** 只接官方公开支持的执行方式。用两个授权目标，明确「原生续跑」「给新会话送摘要」「仅导出」三种。原生不支持时不得宣称已续跑。
- **P0-04 可用 GUI／真实闭环。** 决策原因、额度窗口、运行状态、切换历史、取消与审批。以两种平台的实测、模拟测试及 Windows/Linux 分开验收。无授权或预算只能列出阻塞。
- **P1/P2。** 依赖、并发、隔离和交叉审查通过 P0 后再扩展；个人 AI、远程控制、MCP、邮件均不进 P0。

## 公开 Issues 取证

- AgentBridge、Runquay、AgentSwap、Agent Relay 查询时未发现公开 Issues 条目，不推定没有缺陷。AgentBridge 的 Gemini OAuth 主动额度是 fixture 验证，AGY 部分读数是额度池而非精确模型。
- Agent Scheduler 的公开报告包括 [规划失败缺诊断](https://github.com/takurot/agent-scheduler/issues/553)、[路径隔离](https://github.com/takurot/agent-scheduler/issues/555)、[macOS 取消状态](https://github.com/takurot/agent-scheduler/issues/556)。把失败原样保留、工作树边界以及终止后状态纳入 OrbitRun 测试。
- Perpetual 另有 [Cursor 扩展支持请求](https://github.com/SakethSripada/Perpetual-VSCode/issues/17)。Claudexor 另有 [Codex 回退设置](https://github.com/razzant/claudexor/issues/806) 与 [大清单解析开销](https://github.com/razzant/claudexor/issues/815) 的公开报告。

P0-01 已开始独立实现于 `internal/dispatchplan`，现阶段只给建议和理由，不启动任务，不改变用户的现有调度选项。当前云环境找到 Codex CLI，未找到可直接运行的第二个原生 CLI，未调用平台 API 且无真实双端调用证据；后续真实闭环须另验。

## 后续验收条目

- **P1 UX-01：交接说明按操作区分。** 中文界面分别明确「本地预览与复制」及「确认后发送到所选平台和模型」，不做页面级「不会发送／不会保存」的笼统承诺；对照产品实际行为验证各语言、窄窗及空状态。
- **P1 UX-02：液态玻璃落实到材质。** 在同一背景上对照开启和关闭截图，验收面板、导航和控件的半透明层、边缘高光与文字对比度；低性能或不支持模糊时采用可读的轻量材质。分别验证 Linux 和 Windows 客户端，不以背景色变化通过验收。
- **P1 UX-03：API 接入页。** 检查页面标题、服务商下拉和用量空状态的中文覆盖，区分任务额度预测和 API 用量统计，不把两者混在同一块。
