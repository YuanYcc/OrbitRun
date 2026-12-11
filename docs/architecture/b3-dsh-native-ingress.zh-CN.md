# B3 目标接收：DeepSeek Harness 的原生证据（不是发送器）

**状态：只读适配器已实现；真实提供商、跨 Agent 接力、Windows 都未验收。** 基线 `aa619f0` 存的是 B2 源侧中断和实体树检查接缝；`8729bb1` 是 B3 通用只读验收。本提交不修改这两处状态机、A、UI、配额或派发逻辑。不提供下载模型、设置令牌或向 B 发送的命令。

## 按原始 TXT 判定

场景 B 要求 A 在真实或**标明为模拟**的阈值下安全停在中段，OrbitRun 保存实际工作并交给另一个 Agent，最后核验原文件、原测试、不重复执行和未丢工作。不可用编译、夹具或协议测试替代。B1 初始合成仓为 `1a6e4ac70d921d85a6f678d0ad02a71eb2430b53`（`elapsed.mjs`；恢复仓库/编辑范围/任务说明和真实 Agent 的执行是两回事）。B2 目前要求同一 Codex 的原任务、账户/模型、thread/session/turn 终态为 interrupted，且 OS 能证实源树与全部后继写手仍被同一代栅栏冻结。原生 interrupt ACK、进程退出、截图都不能代替该条件。

| 核对点 | 能用的原生事实 | 限制 |
| --- | --- | --- |
| Codex 源停 | 有持久 turn ID；`turn/interrupt` 仅请求中断，`turn/completed` 或原 thread 历史能核到具体回合及 interrupted。0.172.0-alpha.2 官方 schema 的 `turn/start.clientUserMessageId` 和持久 `userMessage.clientId/content` 可核自有原始输入。仓库 `dispatchapp/coding_wire.go` 已有单次发送栅栏与只读重查。 | clientId 没有已核实的服务端幂等承诺。原生停止不证明后继 OS 写手冻结、工作树可交。现版规定两端平台不同，且 B2 只认 Codex，Codex→Codex 不能作为本版 B3。 |
| DSH 目标 | 官方 `session/prompt` 返回服务端生成的普通用户 `messageId`。绑定到完整专用 root 收件记录中的 `agent/inbox/spliced.inserted[].id` 与同一个进入模型表面的 `user/message.id/source.kind/content`。同一会话原生 `turn/start`→`turn/end` 有真实数值 turn；目标产出的 `assistant/message.data.message.source` 有实际 provider/model。 | enqueue 回包不是 turn ID，也不是模型结果。`session/wait {}` 不是单条消息的精确回执；不能用“上一条助手回复”代替。RPC id 只关联请求和响应，不让服务器幂等。SDK 不证明实际付款账户、硬预算、磁盘写隔离。 |
| 掉线与重复 | 原消息 nonce、原 session、实际 server message、turn、输入 SHA、目标授权和预留作用域分开绑定。 | ACK 丢失、未收到完整序列、额外投递/重排、重复原生接收、崩溃前未封存：**未知，绝不重发**。不查询“最近会话”，不扫用户的 DSH 或 Codex 账户目录。 |

