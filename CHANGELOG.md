# Changelog / 更新日志

Changes to released builds are recorded here. Stable versions and release candidates are labeled separately; priority issues and verification gaps belong in each release entry.

## Unreleased / 未发布

- Add user-visible changes here before publishing a new version. / 每次发版前，把面向用户的改动补在这里。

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
