# Historical development notes

Archived as of the source snapshot. Build results below were recorded before the GitHub import and are not current release guarantees.

# Progress

Living log. A line is here only after it was run.

## 2026-12-08

- Published the private repository as Soundingline:
  `[private development remote omitted]`
- Fetched onWatch, including tags. `v2.15.0` is `c922db6a`, same as
  `upstream/main`. No `dev` branch exists.
- Merged that history into this repository with an unrelated-histories merge
  so the placeholder README commit and the upstream commits both remain.
  `git merge-base --is-ancestor c922db6a HEAD` succeeded. Upstream push URL
  is `DISABLE`.
- Baseline binary: 32,732,551 bytes, `version` in 6.8 ms at 15,512 KB RSS.
  Phase 1 binary: 32,910,527 bytes, `version` in 5.0 ms at 15,956 KB RSS.
- `govulncheck ./...` exit 3. 33 reachable standard-library findings on Go
  1.25.7. Details in `docs/audit/licenses-and-vulns.md`.
- Package tests, race, passed: sounding, retry, redact, vault, handoff,
  backup, doctor, soundingui.
- `go test -count=1 ./internal/store` passed in 12.2 s (full package).
- Targeted tests passed: DeepSeek backoff, legacy password upgrade.
- CLI on this machine: doctor, vault put/get (`file-aes-gcm`), sounding fit
  (`fits`), handoff export/verify, handoff refusal of a secret-shaped file,
  backup and restore of a one-row SQLite file (value `7` survived), preview
  page and `/api/fit` on 127.0.0.1, refusal of `0.0.0.0`.
- `GOOS=windows go build ./cmd/onwatch` succeeded. Windows was not booted.

- `go test -count=1 ./internal/agent` passed in 36.6 s.
- `go test -count=1 ./internal/web` failed in 38 s. The seven failures are
  `TestPeakChipOncePerCard`, `TestPeakHoursScheduleBoundaries`,
  `TestPeakHoursWeekendWrap`, `TestPeakHoursCountdownFormatting`,
  `TestPeakHoursTooltipAndChip`, `TestDashboardPeakChipRendering`, and
  `TestMenubarPeakChipRendering`. Each one dies in `/exec-daemon/node` with
  `Cannot find module 'github.com/onllm-dev/onwatch/v2/internal/web/static/peak-hours.js'`.
  The file is on disk. Phase 1 did not edit it. The node binary rewrites the
  absolute path the test embeds into the Go module path and then cannot load
  it. This is an environment failure, not a dashboard assertion failure.
  `TestLegacyPasswordUpgradesToBcrypt` is not in the failure list.

## 2026-12-08 v1

The peak-hours failure above was the Go 1.26 trimpath module path. The harness
now maps that path back to the tree. `go test -count=1 ./internal/web` passed
after that, and `test/css_tokens.test.js` passed, 20 tests.

`govulncheck` v1.10.0 on Go 1.26.11: 0 reachable vulnerabilities.
`go-licenses` v1.6.0 wrote an empty report on this toolchain. No license CSV
is claimed.

v1, checked on 127.0.0.1:8779 with a temporary home and four stored Codex
samples (utilization 12, 28, 41, 57, reset about two hours ahead):

- Dashboard Quota window, after login: `Resets in 1h 59m (2026-12-08T07:09:55Z)`,
  will-it-last unknown until a task cost is entered, last updated
  `2026-12-08T05:08:55Z`. Entering task cost 5 changed the verdict to
  `exceeds` with medium confidence. At 390px the strip stayed inside the
  viewport (x 12–378, no horizontal overflow).
- The same database through `sounding now` printed the reset countdown, an
  unknown verdict with no `--task-cost`, and `exceeds` with `--task-cost 80`.
- `price --model gpt-4o-mini --input 1000000 --cache-read 1000000` printed
  USD 0.225, kind `list_price_estimate`, as of 2026-12-08, and the note that
  it is not an invoice. `price --model nope` printed kind `unknown` and USD 0
  with a note that this is not a zero-cost call.
- `GET /api/v1/quota` without a session returned 401. With the session it
  returned the countdown. `POST /api/v1/refresh` returned HTTP 200 and
  `the Codex poller is not running in this process`, which the strip shows
  under Last updated. This process had no ChatGPT credentials, so the poller
  was not started. The stored timestamp correctly stayed put.
- `go test -race -count=1` on the v1 filters in `internal/pricing`,
  `internal/web`, and `cmd/onwatch` passed (1.0 s, 3.4 s, 1.9 s).
  A full `go test -race ./...` was not re-run on this tree.

The login page requests `GET /api/settings` and receives 401 before sign-in.
That request is `authFetch` in `legacy.js`, and it happened only on `/login`.
It was left as it is.

## 2026-12-08 wrap-up

- `go build -o /tmp/onwatch-wrap ./cmd/onwatch` exit 0.
- `go test` passed: `./internal/agents`, `./internal/i18n`, `./internal/web` filters for dashboard, agents, health, quota, `./cmd/onwatch` filters for sounding now and price.
- Local server 127.0.0.1:8788: health ok, agents all `not_detected` with remaining unknown, `/api/v1/queue` 404 without the experimental flag, dashboard title OrbitRun, language select and agent monitor present.
- `onwatch price` for claude-sonnet 1e6 input plus 1e6 cache-read printed USD 3.3, list_price_estimate, not an invoice.
- Full race suite was not re-run on this commit. Cross-compiles other than linux/amd64 and the APK were not confirmed finished.
