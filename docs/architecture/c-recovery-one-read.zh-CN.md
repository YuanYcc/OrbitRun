# C：断连后只核对原 Codex 轮次一次（受控宿主操作卡）

**普通发行版目前不能做供应商侧实测。** 桌面默认的 `codexprobe.Registry` 只能观察元数据；它不实现真实的 `dispatchapp.CodexCodingHost`。安装/登录 Codex、设置 CLI 路径、拿到 Colab 本地模型的 run ID，均不解锁此入口。下列步骤给有原生任务和受信宿主的验收人员；没有前置证据就停，不要创建替代任务。

**准备。** 必须有同一 Linux 宿主、原任务的持久账本、专用 Codex 登录、固定 CLI 身份、同一账户/模型和仍被原 run 持有的物理 Git 工作区。宿主须重新验证该范围的只读权限；不需要发起新模型轮次的权限。断连前应已另存原任务 ID 和原 run ID（各 32 位小写十六进制），且原 thread 和 session 已落库，原 turn 提交栅栏已落库。丢 turn ACK 允许本地没有 turn ID；丢的是 thread ACK、原线程身份不明，不能用“最近一条”补。

**仅一次。** 在桌面任务调度台选择原任务并核对原 run，点“只读核对原轮次”。仅对已记录原线程、尚待核实的记录显示该按钮；同一标签页同一 run 只发送一次，不自动重试。界面的“刷新本机记录”仍是 GET，并不发送这次请求。下列是已认证、本机回环、与桌面同源的等效请求。不要把登录 cookie、桌面票据或账户资料拷贝到聊天或脚本。

```http
POST /api/v1/dispatch
Content-Type: application/json
X-Requested-With: OrbitRun-Dispatch
Origin: http://127.0.0.1:<当前桌面端口>

{"action":"codex-coding-read-owned","id":"<断连前保存的原任务ID>","nativeRun":"<断连前保存的原runID>","reviewed":true}
```

有自定义基路径时在 URL 前加该桌面的基路径。不要填 native thread/turn、模型、提示或任何路径。该入口不取“最新一次”，不接受客户端提供回执；校验原 task/run 后，若已有已核终态只返回本地记录，否则最多读一次原 `thread/read(includeTurns=true)`。没有 `thread/start`、`thread/resume`、`turn/start`、`turn/interrupt`、重排或改用其他账号。

**只看原 ID 对应的结果，不自动重试。**

| 结果 | 可以说明什么 |
| --- | --- |
| 原 task/run、session/thread 以及唯一匹配原消息的 turn；阶段 `tracking`、无终态 | 原轮身份在该观察时刻可核对。不证明现在仍在运行、已停止或已完成。 |
| `terminalIdentityVerified: true`、`terminalSource: thread/read` | 该原轮终态来自匹配的只读复核；若本来已有终态，本次仅返回缓存，不算新的真机读回。原轮结束不等于代码验收通过。 |
| 400 缺/错 ID 格式；409 `original_native_run_mismatch_do_not_retry` | 原关联未核准；不会打开供应商进程。不要用新 run 替代旧 run。 |
| 404 无原任务；409 宿主未授权/证据不确定；其他错误 | 停在未证实。保留原账本，不重发，不手填“已完成”。 |

C 的真实通过凭据应来自**早已获准的原任务**：脱敏记录断连前后的同一 task/run/session/thread/turn、原提交恰好一次，以及这一次只读观测的结果。不要为了补 C 凭据故意在用户任务中断网、重跑，或启动任何真实模型。本代码与离线差异测试不计入该真机验收。
