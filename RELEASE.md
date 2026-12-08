# Release checklist

Do this before a public GitHub release. This file does not publish anything.

1. `git status` is clean on `main` and `git log -1` is the commit you intend to ship.
2. `go test ./internal/i18n ./internal/agents ./internal/pricing ./internal/queue ./internal/web -count=1` passes.
3. `onwatch price --model claude-sonnet-4 --input 1000000 --cache-read 1000000` prints a list-price estimate and says it is not an invoice.
4. `onwatch agents` prints a row per supported agent and does not print a remaining percent when the database is empty.
5. Dashboard on `127.0.0.1` shows the quota strip, the agent monitor, and the language control. Appearance, setup, and the queue form stay hidden unless `--experimental` is set.
6. Cross-compile artifacts exist and `SHA256SUMS` matches them:
   - `orbitrun-linux-amd64`, `orbitrun-linux-arm64`
   - `orbitrun-darwin-amd64`, `orbitrun-darwin-arm64`
   - `orbitrun-windows-amd64.exe`, `orbitrun-windows-arm64.exe`
   - `android/app/build/outputs/apk/debug/app-debug.apk`
   - `android/app/build/outputs/apk/release/app-release.apk`
7. Windows CI, when a runner is available, runs `go test ./internal/vault -run TestDPAPIRoundTrip` and curls `GET /api/v1/health`.
8. README still contains the verbatim onWatch attribution paragraph and the upstream link.
9. `LICENSE` is AGPL-3.0 and `LICENSE-GPL-3.0` is still the upstream GPL text.
10. Tag and GitHub release are a human step. Do not push the tag from an unattended agent unless the owner asked for that publish.
