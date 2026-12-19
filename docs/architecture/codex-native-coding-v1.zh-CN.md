# Codex 原生编码执行与恢复：试验路线，不是正式版验收

基线：V1.4.2 Preview DSH，`5a3851e261df2f6ee31c43b4e915765690bc4804`。只实现一个 fresh Codex coding turn，不宣称真实付费账号已运行、模型执行结果已验收、自动跨 Agent 接力已完成或已支持 Windows 原生执行。

## 实现与证据

| 环节 | 此次证据 | 不代表什么 |
|---|---|---|
| 官方入口 | Linux 已安装的官方 CLI 在空 HOME 下返回 `0.172.0-alpha.2`；本机该版本生成的 v2 schema 对照了 thread/start、turn/start、turn/interrupt、turn/completed、thread/read。未启动真实供应商 app-server。 | 不是登录/授权/模型运行，也不证明不同版本兼容。 |
| 真桌面本地入口 | 原有桌面 ticket、本地 Origin 和 CSRF 检查后，新的 coding 决策与旧 read-only 授权完全分开。OTP/密钥/可执行文件路径/额度不能由网页提供。默认生产 resolver **拒绝**新增运行；Linux 真实环回 HTTP 测试检查无 reservation。 | 没有放出“已可编码”的 UI 或通用自动开关。 |
| 整条运行链 | 独立 Linux 临时仓、实际 SQLite、实际独立 OS 子进程写入专用标记文件；真实处理 PID、标准流与本地退出码；供应商侧是明确的协议替身。只记完成事项数及 ID，不落用户提示、模型正文或 stderr。 | 该文件是替身写的；不是模型编码，不是用户 A 验收仓，不计 A 或 C 的真实供应商通过。 |
| 断线与中断 | 真杀死承载调度服务的辅助进程，再开服务，读取已知 thread。覆盖首个 thread/turn ACK 丢失、原生终态早于 ACK、ACK 后退出、读回不相关输入/工作目录改绑，以及只应收到一次 turn/start。 | native interrupted 是原生轮次结束标签；不证明远端账单结清、所有派生进程已停或工程测试通过。 |
| 平台 | Linux 的进程行为和真实本地 TCP 有自动测试。Windows 明确禁用新增执行。 | 交叉编译不是 Windows 机器实测。 |

## 不重发、不扩大授权

1. 单次授权固定任务 ID、输入摘要、精确账户/模型/推理强度、物理工作树和零额外费用范围。沿用现有账户/工作树租约，在同一事务内写下唯一 run 和随机 clientUserMessageId。本地可信宿主须能出具有效、具体的账户/模型、安装二进制、文件/进程隔离、禁止扣费回退和剩余额度保留证据；生产没有这样的 Codex resolver。缺项先拒绝，**不是提供一个布尔开关就能解锁**。观察已经存在的同一轮不需要再次授予消费权，但仍核实原账号/隔离边界/二进制及原物理租约。
2. 仅接受固定 Linux 原生可执行文件、已批准 SHA-256、受控环境、绝对目录和 `app-server --listen stdio://`。复制和校验同一个已打开文件，实际启动校验过的私有副本，不重新按原路径执行；不依赖 shell wrapper。CLI 自身如需未验证的旁置组件，该安装不能用。额外可写根、系统临时目录写入、网络执行或自动批准均不接受。CLI 的 cwd 及 workspace-write **不是读取边界**，因此还必须有宿主隔离证据。
3. 确认 fresh thread 返回的账户所选提供商、模型/推理配置、cwd 与沙箱，再在发首段模型输入**之前**落不可重发栅栏（`turn-requested`）。跟踪同一原生 session、thread、turn 和时间。显式路由/身份变更冻结，不自动改模型。官方 thread.model / reasoningEffort 是配置，不是逐轮实际后端遥测，不能冒充“已验证由某模型推理”。
4. 用户停止先尝试赢得提交前的数据库竞争：若赢，记录 `no-turn-submitted`、释放原工作树并要求新的额度观测；可能有空 native thread，但没有发送模型 turn。若已跨栏，记录停止请求，只能对已知那一轮发一次 `turn/interrupt`。`{}`、无输出、kill 或超时一概不当原生停止。看到那一轮结构化终态才记 completed/failed/interrupted；即使是 completed，外层仍在 **verifying**。失败/中断可能留有部分文件，不凭空建 checkpoint，不自动解锁工作树。
5. 断线后无自动重发。对显式只读复核，最多 `thread/read(includeTurns:true)`，不发 resume/start，不取“最近一个”。丢 turn ACK 时只接受同一原 thread/session 上唯一一轮，并须有原 clientUserMessageId 与单条实际输入文本摘要双匹配。缺失/冲突/截断/更换账户、二进制、同路径换了物理仓均冻结。原生终态已入库，再查只回本地。证据来自 native notification 还是后来只读恢复分开记。普通本地 peer 退出码只按真实 wait 记录，签名/额度/费用不可从退出码推断。
6. 这不是透明暂停 CPU/模型、更不是保存进程内存或在另一供应商恢复同一个 hidden state。对已经提交但失去权威回执的轮次，不能安全证明时只能保留租约人工核实。本轮没有自动用真实账号测试，也未运行工作仓中的任意测试命令。用独立、授权的固定测试和工作树证据完成工程验收仍是下一道关。

## 可复测范围与上线门槛

- `go test -race ./internal/dispatchapp -run '^TestCoding' -count=1 -v`。测试使用 Go 测试二进制充当独立的 **synthetic** native peer，不读取真实账户、不访问网络；不是在用户仓中伪造通过。
- `go test -race ./internal/web -run '^TestNativeDispatchDesktopEntry$' -count=1`。从真实桌面登录和 TCP 请求验证明确拒绝旧授权、未绑定运行；该用例中已有的不同只读替身不算 coding 真运行。
- 当前没有真实供应商预算保障、单轮实际执行模型证明、完整的上游本机沙箱证明、付费/API 实跑、真实 Windows 进程/受限令牌测试或真人点击验收。托管真实授权必须独立证明这些性质，不能把替身证据移作产品资质。
- 上限依据：[OpenAI API 项目与额度](https://help.openai.com/en/articles/9186755-managing-projects-in-the-api-platform)说明，即便配置可用的组织/项目/密钥硬限制，执行也可能延迟；不能当成本轮严格零费/精确金额封顶。[ChatGPT 使用 credits](https://help.openai.com/en/articles/12642688-using-credits-for-flexible-usage-in-chatgpt-personal-plans)说明，订阅包含量与 credits 不相同，耗尽后可能使用已有 credits，自动充值亦有独立设置。额度百分比、关闭自动充值、预算告警、用户设置的本地计时器均不是上游绝不额外扣费证明。
- 协议：[Codex App Server](https://developers.openai.com/codex/app-server/)、[Codex non-interactive](https://developers.openai.com/codex/noninteractive/)。这条可交互路线与已有仅用 exec JSONL 的只读模型轮次不同。2026-12-09 的本机 schema 校准不保证其他 CLI 版本；上游契约变化宁可无法确认，不偷偷降级。
