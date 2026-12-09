# Changelog / 更新日志

Changes to released builds are recorded here. Stable versions and release candidates are labeled separately; priority issues and verification gaps belong in each release entry.

## Unreleased / 未发布

### v1.4.2 Preview — Windows candidate / Windows 预览候选版

Not yet published. Candidate source revision: `033f57681e501361dced0501c20f5850840060a7`. / 尚未公开发行，候选源码提交如上。v1.3.1 remains the stable release. / v1.3.1 仍为稳定版。

- Improved manual handoff: review and edit a source excerpt, specify a target model, copy or save the handoff, and verify its content on re-import. / 改进手动模型交接：审阅和编辑来源正文、指定目标模型、复制或另存，并在重新导入时核验内容。
- Added an optional built-in DeepSeek Harness wallet connector for supported official CLI installations, with explicit consent. Live account balance access is not yet verified. / 新增可选的内置 DSH 钱包连接入口，适用于受支持的官方 CLI，须明确授权；真实账户余额读取尚未验收。
- Added local scheduling workspace, drafts and read-only receipts for offline testing. Automatic provider execution and cross-agent relay are not enabled for public use. / 新增本地调度工作区、草稿与只读回执，供离线验证；真实自动执行与跨 Agent 接力尚未开放。
- Windows x64 candidate was cross-built and checked with synthetic desktop scenarios; native Windows WebView2 testing and matching public source distribution remain pending. / Windows x64 候选包已交叉构建并进行合成桌面用例检查；原生 Windows WebView2 实机验收及对应源码公开仍待完成。
- Experimental Colab tools and unfinished desktop-pet fixes are not part of this candidate. / 本候选版不包含 Colab 临时验收工具及尚未完成的桌宠动作修复。

## v1.3.1 - Optional desktop pets / 桌宠独立下载

- Settings → Desktop pets includes a direct ZIP download link for the optional HD pack. / 设置 → 桌宠可直接下载高清桌宠 ZIP，不会自动安装。
- Import a local `.opet` after extracting the archive. Native Linux pets still require X11. / 解压后导入本机 `.opet`，Linux 原生桌宠仍需 X11。

## v1.3.0 — Native desktop entry and wallets / 桌面入口与钱包

- Windows 和 Linux/X11 使用同一桌宠入口，默认尽量按素材原像素绘制；保持现有帧率。 / Unified native pet launcher and native-pixel rendering where practical.
- Windows 后台探测不弹 PowerShell；DSH 不在 PATH 中也可识别常见安装。 / Console-free Windows discovery and DSH detection without PATH.
- DeepSeek 与 Kimi API 钱包独立显示；MiniMax 现金可手动记录。 / Separate API wallets and explicitly manual MiniMax cash.
- 测试范围、下载及已知限制见 [v1.3.0 说明](docs/RELEASE-v1.3.0.md)。

## v1.2.0 — Private native desktop pet preview / 私人桌面浮窗测试

- Linux/X11 can open a pet as a genuine independent, transparent desktop window. Click to pause and resume, drag to move, middle-click for actions, right-click to close. / Linux/X11 可打开独立透明桌宠，单击暂停或继续、拖动移动、中键试手势、右键关闭。
- The Windows native layered window now accepts OPET and plays authored animation; PNG and JPEG still import as static art. / Windows 原生浮窗可导入 OPET 播放原动画，仍可导入静态 PNG 或 JPEG。
- Fixed idle repaint after a shape change and separated waiting from explicit resume. / 修复轮廓变化后待机帧少画的问题，手动继续不再等待下一轮。
- Native Wayland and native dialogue bubbles are not included in this preview. / 原生 Wayland 和浮窗对白本版不含。

## v1.1.1 — Private localization test / 私人本地化测试

- Settings can switch language directly. Desktop language is saved with the local profile and survives a new loopback port. / 设置页可直接切换语言，桌面客户端重启后保留选择。
- Added Simplified and Traditional Chinese for settings copy, quota forecasts and reset status. / 补齐设置页主要说明、额度判断、重置时间的简繁中文，保留服务商和模型名称。

## v1.1.0 — Private desktop test / 私人桌面测试

- Pets sit by default; optional roam schedules 20–34 seconds of rest followed by 2.7–4.7 seconds of walking. / 内置桌宠默认坐姿；开启走动后休息 20–34 秒，再走 2.7–4.7 秒。
- Both preview buttons play one gesture. Stopping returns to a steady rest; speech and quota do not start motion. / 两个预览入口都有一次性专属动作，停止后回到安静状态；台词和额度不触发动画。
- Dialogue bubbles avoid each other and retain their speaker pointers. Legacy walking-only packs are still importable. / 气泡独立避让。旧走路包还能导入。
- In-app only. No AI calls, animated OS overlay, or bundled third-party character art. / 只在应用内运行，不调用模型、不新增系统浮窗、不内置同人角色素材。

## v1.0.0 — Desktop preview / 桌面测试版

First version under OrbitRun’s own numbering; marked as a GitHub prerelease. / OrbitRun 使用独立版本号后的首个发行，GitHub 标记为预发行版。

### Added / 新增

- One source revision for Windows x64 and Linux x64, with separate platform archives and checksum verification. / Windows 与 Linux 同源构建，分别提供 x64 下载，并提供校验方式。
- Local desktop-preview workspace with agent snapshots and exact-model context transfer, plus local context export. / 桌面测试版提供 Agent 额度摘要、指定目标模型的上下文交接及本地导出。
- Opt-in DeepSeek Harness local token activity and separately configured wallet balance collection. / 可选接入 DeepSeek Harness，本地 Token 用量与账户余额分开显示。
- Opt-in pet animation preview from a compatible local `.opet` pack in the shared dashboard. Windows also retains its native floating still-image import. / 双端共用面板加入可选的本机 `.opet` 桌宠包动画预览，Windows 保留浮窗静态图片导入。

### Changed / 调整

- Desktop previews are organized separately from stable releases, with platform-specific download notes. Existing links and version history remain intact. / 桌面测试版和正式版分开维护，发布说明按平台分类，原有下载链接及版本历史保留。

### Verification and scope / 验证和范围

- Verify downloads by using the SHA-256 checksums in the tagged release, where provided. Claims about CI, desktop launches and smoke tests apply only to the specific checks stated in its release notes. / 下载校验及实测范围以该标签的发布说明为准，构建通过不等于实机通过。
- Real provider accounts, a native DSH SDK session and additional operating systems are not certified by this desktop preview. Imported media is not a bundled stock character set. / 本版不认证真实服务商账号、原生 DSH SDK 会话或未列出的系统；桌宠包需自行导入。
