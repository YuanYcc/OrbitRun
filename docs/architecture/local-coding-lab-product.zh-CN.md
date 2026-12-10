# OrbitRun 本地编码试验入口（Linux x64）

命令 `onwatch local-coding-lab` 和轻量伴随程序 `orbitrun-local-agent` 进入同一实现。它们不会打开普通产品、Windows 或 Codex 账户的执行权限。没有桌面按钮。

1. `plan --case elapsed-union-v1 --model Qwen/Qwen3.5-4B --revision 851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a`：创建独立任务，返回 `taskID` 和 `scopeSHA256`；不读模型、不启 GPU。
2. `status --task <taskID>`：只读检查任务记录。明确确认免费 T4、未挂载 Drive 后，`run --task <taskID> --scope <scopeSHA256> --confirm one-local-free-t4-fixture` 才会尝试执行。不要为看进度重复提交。
3. 成功或失败都再次运行 `status`。它区分“只保留任务”“已返回本地模型应答”“没有可验证的终态”和“合成仓检查通过”。私有任务记录位于本机临时盘；同一 VM 上不重复派发，不能抵抗机器重置、整盘回滚或本机用户有意伪造全部审计资料。没有可验证的确认就不能宣称原生停止或成功。
4. 真运行要求同一 Colab Linux x64 / T4、预装系统 Go ≥1.22、Git、支持 Qwen3.5 的 Transformers/PyTorch CUDA、Accelerate、Safetensors 和完整的已核验 HF 快照。不自动安装依赖、不下载权重、不调用付费 API、不开放端口、不会挂载 Drive。无法证明环境就拒绝。
5. 模型仅能为固定合成基线提供有界 JSON 指令，不能运行自己的脚本。产品记录同一任务/轮次/输入范围；按该范围核对真实模型身份、CUDA 放置、token、唯一变更、原始红测与实际 Go 绿测、独立 219 项判据及 Git 差异。只有本地模型应答与仓库工程证据都可验证才为 `local-synthetic-case-passed-not-codex`。没有任何预置答案。本命令不提供原生 Codex session/turn、跨 Agent 接力、桌面按钮或通用 A–E 验收。

官方身份：[Qwen 固定模型版本](https://huggingface.co/Qwen/Qwen3.5-4B/tree/851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a)；使用者此前已下载的 `/content/orbitrun-qwen-hf` 文件逐项校验。本轮只验证新增产品绑定与 CLI 守卫，未开展真实产品模型调用。
