# Changelog / 更新日志

Changes to released builds are recorded here. Stable versions and release candidates are labeled separately; priority issues and verification gaps belong in each release entry.

## Unreleased / 未发布

### v1.4.2 development checkpoint / 开发检查点

- Codex CLI auto-discovery and opt-in DeepSeek Harness connectivity no longer depend on a user's drive letter. DSH local usage and optional wallet data are separate; unavailable data stays unavailable. / 自动查找 Codex CLI，不写死盘符；DSH 本地用量与可选钱包余额分开显示，数据不可用时不编造。
- Native task details show a completion result only when the receipt matches the original scope, thread and turn. Unverified results remain unknown and do not reopen a run action. / 只有回执与原任务范围、线程及轮次一致才显示终态；无法确认时不开放重跑。
- Local coding experiment (Linux): OrbitRun made one real Qwen call on a T4, applied the returned Python to an isolated fixture, and passed all 24 original tests. This does not certify native Codex or the Windows build. / Linux 本地编码试验已在 T4 上由 OrbitRun 实际调用 Qwen，应用返回的 Python 后原有 24 项测试全部通过；不代表原生 Codex 或 Windows 已验此能力。
- [Windows and Linux x64 native smoke checks](https://github.com/YuanYcc/OrbitRun/actions/runs/48461149804) passed for startup, sign-in and local manual handoff. The Windows run also verified DPAPI. Interactive WebView and tray behavior were not part of this run. / 双平台已通过无界面启动、登录和本地手动交接，Windows 也通过了 DPAPI；未验证 WebView 和托盘交互。
- Cross-agent recovery, automatic relay and independent model review are not certified. Uncertain state does not trigger a replay or an automatic send. / 跨 Agent 接力、断连恢复和独立双模型审查未通过真实环境验收；状态不明时不重发、不自动派发。
- Design references and attribution: [v1.4.2 seven-design acceptance notes](docs/architecture/V1.4.2-seven-designs-acceptance.zh-CN.md). / 七项设计参考及致谢见链接，并保留原上游许可与署名。

### Earlier unreleased changes / 此前未发布变更

- Hand off reviewed notes locally: redact the selected source, label an exact destination, copy/export, then re-import to check integrity. Real provider delivery is manual; automatic subscription relay is outside v1.4.0. / 交接支持本地来源脱敏、标注确切目标、复制/导出与导回校验内容哈希；用户自己在目标应用粘贴。1.4.0 不含自动跨订阅接力。

- Desktop themes are saved in the local profile and follow the OS when requested. / 桌面主题保存到本机配置，重开窗口仍保留；可选择跟随系统。
- One provider failure no longer removes the rest of the agent monitor. Named handoff endpoints are explicitly selected, and context can be exported locally without contacting a model. / 单个服务商异常不再拖垮其他监控；交接可手选命名端点，也可不联网导出上下文。
- Narrow layouts and appearance settings are easier to navigate. / 调整窄窗口与外观设置排版，支持键盘操作。
- Eight pets each gain two local lines; HD preview reuses its canvas and avoids subpixel sampling. / 八个桌宠各新增两句离线台词，高清预览减少画布重建和像素插值。
- Updated the contributing guide for OrbitRun, including builds that do not require a provider key. / 更新贡献指南与免密钥构建步骤。

### v1.4.0 acknowledgments / 致谢

- Thanks to the original onWatch authors and contributors, and to the maintainers and contributors of the seven projects named in the [v1.4.0 acknowledgments](docs/RELEASE-v1.4.0.md#致谢--acknowledgments). / 感谢 onWatch 原作者和贡献者，以及在 [v1.4.0 致谢](docs/RELEASE-v1.4.0.md#致谢--acknowledgments) 中列名的七个参考项目的维护者和贡献者。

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
