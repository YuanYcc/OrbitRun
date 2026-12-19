# Agent monitor

The monitor lists coding agents whose quota this program can already read from its own database. It does not invent a remaining percent, a reset time, or a will-it-last verdict.

| Agent | How it is detected | Quota source | Default status |
| --- | --- | --- | --- |
| Claude Code | `~/.claude/.credentials.json` or `~/.claude.json` | Anthropic history (`anthropic`) | shown |
| Codex CLI | `~/.codex/auth.json` | Codex history (`codex`) | shown |
| OpenCode | `~/.local/share/opencode/auth.json` | same Codex window; it is evidence for the Codex row, not a second quota | shown on the Codex row |
| Antigravity | `agy` on `PATH` | latest `antigravity` snapshot from the language-server probe already in onWatch | shown |
| Gemini CLI | `~/.gemini/oauth_creds.json` | Gemini history | shown |
| Kimi Code | `~/.kimi-code/credentials/kimi-code.json` | Kimi history | shown |
| GitHub Copilot | `COPILOT_TOKEN` is set (the value is not printed) | Copilot history | shown |
| Grok CLI | `~/.grok/auth.json` | Grok history | shown |
| MiniMax | `MINIMAX_API_KEY` is set (the value is not printed) | MiniMax history | shown |
| Cursor | stored Cursor snapshot only; no extra path is guessed | latest Cursor quota row | shown |
| DeepSeek Harness | configured DSH home or a detected installation | opt-in local usage and separate wallet data; not a subscription percentage | shown |

Status values the page and `onwatch agents` print:

- `live` means a stored sample is at most 15 minutes old, with a remaining amount and a future reset.
- `history` means the latest usable reading is old, has no reset time or has already reset.
- `unavailable` means a source error or invalid observation prevented a current reading.
- `no_sample` means the agent was detected and the tracker has no row yet.
- `not_detected` means there is no local evidence or stored quota.

`will it last` is `unknown` until `--task-cost` or the dashboard task-cost field is set, and until there are at least four usable samples from the same account and reset cycle with a future reset. One Antigravity or Cursor snapshot can show remaining and a countdown and still has an unknown verdict.

## Adding an agent

1. Add a `Spec` in `internal/agents/registry.go` only after a quota reader exists. Point `Paths` or `Env` at a location this repository already documents. Do not invent a path.
2. If the provider is not in `QuotaHistory`, add a branch in `internal/agents/source_store.go` that reads an existing `QueryLatest*` function.
3. Add a fixture under `internal/agents` that creates the evidence file in a temp directory and checks that file contents are not required.
4. Add the row to this file and the README table.
5. Keep wallet balances and local token counts distinct from subscription quota. See [DSH monitoring](integrations/deepseek-harness/README.md).

## Compare before opening an agent

The dashboard threshold is a percentage of each displayed quota window, not a shared job-cost estimate. The comparison requires a known remaining percentage, a future reset, and an observation no more than 15 minutes old. Stale values may remain visible with their original timestamp but do not count as eligible. The comparison makes no calls to the providers, reserves nothing, and never starts an agent.
