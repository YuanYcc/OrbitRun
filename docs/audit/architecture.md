# Architecture

Reviewed from onWatch v2.15.0 (`c922db6a`) plus the Phase 1 files. The map in
`AGENTS.md` matches the tree.

## Process

`cmd/onwatch` is one binary. `run` dispatches subcommands before it loads
provider credentials. The daemon path sets a 40 MiB soft memory limit, opens
one SQLite database through `internal/store`, and polls each configured
provider from `internal/agent`. `internal/web` serves the Material dashboard
on the configured port (default 9211). Assets are embedded. `app.sh` is the
supported build and test entry; a plain `go build ./cmd/onwatch` also
produces a runnable binary, which is what this audit measured.

There is no `dev` branch. Active work is on `main`. Other upstream branches
are feature branches (`feat/agent-sync`, `feat/linux-menubar-port`,
`feat/docker-support`, and several others). They were fetched and were not
merged.

## Data

`internal/store/store.go` creates one table family per provider:
`*_snapshots`, quota or model value rows, and reset-cycle rows.
`provider_accounts` is the shared multi-account table. Schema changes are
imperative migrations in `migrateSchema`, not a numbered migration tool.
`modernc.org/sqlite` is the driver, so the database does not need cgo.

## Providers

Each provider is an HTTP client in `internal/api`, a store, a tracker, and an
agent. Quota figures come from provider endpoints or from local credential
files the user already has (Claude Code, Codex, Grok, Kimi, and others).
The README's provider list matches the client files present at v2.15.0.
Details and the risk of each source are in [providers.md](providers.md).

## Auth and secrets

Dashboard passwords are bcrypt (`internal/web/middleware.go`). A legacy
SHA-256 hex hash is still accepted. Phase 1 rewrites it to bcrypt on a
successful login when the user row can be updated.

SMTP passwords and webhook bearer tokens go through `notify.EncryptForStorage`.
`settings.provider_settings` is still JSON that tests write with literal
`api_key` values. Pull request #131, which would encrypt those settings at
rest, is open and is not in v2.15.0.

Anthropic OAuth refresh rotates the refresh token and writes it back.
On macOS that write targets the Keychain, on Linux `secret-tool`, and on
Windows the Claude credentials file (`internal/api/anthropic_token_unix.go`,
`anthropic_token_windows.go`).

## Issues, pull requests, releases

Open items read from GitHub on 2026-12-08:

- #154, open pull request: Anthropic multi-account. `main` already contains
  profile seeding (`ANTHROPIC_TOKEN_<NAME>`, `anthropic-profiles`). The pull
  request was not merged as of this read. Do not rebuild that feature.
- #152, open: opt-in auto-redeem of expiring Codex banked resets. The table
  `codex_reset_credits` is already on `main`. The redemption action is not a
  Phase 1 feature. Redeeming spends a banked reset, so it stays opt-in and
  undone here.
- #131, open pull request: encryption at rest for provider settings, retention,
  and export. Not merged. Phase 1 did not pretend this had landed. The vault
  is a separate store.
- #72, open pull request: Windows service startup and logging. Not merged.
  This run typechecked `GOOS=windows go build ./cmd/onwatch` and did not boot
  Windows.
- #39, open: a small agent that ships local usage to a remote daemon. Not built.

The newest tag is `v2.15.0`, pointed at `c922db6a`, the same commit as `main`.
The repository has 782 stars, 75 forks, and 5 open issues as of the GitHub
repository object read at the start of this run (the issues API also returns
open pull requests, which is why the list above is longer than 5).

## What Phase 1 did not replace

The dashboard, the provider clients, and the cycle tables are still upstream's.
Soundingline reads `anthropic_quota_values` and `codex_quota_values`. It does
not reimplement reset detection.
