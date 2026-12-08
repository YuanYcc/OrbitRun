# Feasibility

Judged from the v2.15.0 clients and from what Phase 1 could execute on Linux.
"Feasible" means a later phase can build it on this tree without pretending a
private API is a supported quota SLA.

## Later product features

| Feature | Verdict | Why |
| --- | --- | --- |
| Task-fit forecast from local history, regression, no extra model call | Feasible, and started | `internal/sounding` is ordinary least squares. It ran on a four-point series and returned `fits`. Anthropic and Codex history are readable from SQLite. Other providers are an explicit error, not a guessed schema. |
| Cross-agent handoff package | Feasible, and started | Export, hash, and verify work locally. Secret-shaped text aborts the write. Starting the next agent, and a signed remote transfer, are not in this phase. |
| Windows tray plus Credential Manager / DPAPI | Feasible, not executed here | Upstream already has a Windows tray build. `GOOS=windows go build ./cmd/onwatch` succeeded. `internal/vault/platform_windows.go` calls `CryptProtectData`. It was not run on Windows, so it is not marked done. |
| Android client, local-first, authenticated, encrypted link | Not feasible to ship in this phase, and not started | There is no mobile shell in the tree. A honest design is a read API over the existing loopback server with the vault holding the device key. Building an Android UI here would be an empty shell. |
| Scheduler that waits for a reset | Feasible as a consumer of the forecast, not started | The verdict and `resets_at` are the inputs. Auto-redeem of Codex banked resets (issue #152) must stay opt-in and was not implemented, because it spends a reset. |

## Providers named in the brief

| Provider | Quota source in this tree | Verdict |
| --- | --- | --- |
| OpenAI ChatGPT / Codex | `chatgpt.com/backend-api/wham/usage` | Feasible to keep using. Unofficial. History is mapped for the forecast. |
| Google Antigravity | IDE / `agy` probe, already upstream | Feasible to keep. History is not mapped into `sounding fit` yet, so the command says the provider is unmapped. |
| Google Gemini CLI | Legacy Cloud Code endpoint | Feasible only as legacy. Upstream already points new users at Antigravity. |
| Anthropic Claude Code | OAuth usage endpoint, refresh implemented | Feasible. Best-supported coding-plan source in this tree. History is mapped. |
| xAI Grok | grok.com gRPC-web credits plus local auth | Feasible to keep. Unofficial. History not mapped for the forecast. |
| GitHub Copilot | `copilot_internal` with a PAT | Feasible to keep, with the caveat that the path is internal. History not mapped. |
| Kimi | `api.kimi.com/coding/v1` | Feasible. Vendor API. History not mapped. |
| MiniMax | coding-plan remains endpoint | Feasible. Vendor API. History not mapped. |
| DeepSeek | official balance API | Feasible. It is a balance, not a window, so a "reset" forecast does not apply unless a caller supplies one. Backoff is in place. |
| GLM (Z.ai) | Z.ai quota monitor | Feasible to display, not feasible to trust the reset field blindly. CodexBar #2871 is the evidence. Do not invent a 5-hour clock when the payload disagrees. |
| Qwen (Alibaba Token Plan) | browser cookies against the Model Studio console | Feasible only as a cookie session the user exports. Highest ToS and credential risk. Not a candidate for a new scraper. |

No provider was given a synthetic quota so that a screenshot would look populated.
