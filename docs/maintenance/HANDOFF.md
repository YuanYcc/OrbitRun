# Historical development notes

Archived as of the source snapshot. Build results below were recorded before the GitHub import and are not current release guarantees.

# Handoff

中文摘要（给下一位接手的人）：项目显示名是 OrbitRun。命令仍是 onwatch，同一个程序也可以编成 orbitrun。不要向上游仓库推送。已验证、默认可见的功能：配额重置倒计时、这次任务是否够用、标价估算、Codex 手动刷新、代理监控、语言切换（en / zh-CN / zh-TW / ja，不支持的语言回落到英语）。未完成的功能默认关闭，见 docs/EXPERIMENTAL.md。DeepSeek Harness 只是隐藏的计划存根。APK 和除 linux/amd64 以外的发行二进制在这次交接时还没有确认编完。

## Identity

- Display name: OrbitRun.
- Module path stays github.com/onllm-dev/onwatch/v2. Do not rename it.
- Command name stays onwatch. Build the same package again as orbitrun: go build -o orbitrun ./cmd/onwatch.
- Private Origin remote: [private development remote omitted]
- Upstream remote: https://github.com/onllm-dev/onWatch.git with push URL DISABLE. Never push there.
- README must keep this paragraph verbatim, plus the upstream link https://github.com/onllm-dev/onwatch :
  This project is an independently maintained and substantially enhanced derivative of onWatch. Special thanks to the original authors and contributors for providing the foundation for this project. This project follows its own development roadmap and is not officially affiliated with onWatch.

## License

- LICENSE is AGPL-3.0, verbatim from the FSF text.
- LICENSE-GPL-3.0 is the untouched upstream GPL-3.0 text.
- GPL-3.0 section 13 allows the combination. Upstream files remain GPL-3.0. New OrbitRun files use SPDX-License-Identifier: AGPL-3.0-only.
- Do not relicense upstream copyright to AGPL-only. Details: docs/LICENSING.md.

## Feature state

Done and user-visible by default:

- Reset countdown, will-it-last verdict, and last-updated time. Dashboard strip and `onwatch sounding now`. Unknown when the reset or the task cost is missing. Checked earlier on 127.0.0.1 with stored Codex samples, and again by unit tests in this tree.
- List price: `onwatch price`. USD table dated 2026-12-08. Cache-read tokens use the cache rate. Unknown models stay unknown and are not shown as free. Reported integration costs keep totalCostUsd and add costKind. A local run printed USD 3.3 for 1,000,000 uncached plus 1,000,000 cache-read tokens of claude-sonnet, kind list_price_estimate, note says not an invoice.
- Codex refresh: POST /api/v1/refresh asks each running Codex poller to fetch on its own loop. If this process has no Codex poller, the JSON says the poller is not running. The strip shows that reason and the stored sample time.
- Agent monitor: dashboard section, GET /api/v1/agents, `onwatch agents`, and `onwatch sounding agents`. Because orbitrun is the same binary, `orbitrun agents` works after that rename of the file. Rows: Claude Code, Codex CLI (OpenCode auth file is extra evidence on this row, not a second quota), Antigravity, Gemini CLI, Kimi Code, GitHub Copilot, Grok CLI, MiniMax, Cursor. Status is live, history, no_sample, or not_detected. An empty database on this machine printed not_detected and remaining unknown for every row. A unit test with four Codex samples expects status live. DeepSeek Harness is not in this list.
- i18n: visible language select on the dashboard. Saved in localStorage key soundingline-lang. Auto uses the browser list, or for the CLI SOUNDINGLINE_LANG then LC_ALL, LC_MESSAGES, LANG. Supported: en, zh-CN, zh-TW, ja. Anything else, including ko and fr, is en. zh and zh-Hans map to zh-CN. zh-TW, zh-HK, and zh-Hant map to zh-TW. Test: TestUnsupportedLocaleFallsBackToEnglish. zh-TW was converted from zh-CN with OpenCC s2twp. ja was machine-translated. Both are marked for review in docs/i18n.md. Android has values, values-zh-rCN, values-zh-rTW, and values-ja for the app name, refresh button, and empty agent line only.
- Health: GET /api/v1/health returns {"ok":true,"service":"onwatch"} with no login. Checked on 127.0.0.1:8788.
- Older Phase 1 and Phase 2 commands that already had tests: doctor, sounding fit, sounding preview, sounding wait, handoff export/verify/import, vault, backup, restore, queue CLI, provider_settings encryption, ice dashboard colors, Go 1.26.11. A full `go test -race ./...` exited 0 before the final wrap-up edits. It does not cover this latest tree.

Partial:

