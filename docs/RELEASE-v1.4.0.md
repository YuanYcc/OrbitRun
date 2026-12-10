# OrbitRun v1.4.0

<!-- Release draft. Add final changes, verified platform scope and download details only after acceptance. -->

## 交接范围 / Handoff scope

本版按**人工交接**验收：在本地预览所选来源，编辑、删减后标注接收平台与确切模型，复制或导出 Markdown，由本人在目标应用粘贴。可导回核对内容和 SHA-256；这不是接收模型的回执。不会自动派发到另一个订阅账号，也不导入隐藏会话、代登录或读取凭据。可选的、另行确认的已配置 API 调用与此路径无关。自动跨 Agent 接力留待后续，Windows/Linux 实测与交叉构建须分别列明。

This release scopes cross-agent handoff to owner-reviewed, user-mediated copy/export. Re-import verifies document integrity, not delivery, authorship, or a provider response. Automatic subscription relay is not part of this release.

## 主要更新 / Highlights

- 手动交接：在 OrbitRun 本地审阅、删改交接文本，标注目标模型，再复制或另存。由你在目标客户端使用，不会自动上传正文。跨 Agent 自动接力另行开发。
- 本地任务编组：保存任务优先级和依赖，刷新或重开仍可查看。没有可信工作区或账号绑定时，不会开始执行。
- 界面：API 用量和任务额度估算分开；补齐已有语言界面；液态玻璃作用于导航、面板与控件。
- 桌宠：修复原生气泡、拖拽后继续响应和专属动作播放。公开客户端不附带第三方角色素材。

The desktop update adds reviewed manual handoff, local task dependencies and priority, clearer quota and API pages, and fixes for desktop pet interaction. Automatic cross-agent relay is outside this release.

## 致谢 / Acknowledgments

感谢 [onWatch](https://github.com/onllm-dev/onwatch) 的原作者和贡献者为 OrbitRun 打下基础。OrbitRun 独立维护，保留上游版权与许可证声明。

感谢以下七个项目的维护者和贡献者。你们公开的设计、实现或文档，为 v1.4.0 的调度重设计提供了参考：

- [AgentBridge](https://github.com/rodolfonobrega/agentbridge) · `@rodolfonobrega`
- [Agent Scheduler](https://github.com/takurot/agent-scheduler) · `@takurot`
- [Perpetual](https://github.com/SakethSripada/Perpetual-VSCode) · `@SakethSripada`
- [AgentSwap](https://github.com/bojieli/agentswap) · `@bojieli`
- [Runquay](https://github.com/dibyapp/runquay) · `@dibyapp`
- [Claudexor](https://github.com/razzant/claudexor) · `@razzant`
- [Agent Relay](https://github.com/bethvourc/agent--relay) · `@bethvourc`

这是设计参考致谢。相关改动由 OrbitRun 独立实现，不代表上述作者参与了 OrbitRun 的代码贡献，也不代表项目之间存在官方合作。

Thanks to the original [onWatch](https://github.com/onllm-dev/onwatch) authors and contributors, and to the maintainers and contributors of the seven projects listed above whose public work informed this redesign. Their projects are independent of OrbitRun.
