# Provider quota sources

Read from the v2.15.0 clients. No live account was queried. "Stable" here
means whether the client is calling a documented API or a private console.
Private consoles can change without notice and are the higher ToS risk.

| Provider | How v2.15.0 reads quota | Stability | ToS / legality | Security |
| --- | --- | --- | --- | --- |
| Codex / ChatGPT | `GET https://chatgpt.com/backend-api/wham/usage` with the Codex OAuth token from `~/.codex/auth.json` or `CODEX_TOKEN` | Private ChatGPT backend. It has moved before across CodexBar and onWatch issues. | Uses the user's own session. Scraping-style use of an unpublished backend can be restricted by OpenAI's terms. The client does not bypass a paywall; it reads usage for the signed-in user. | Token stays local. OAuth refresh exists upstream. |
| Anthropic / Claude Code | `GET https://api.anthropic.com/api/oauth/usage` with the Claude Code OAuth token. Refresh hits `platform.claude.com` and rotates the refresh token. | The most explicit of the coding-plan usage endpoints in this tree, but it depends on a User-Agent the upstream notes carefully (`AGENTS.md`). | Reading the signed-in user's usage. Token rotation must persist or the login dies. | Keychain / secret-service on macOS and Linux. Windows file is Claude's own file. |
| Antigravity | Local IDE or `agy` CLI probe. README: both share one Google-account quota. | Tied to a Google client that is still changing. Gemini CLI is marked legacy in the README. | Same class as Codex: local credentials, unofficial surface. | Probe can touch the keychain. Do not log the token. |
| Gemini CLI (legacy) | `https://cloudcode-pa.googleapis.com` with detected Google credentials. | README tells new installs to use Antigravity instead. | Google Cloud Code private API. | OAuth tokens in settings. |
| GitHub Copilot | `GET https://api.github.com/copilot_internal/user` with a PAT that has the `copilot` scope. | The path is `copilot_internal`, so it is not a public documented API. | A PAT with that scope is powerful. The user creates it. | Treat the PAT like a password. It is not in the vault unless the user puts it there. |
| xAI Grok | Local `~/.grok/auth.json` and `https://grok.com/grok_api_v2.GrokBuildBilling/GetGrokCreditsConfig` (gRPC-web). | Private grok.com method. | The user's own Grok session. | Bearer token local. README says no browser-cookie import for this path. |
| Kimi Code | `https://api.kimi.com/coding/v1` usages, OAuth at `https://auth.kimi.com`, credentials under `~/.kimi-code`. | Vendor coding API. More stable than a scraped HTML page, still not a public usage SLA. | User's own OAuth. | Local credential file. |
| MiniMax | `https://api.minimax.io/v1/api/openplatform/coding_plan/remains` | Documented-looking vendor path, region switch (`global` / `cn`). | API key the user creates. | Key in env or settings. |
| DeepSeek | `https://api.deepseek.com` balance. | Official platform API. Balance, not a subscription window. | API key. | Key in env or settings. Poll backoff added in Phase 1. |
| GLM / Z.ai | `https://api.z.ai/api/monitor/usage/quota/limit` | This is the Z.ai coding-plan monitor. CodexBar issue 2871 shows the reset field has been wrong or ambiguous (5h vs 10h). | Vendor monitor API. | API key. |
| Qwen / Alibaba Token Plan | Console cookies against `modelstudio.console.alibabacloud.com` and `bailian-singapore-cs.alibabacloud.com`. | Browser session, not an API key. README says there is no API key. | Cookie import is the highest ToS and theft risk in this table. A cookie is a full console session. | Cookies must not be logged or put in a handoff package. The handoff scanner rejects secret-shaped text; it is not a complete cookie detector. |
| Others present upstream (not in the feasibility list) | OpenRouter, OpenCode, Ollama, Muse, Command Code, Mistral, Zenmux, Synthetic, Cursor | Mixed: some API keys, Mistral can import a browser cookie. | Muse polling spends a prompt from the user's 5h window. Upstream leaves it opt-in. That behavior was not changed. | Same local-only rule. |

Phase 1 did not add a client for a provider that was not already here, and it
did not mark any of these sources as more official than they are.