- Dashboard theme controls, first-run setup form, and dashboard queue form exist but are off unless ONWATCH_EXPERIMENTAL=1 or --experimental. Their HTTP routes return 404 when the flag is off. Confirmed: GET /api/v1/queue returned 404 without the flag.
- Android client source is in android/. It can call /api/v1/quota and /api/v1/agents. Debug-signed release APK instructions are in android/BUILD.md and .github/workflows/orbitrun-rc.yml. This session started a Gradle build and did not confirm an APK file before stopping.
- Windows amd64 and arm64 exe, macOS binaries, and linux arm64: the cross-compile was started. At handoff time only /tmp/orbitrun-dist/orbitrun-linux-amd64 was seen. Do not treat the other files as built. DPAPI round-trip test is internal/vault/dpapi_windows_test.go and runs only on Windows. It was not executed here.
- Agent monitor verdict needs four samples and a task cost. One Antigravity or Cursor snapshot can show remaining and a countdown and still say the verdict is unknown. That is intentional.
- Login page still requests GET /api/settings before sign-in and can log a 401. Pre-existing.

Not started:

- DeepSeek Harness adapter beyond the stub. See TODO below.
- Public GitHub repo named OrbitRun. Do not create it unless the owner asks.
- Play Store signing. The Gradle release type, if built, uses the debug key.
- Windows tray in the default cross-compile. Tray needs -tags menubar and was not part of the CGO_ENABLED=0 builds described below.
- Full race suite on this exact tree.

## Experimental flag

Default off. Set ONWATCH_EXPERIMENTAL=1 or pass --experimental. List: docs/EXPERIMENTAL.md.

Hidden by that flag: appearance panel, dashboard setup form, dashboard queue form, /api/v1/queue, /api/v1/setup.

Not hidden, and not a user feature: DeepSeek Harness. It is excluded from agents.Supported().

## DeepSeek Harness TODO

File: internal/agents/deepseek_harness.go. Status planned. UserVisible false. Test TestDeepSeekHarnessStaysHidden must keep passing.

Next AI: read official DSH docs for the real credential path. Map it to the DeepSeek balance onWatch already stores. Label it as a balance, not a reset window. Do not invent paths. Do not add it to Supported() until that is true and tested.

## Build and test

Go 1.26.11 is at $HOME/sdk/go when that SDK is installed. This machine used:

```bash
export PATH="$HOME/sdk/go/bin:$PATH"
cd <checkout>
go test -count=1 ./internal/agents ./internal/i18n
go test -count=1 ./internal/web -run 'TestDashboardHTML|TestAgentsMonitor|TestHealth|TestQuotaNow'
go test -count=1 ./cmd/onwatch -run 'TestSoundingNow|TestPriceCLI'
go build -o onwatch ./cmd/onwatch
go build -o orbitrun ./cmd/onwatch
```

Those commands passed immediately before this handoff, except the two build lines were checked as `go build -o /tmp/onwatch-wrap ./cmd/onwatch` (exit 0).

Cross-compile:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o orbitrun-linux-amd64 ./cmd/onwatch
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o orbitrun-linux-arm64 ./cmd/onwatch
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -o orbitrun-darwin-amd64 ./cmd/onwatch
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o orbitrun-darwin-arm64 ./cmd/onwatch
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o orbitrun-windows-amd64.exe ./cmd/onwatch
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -o orbitrun-windows-arm64.exe ./cmd/onwatch
```

Android:

```bash
export ANDROID_HOME="$HOME/android-sdk"
cd android
gradle test assembleDebug assembleRelease
bash scripts/apk-lint.sh
```

Windows CI job in .github/workflows/orbitrun-rc.yml runs the DPAPI test and curls /api/v1/health. It has not been run from this machine.

## Known bugs

- Login page calls GET /api/settings before authentication.
- Agent rows say not_detected when the tool is installed but the path in registry.go does not match that machine. Add a path only if this repo or the tool's own docs already name it.
- zh-TW and ja need a human review. They are usable and marked machine-translated.
- go-licenses did not produce a useful CSV on Go 1.26.11.
- The race suite result from earlier in the day is stale relative to the wrap-up commit.

## Next steps

1. Re-run `go test -race -count=1 -timeout 45m ./...` on this commit.
2. Finish the six cross-compiles and the two APKs. Write SHA256SUMS. Do not commit the binaries.
3. Run the Windows workflow, or run TestDPAPIRoundTrip on a Windows machine.
4. Implement DeepSeek Harness only from an authoritative path, then add a fixture test.
5. Promote appearance, setup, and the dashboard queue out of experimental only after a browser pass with the flag on.
6. Publish to GitHub only when the owner asks. The name they want is OrbitRun, AGPL-3.0.