官方固定版：[Codex app-server 0.172.0-alpha.2](https://github.com/openai/codex/tree/rust-v0.172.0-alpha.2/codex-rs/app-server-protocol)；DSH [发布与确切提交](https://github.com/deepseek-ai/deepseek-harness/commit/da0d9842537f4ce472691d53ad9467eaa5a0b0a8)（`dsh-v0.2.3-alpha.4`）、[实际 SDK 请求及通知](https://github.com/deepseek-ai/deepseek-harness/blob/da0d9842537f4ce472691d53ad9467eaa5a0b0a8/packages/sdk/protocol/src/types.ts)、[真实 SDK server 普通用户消息创建/回包、等待和转发](https://github.com/deepseek-ai/deepseek-harness/blob/da0d9842537f4ce472691d53ad9467eaa5a0b0a8/packages/sdk/server/src/server.ts)、[按 inbox ID 确认和等待的 SDK 客户端](https://github.com/deepseek-ai/deepseek-harness/blob/da0d9842537f4ce472691d53ad9467eaa5a0b0a8/packages/sdk/client/src/api.ts)、[DSH 顺序、回合和事件类型](https://github.com/deepseek-ai/deepseek-harness/blob/da0d9842537f4ce472691d53ad9467eaa5a0b0a8/packages/core/session/src/types.ts)、[实际 inbox splice 类型](https://github.com/deepseek-ai/deepseek-harness/blob/da0d9842537f4ce472691d53ad9467eaa5a0b0a8/packages/core/agent/src/types.ts)、[stdio JSON-RPC 字符串请求 ID](https://github.com/deepseek-ai/deepseek-harness/blob/da0d9842537f4ce472691d53ad9467eaa5a0b0a8/packages/sdk/protocol/src/transport.ts)。

## 已接好的读取路径

1. `internal/dshingress/project.mjs` 从已解码且独占的原始双向 SDK 连接逐帧选字段；投影以前核对本次原 session。可读取已审普通用户单文本，但不读取 assistant.content、隐藏推理、模型原始流、工具命令/输出或别的 session。遇到不支持帧要毒化这次观测，不能把它过滤掉继续报绿。绝不能从文件上传、用户粘贴、浏览器 JSON 或现有个人会话构造证据。
2. `internal/dshingress.Read` 是**被动**观测，每一帧都必须来自同一个已注册、无其他入口、空白 root 的原始连接。单次请求使用唯一字符串 RPC id；等待和结束使用约定的独立 id。严格核入队、入模、来源、全部连续 seq、实际输出模型、completed 终态、原等待/结束回包并由原宿主确认运输管道结束。序列含重试、子会话、不同模型、未知插件事件等均保守拒绝。8 MiB/4,096 帧限制，超限只报未知。不可将高阶 SDK 的聚合 run 返回值冒充全程。每条普通请求只支持**一个明确的文本 block**；外部可使用经审查的 JSON/Markdown/纯文本表示，不在此层猜格式。
3. `continuation.Service.SealB3DSHOriginal` 只写**不可覆盖的最小 SHA 回执**。原始 DSH 运行必须已由独立 owner 在同一受信账本中完成注册、有效同意、原子租约和真实原生 ACK；该方法不创建以上任何一项。受信 owner 的原生 ACK 证据须绑定 client id **和** DSH 返回的 server message id、进入的回合、session、审查输入与本次作用域，与接收方观测交叉核对。数据库中没有原印证据的原始安装不会因调用检查而获得许可或新表。
4. `svc.B3DSHLocalReader()` 已实现冻结的 `B3LocalReceiptReader`，从**私有账本**只读原封存 SHA，不再接触提供商；桌面端原有 `b-receipt-check` 现在按受信账本中的 `Target.Platform=="deepseek-harness"` 直接选用它，不依赖安装任何发送器。通过 `CheckB3Receipt(id, reader)` 仍需两次检查有效同意/原动作，成功语义仅是 `oneNativeAcceptance=true, maySend=false, taskPassed=false`。读数据库时重新比对原始 ACK、接收事实和封存摘要。没有生产 resolver 对其开放发送或注册。
5. 新增 Go 用例用临时 SQLite、合成 SDK 原生格式帧（行序/ID 检查及重复、丢失、替换、撤权、隐私负例）；Node 用抛错 getter 验证禁读字段根本没被访问。无真实模型或账户。运行下面两项**新**验收即可，无须重跑 A/B1/B2。

    go test -race -count=1 -run '^(TestDSHOriginalNativeReceiveProjection|TestB3DSHOriginalAdapter)$' ./internal/dshingress ./internal/continuation
    node --test internal/dshingress/project.test.mjs

**单发末端已实现但未对外开放：** `writeNewDSHPrompt` 只在原生宿主持有已授权、独占的实体工作树和已登记专用 DSH 管道期间，原子消费全新的 B3 intent，并写入一帧官方 `session/prompt`。已有 intent、失去 ACK 或提交结果不明均不重发，写成功不等于接收。下一步只接**真实源停写后转移租约的专用 DSH 宿主**：它须在同一事务核实新的可执行自动授权、硬预算、账户、模型与进程身份；现版没有这个宿主，不把只读批准或 SQLite 中的摘要当作 OS 证明。

## 缺失的最短生产接线（不是现成权限）

- **先补真正的源/工作树 owner**：从实际 Codex 单次原始运行确认 interrupted；OS 保持整棵源写手/外部写入通道封锁，读取实树并与主体绑定，再原子改派物理工作树独占租约。证明不了就不让目标接触仓库。
- **只补专用 DSH 接收 owner，不放开全局 `Choice.valid`**：目前只认 Codex/Claude；DSH 已装、钱包余额或一次性聊天桥（禁写且用另一目录）都不是编码接收器。用受信可核二进制、隔离且无其他输入的原 SDK 会话、精确 provider/account/model、可强制的预算、撤权/过期和单独的自动 API 同意。确立原工作树、受限工具、只允许授权目的地，默认关闭。真实远端没有硬预算时仍不运行；不取个人订阅凭据。DSH 版本变化不得默默降级或接受未知事件。
- **权威宿主的事务顺序**：先以独占发送权原子写原 intent/fence（一次 CAS，后续只查）和入站观测预留，绑定 `B3DSHAdmission.Commitment()`，再由该 owner **最多写一次**原始 `session/prompt`。发送前后崩溃或 ACK 不明都不重放。宿主独立记录真正的 post-ACK（包含由同一消息进入的原生 turn）、原 native task/result 和预算/实体证明；被动观察器确认同一交接后才调用 `SealB3DSHOriginal`。不允许用这份报告的示例/夹具填表。桌面只读接线不应允许上传或手工录入外部证明。
- **最后做一次隔离真实接力**：先认定两个独立 Agent，再由用户批准合成仓；A 中段脚本应是实际 A 的工作；B 自己保留/完成代码、宿主运行原始 5 项测试并比较树与修改范围。只参加进程或原生接收不是编程完成。Windows/Linux 各自验收，真实/模拟额度阈值分别标记。

## AI 建议与自动发送之间的本地闸门

建议只提供同一已评审路线、源运行与目标的短期推荐，不能携带权限或用量。
本机可信宿主须在持有工作区及专用管道时交回当前源停止事实和目标额度证据。
写入前独立核验：原规则是否匹配、源是否确知停写、目标是否与已评审路线相同，
目标额度/保留量是否满足，且有针对原源/目标运行的单独未撤销自动接管授权。
任何缺失、陈旧、预计付费或不匹配都会留下不发送的结果；一旦写入持久发送栅栏，
即使实际写入失败或结果未知也不自动补发。核验及管道写入受额度重置和证据时效约束。
这条闸门已接入专用 DSH 发送边界，但发行版仍没有满足合同的真实原生持有者，也不会从网页签发执行许可。
