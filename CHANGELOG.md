# Changelog / 更新日志

[English](#english) · [简体中文](#简体中文)

## English

### v1.4.2 Preview — Unreleased

> Windows x64 preview candidate. The next stable version is still in development and testing. v1.3.1 remains the current stable release.

**New and improved**
- Manual agent handoff: edit source excerpts, choose a target model, copy or save the handoff, and verify it on import.
- Optional built-in DeepSeek Harness wallet connector for supported official CLI installations, with explicit consent.
- Local scheduling workspace, task drafts and read-only execution receipts for offline testing.

**Known limitations**
- Automatic provider execution, cross-agent relay and live wallet access are not yet verified for public use.
- Windows cross-build and synthetic desktop checks completed; native Windows GUI testing and matching source distribution are pending.
- Experimental Colab tools and unfinished desktop-pet fixes are excluded.

Candidate source revision: `033f57681e501361dced0501c20f5850840060a7`. Download not yet available.

### v1.3.1 — Stable

- Added a direct download for the optional HD desktop pet pack in Settings.
- Extract and import local `.opet` files manually. Native Linux pets require X11.

### v1.3.0 — Desktop entry and wallets

- Unified Windows and Linux/X11 pet launcher, with native-pixel rendering where practical and the existing frame rate.
- Console-free Windows background discovery and DSH detection without PATH.
- Separate DeepSeek and Kimi API wallets; manual MiniMax cash tracking.

[Release notes and verification](docs/RELEASE-v1.3.0.md)

### v1.2.0 — Private desktop preview

- Independent transparent Linux/X11 pet window: click to pause or resume, drag to move, middle-click for gestures and right-click to close.
- Windows native floating pets support OPET animation and static PNG/JPEG import.
- Fixed idle repaint after shape changes and separated waiting from explicit resume.
- Native Wayland and desktop dialogue bubbles were not included.

### v1.1.1 — Private localization test

- Language settings persist across desktop restarts and loopback port changes.
- Added Simplified and Traditional Chinese for settings, quota forecasts and reset status.

### v1.1.0 — Private desktop test

- Pets sit by default; optional roaming alternates 20–34 seconds of rest and 2.7–4.7 seconds of walking.
- Both preview buttons play a single gesture; stopping returns to rest. Speech and quota events do not trigger motion.
- Dialogue bubbles avoid overlap and retain speaker pointers; older walking-only packs remain compatible.
- In-app only; no model calls, animated OS overlay or bundled third-party character art.

### v1.0.0 — Desktop preview

- First release under OrbitRun's own version numbering, marked as a prerelease.
- Windows and Linux x64 packages built from one source revision, with checksum verification.
- Agent snapshots, exact-model context handoff and local context export.
- Optional DeepSeek Harness token activity and separately configured wallet balance.
- Local OPET animation preview; Windows retained native static-image import.
- Separated preview and stable downloads while retaining earlier links and history.
- Real provider accounts, native DSH SDK sessions and unlisted operating systems were not certified.

---

## 简体中文

### v1.4.2 预览版（未发布）

> Windows x64 预览候选版。下一正式版仍在开发和测试中，当前稳定版为 v1.3.1。

**新增与改进**
- 改进手动 Agent 任务交接：编辑来源正文、指定目标模型、复制或另存，并在重新导入时核验内容。
- 新增可选的内置 DeepSeek Harness 钱包连接，支持符合条件的官方 CLI，需用户授权。
- 新增本地调度工作区、任务草稿和只读执行回执，用于离线测试。

**已知限制**
- 真实自动执行、跨 Agent 接力和钱包余额读取尚未完成公开使用验收。
- Windows 交叉构建和合成桌面测试已完成，原生 Windows 实机测试及对应源码公开仍待完成。
- 不包含 Colab 临时验收工具及未完成的桌宠修复。

候选源码提交：`033f57681e501361dced0501c20f5850840060a7`。暂未开放下载。

### v1.3.1 正式版

- 设置中新增可选高清桌宠包的直接下载入口。
- 解压后手动导入本机 `.opet` 文件；Linux 原生桌宠需要 X11。

### v1.3.0 桌面入口与钱包

- Windows 与 Linux/X11 统一桌宠启动入口，尽量采用原像素绘制并保留现有帧率。
- Windows 后台探测不弹控制台；DSH 不在 PATH 中也可识别常见安装。
- DeepSeek、Kimi API 钱包独立显示；MiniMax 现金支持手动记录。

[发行说明及测试范围](docs/RELEASE-v1.3.0.md)

### v1.2.0 私人桌面浮窗测试

- Linux/X11 支持独立透明桌宠窗口：单击暂停或继续、拖动移动、中键试动作、右键关闭。
- Windows 原生浮窗支持 OPET 动画及静态 PNG/JPEG 导入。
- 修复轮廓变化后的待机重绘，并区分等待与手动继续。
- 本版不包含原生 Wayland 支持及浮窗对白。

### v1.1.1 私人本地化测试

- 语言设置可跨客户端重启及本地端口变化保留。
- 补齐设置、额度预估和重置状态的简繁中文。

### v1.1.0 私人桌面测试

- 桌宠默认坐姿；开启走动后休息 20–34 秒，再走动 2.7–4.7 秒。
- 两个预览入口均可播放一次专属动作，停止后回到待机；台词和额度事件不触发动画。
- 台词气泡独立避让并保留指向，兼容旧走路素材包。
- 仅应用内运行，不调用模型、不新增系统动画浮窗、不内置第三方同人角色素材。

### v1.0.0 桌面预览版

- OrbitRun 独立版本编号后的首次发行，标记为预发行版。
- Windows 与 Linux x64 同源构建，分别提供安装包及校验。
- Agent 额度摘要、指定模型的上下文交接和本地导出。
- 可选 DeepSeek Harness Token 用量及单独配置的钱包余额。
- 本地 OPET 动画预览；Windows 保留原生浮窗静态图片导入。
- 正式版与预览版独立维护，保留历史版本及下载链接。
- 未认证真实服务商账号、原生 DSH SDK 会话或未列出的系统。

---

Verify release archives with the supplied SHA-256 checksums where available. Build and automated test results do not imply native runtime verification.

请使用发行版提供的 SHA-256 校验值（如有）验证下载。构建和自动测试通过不等同于实机验收通过。
