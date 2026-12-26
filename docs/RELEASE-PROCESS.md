# OrbitRun release process

## Keep stable and preview separate

- Keep `main` as the stable line. Use a dedicated preview branch and a distinct tag marked as a GitHub prerelease (the initial OrbitRun preview is `v1.0.0`) for review builds. Do not move a published tag or replace an existing release asset.
- Linux and Windows in the same desktop preview must come from the same immutable commit. Use the complete candidate version in `VERSION` (e.g. `1.6.0-preview.1`); both binary versions, archive names and BUILD.txt use that identity by default. Do not pass a different version override for a suffixed VERSION. Never publish one platform under an older matching-looking version.
- Preserve prior versions, the upstream attribution and both license texts. Keep build archives out of source history.

## Every version

1. Move relevant entries from **Unreleased** in [CHANGELOG.md](../CHANGELOG.md) into a new version. Summarize feature changes, platform differences, compatibility notes and known limitations. Keep the English and Chinese [README files](../README.md) consistent with the latest user-visible behavior.
2. Build from the intended clean commit. Use the desktop build script without the dirty-preview override for anything intended to publish. Draft release notes can be packaged, but a public upload requires verified platform scope and completed final notes. Run relevant tests and record exact scope: local headless/browser, native desktop, and device/account checks are different. If a check is unavailable, say so rather than claiming it passed.
3. Assemble a single GitHub Release. Use **Windows** and **Linux** headings listing architecture, dependencies, launch instructions and each platform's archive. Add a checksum file. Do not list unbuilt platforms as downloadable.
4. Check the published tag and asset names, confirm both downloads are available, and verify their SHA-256 digest values against the displayed checksum file. Include a link to the corresponding changelog section.
5. Keep first-party runtime files separate from private test data, reference art, research-only motion captures and videos. Publish only material authorized for redistribution.

For the inherited broader release checklist, see [RELEASE.md](../RELEASE.md). This document governs the two-platform desktop preview.
