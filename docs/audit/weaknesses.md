# Suspected weaknesses

Each item was checked against v2.15.0 source and, where a command could be run
without a real account, against a running binary. Status is one of CONFIRMED,
NOT CONFIRMED, or ALREADY FIXED UPSTREAM.

## Install and first run — CONFIRMED

The README quick start is a shell installer, a Homebrew tap, or a PowerShell
installer, then a `.env` with at least one provider secret and
`ONWATCH_ADMIN_PASS`. `onwatch setup` is an interactive wizard
(`cmd/onwatch/setup.go`). A double-click on Windows with no arguments prints
installer instructions and waits for Enter (`cmd/onwatch/main.go`).

`onwatch doctor` now prints a non-interactive checklist and names secret
environment keys without printing their values. It does not replace the
installer. A fresh directory in this run reported `ready: true` while also
noting that the admin password was still the default and that no database
existed yet. That is an honest first-run report, not a claim that setup is finished.

## Windows compatibility and background stability — NOT CONFIRMED as a current crash

Windows-specific files exist (`install.ps1`, `install.bat`, systray, credential
paths, rename retry). `GOOS=windows go build -o /dev/null ./cmd/onwatch`
succeeded on 2026-12-08. Pull request #72, which describes LocalSystem service
startup and logging failures, is still open. This machine cannot boot Windows,
so the background-stability complaint was not reproduced and was not marked fixed.

## OAuth refresh and expired logins — ALREADY FIXED UPSTREAM for Anthropic's rotation path

`AGENTS.md` and `internal/api/anthropic_oauth.go` describe the refresh against
`platform.claude.com`, the required User-Agent, and one-time refresh-token
rotation. `WriteAnthropicCredentials` persists the new pair. Agents back off
on OAuth 429s (`internal/agent/anthropic_agent.go`). This was not replayed
against Anthropic. No token was sent anywhere. The code path is present, so
Phase 1 did not rewrite it.

Expired logins still need a person. DeepSeek `401` is now classified as
`authentication` and backed off, not retried as if a new token would appear
by itself.

## Recovery after API failures — CONFIRMED for DeepSeek, ALREADY FIXED UPSTREAM for others

Anthropic account polling and the Mistral agent already implement backoff
(`internal/agent/anthropic_account_poller.go`, `mistral_agent.go`). The
DeepSeek agent logged the error and waited for the next fixed tick
(`internal/agent/deepseek_agent.go` before this change). That gap is
CONFIRMED by reading the poll loop. Phase 1 adds `internal/retry.Gate`: the
poll is skipped until the delay elapses, the delay doubles, a later success
clears it, and an authorization error stays labeled. Covered by
`TestDeepSeekBackoffSkipsUntilDelayAndRecovers`. The same gate was not bolted
onto every provider that already has its own policy.

## Local database performance and integrity — PARTLY CONFIRMED

`VACUUM INTO` plus `PRAGMA integrity_check` round-tripped a one-row database
through `onwatch backup` and `onwatch restore`, and the restored row was `7`.
Restore refuses when `processAlive` says the pid is running
(`TestRestoreRefusesALiveProcess`). No multi-gigabyte database was timed.
Upstream's own cycle migrations and indexes were left in place. Performance
of the live dashboard was not measured.

## Credential storage, access control, and password hashing — CONFIRMED gap, with upstream pieces already in place

- Bcrypt for the dashboard password is ALREADY FIXED UPSTREAM
  (`HashPassword` in `internal/web/middleware.go`). Legacy SHA-256 still
  matches. Phase 1 upgrades it on a successful login when a store is attached
  (`TestLegacyPasswordUpgradesToBcrypt`).
- Anthropic tokens on macOS and Linux already go to the Keychain or
  secret-service. ALREADY FIXED UPSTREAM for that provider. Windows still
  uses Claude's credentials file, which is where Claude Code itself reads them.
- Provider API keys saved from the dashboard live in `provider_settings`.
  Encryption of that blob is the open pull request #131, not v2.15.0.
  CONFIRMED by the absence of `EncryptForStorage` on that write path and by
  tests that persist raw `api_key` strings.
- `.env` remains a plaintext file. CONFIRMED by `onwatch doctor`, which lists
  the key name and not the value.
- The new vault stores a secret in AES-256-GCM. On this machine, with no
  `secret-tool` on `PATH`, `onwatch vault backend` printed `file-aes-gcm`.
  A unit test drives a fake `secret-tool` and checks that the keyring receives
  the wrapping key, not the secret. The Windows DPAPI implementation
  typechecks with `GOOS=windows` and was not executed.

## Multi-account accuracy — NOT CONFIRMED as a current bug

Codex, MiniMax, Alibaba, and Anthropic profile accounts exist in the v2.15.0
schema and agents. No second real account was available, so accuracy was not
measured. `sounding fit` refuses to blend history when more than one account
id is present and `--account` was omitted. That avoids a silent mix. It does
not audit upstream's per-account counters.

## Mobile UX — NOT CONFIRMED for the upstream dashboard

The upstream UI is a browser dashboard with a PWA note in the README. This run
did not drive it in a mobile viewport. The new preview page sets a viewport
and a 640px layout rule. `curl` against `http://127.0.0.1:8771/` returned the
page. A phone-sized browser was not used.

## Reset cycle and reset time — NOT CONFIRMED as a current onWatch defect

Upstream stores `resets_at` and has cycle tables and a large test suite around
them. A wrong reset was not reproduced, because reproducing one needs a live
provider payload. `sounding fit` uses the stored `resets_at` when the caller
does not pass `--reset`. If that timestamp is missing or not in the future,
the verdict is `unknown_reset` rather than a guessed clock. Phase 1 does not
replace upstream's cycle detector.
