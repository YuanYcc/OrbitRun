# OrbitRun 审阅候选 RC1
- 功能：原生 Windows WebView2 窗口、Agent 额度、DSH 本地 Token 用量、可选 DSH 账户余额桥、精确模型交接、Markdown/JSON 导出、外观和本机自选静态桌宠。
- 不属于本版：桌宠自动走动、实验性任务自动派发。模型 API 凭据由用户自己配置；不复用网页账号、不替用户购买服务。
- 桌面窗口使用回环地址。本机图片不会进入模型请求。跨平台交接会在明确确认后发送选中对话，可能产生 API 消耗。
- DSH 的本地 Token 用量与账户余额分开；未接入时显示未知，不把余额换算成订阅百分比。
- 构建需要 Windows x64 或 Linux x64，以及对应源码上的 Go 工具链；Windows 桌面需要 WebView2 Runtime。
- 不承诺审核结果。未签名的 Windows 本地测试包不应绕过企业设备策略。Windows 真机、真实供应商账户、原生 DSH SDK 尚待发布者验收。
