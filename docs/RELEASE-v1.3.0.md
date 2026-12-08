# OrbitRun v1.3.0 · 桌面测试版 / Desktop prerelease

## 新功能和修复

- **统一入口：设置 → 桌宠 → 打开桌面桌宠。** Windows 和 Linux X11 都从这里选择本机 .opet，再打开独立透明浮窗。应用内预览单独标识；Windows 保留 Alt+Space 快捷入口。
- **桌宠绘制。** 空间允许时使用素材原像素，不再依赖系统拉伸；Windows 申请逐屏 DPI 感知。源图没有用插值冒充新增细节；帧率仍在约 30 FPS 以内。暂停、手动继续和待机后自动走动沿用已验证的原生行为。
- **Windows 设置页不再为 Antigravity 后台检测打开 PowerShell 控制台。** 保留原有探测逻辑，只改变子进程的窗口行为。
- **DSH 不再只检测 PATH。** 识别 DSH_HOME、用户 .dsh 和 Windows 官方桌面版元数据。检测不打开凭据或会话。需主动开启本地会话统计，汇总 Token 不代表钱包或订阅剩余额度。
- **API 钱包分开显示。** 可读取已配置的官方 DeepSeek 和 Kimi API 钱包，分别列现金、可用余额和赠额。Kimi 国内、国际站独立；切换时必须输入对应站点的 Key。缺失或无效的 Kimi 钱包响应不再当成零余额。API Key 对应账户未必是当前 DSH 登录的账户。
- **MiniMax 现金可手动记录。** 没有核实官方公开实时查询接口，手动数值与 Token Plan 单独显示，并标记来源和时间。
- 客户端公开包不附带第三方同人立绘。桌面浮窗还不支持对白或额度气泡，原生 Wayland 也暂不支持。

## 验证、下载与范围

- Linux x64：在隔离的 X11 图形会话验证独立浮窗、暂停／恢复、自然休息后续走、拖动和手势复位。需要 GTK3 与 WebKitGTK 4.1。
- Windows x64：交叉构建、平台及逻辑检查，不宣称实际 Windows 窗口和多屏通过验收。需要 WebView2 Runtime。
- API 接入用本地测试数据验收，未动用个人钱包、也不自动充值。下载后按平台解压使用，SHA-256 校验文件随附。
- OrbitRun 独立维护，感谢 [onWatch 原作者与贡献者](https://github.com/onllm-dev/onwatch)。

**English:** A unified desktop pet launcher, native-pixel drawing where possible, hidden Windows discovery consoles, DSH detection without PATH, and distinct DeepSeek/Kimi API wallets. MiniMax cash is a manual record, not live. Native Wayland is unsupported, and Windows GUI acceptance remains pending.
