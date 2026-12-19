# OrbitRun exact-model handoff

## v1.4.0: the default is a user-mediated handoff

In the desktop Handoff page, choose a source export and the exact source model. Preview the selected turns, add them to the manual draft, then edit or remove anything you do not want to share. Select the destination application and enter its exact, version-bearing model ID. These are labels that the owner chooses, not verified provider access. Prepare the file, review it, and copy or save `OrbitRun-handoff.md`. Paste it into the official destination application yourself, after checking the account and model there. No subscriptions, provider keys, model session IDs or original transcripts are needed for the *reviewed* export. The manual path never forwards the file to a provider.

Import the saved Markdown into the file picker of another OrbitRun desktop instance to check its labels, contents and SHA-256. This verifies file integrity only, not authorship, model receipt or hidden session continuity. Changing text or destination in the draft requires explicitly preparing a new copy. The Claude Code manual option is separate and off by default; turning it on does not log in or enable a subscription relay. [Manual acceptance guide (Chinese)](../architecture/manual-handoff-acceptance.zh-CN.md).

## Optional explicitly confirmed API mode (different action)

Click **Load optional API connections** only to see separately configured routes. Edits to the manual draft do not change the original source shown to this independent direct-send flow. Open **Handoff → Direct model handoff**. Choose a local DeepSeek Harness session, or import a supported conversation file, select a source model, select a configured destination provider and exact model ID, preview, and confirm. OrbitRun sends only visible text from the selected source model and its preceding user messages. It never sends hidden reasoning, tool output, attachments or tool definitions. Do not send sensitive context to providers you do not trust. The credential detector is a last check, not a guarantee. On completion, the destination reply can be exported as OrbitRun JSON and loaded into another handoff.

Supported sources: official DSH export ZIP, plain DSH JSONL, a local DSH session (including Zstandard logs), UI-imported Claude Code / Codex JSONL, Gemini CLI JSON export and simple append-only Gemini journal, or OrbitRun JSON. Formats are version-sensitive; a Gemini journal containing rewinds or patches must be materialized first. The software does not scan Codex, Claude or Gemini homes. The existing copy/Markdown path remains separate.

Before launch, set `ORBITRUN_HANDOFF_<PROVIDER>_API_KEY` and `ORBITRUN_HANDOFF_<PROVIDER>_MODELS` (comma-separated exact model IDs); provider keys are OPENAI, ANTHROPIC, GEMINI and DEEPSEEK. For an explicit OpenAI-compatible API, set `ORBITRUN_HANDOFF_COMPAT_URL` to its full HTTPS `/chat/completions` endpoint, `ORBITRUN_HANDOFF_COMPAT_MODELS` and `ORBITRUN_HANDOFF_COMPAT_API_KEY`. Loopback HTTP is allowed for local engines and can omit an API key. Endpoint and key are administrator configuration, not client request data. These routes call model APIs, not the ChatGPT/Claude/Gemini subscription web chats. There is no assumption that your web account includes API usage. No model substitutions or automatic retries are performed by OrbitRun.

Windows desktop can read these settings from its own `%LOCALAPPDATA%\OrbitRun\DesktopPreview\.env`; close and reopen after modifying it. On Linux use the process environment or the regular OrbitRun `.env`. Never add your real .env to source control.

## Multiple destinations and offline use (v1.4.0)

A provider outage does not cause an automatic retry, model substitution or transfer to another provider. Use **Stop waiting** to unlock the controls during a slow request. This cancels the local wait, not a guaranteed refund or recall. Select a different configured provider/model yourself, review and confirm again, or choose **Save selected context offline**. Saving uses the same credential check as transfer; it includes only the chosen source’s visible reply turns and preceding user messages, and does not need any model or key. You can re-import the JSON on another installation. The optional instruction is a send-time note, not part of this source export.

Configure up to eight additional OpenAI-compatible destinations alongside the unchanged single-endpoint settings. Example (environment variables, before starting OrbitRun):

```dotenv
ORBITRUN_HANDOFF_COMPAT_PROFILES=LOCAL,TEAM
ORBITRUN_HANDOFF_COMPAT_LOCAL_URL=http://127.0.0.1:11434/v1/chat/completions
ORBITRUN_HANDOFF_COMPAT_LOCAL_MODELS=my-local-model
ORBITRUN_HANDOFF_COMPAT_TEAM_URL=https://your-provider.example/v1/chat/completions
ORBITRUN_HANDOFF_COMPAT_TEAM_MODELS=your-exact-model-id
# Set ORBITRUN_HANDOFF_COMPAT_TEAM_API_KEY in your private environment.
```

Replace the example models with IDs actually served by your endpoints. Profile names are case-insensitive ASCII identifiers (letter first, then letters, digits or underscores; maximum 32 characters). Each profile uses only its own explicit key and models. Remote endpoints require HTTPS and their own key; only loopback may omit a key/use HTTP. Malformed/unconfigured profiles are omitted without disabling valid ones. **Handoff → Destination provider** lists each as `Compatible: NAME`; listing destinations does not contact them. Two slow transfers at a single destination cannot occupy all four shared transfer slots. Saving locally does not need a transfer slot.

## Optional DeepSeek Harness native destination

Use an isolated Python virtual environment with the official `deepseek-harness-sdk` package/runtime installed. Add `ORBITRUN_DSH_PYTHON` pointing to that venv's absolute Python executable, `ORBITRUN_DSH_SDK_HOME` pointing to a dedicated empty private directory you create (not your existing profile), `ORBITRUN_DSH_BRIDGE_MODELS` with exact `deepseek-official/<model-id>` entries, and `ORBITRUN_HANDOFF_DEEPSEEK_API_KEY`. The SDK path launches a new session in that dedicated home with standard shell, file and MCP tools disabled by an overlay. Browser users cannot select executables or arbitrary paths. This route requires separate API authorization; it neither scrapes a browser session nor injects into one already open. It carries context as a new text turn, not as a native replay of the old history or tool state.

For DSH local logs and signed-in wallet telemetry, see [DeepSeek Harness monitoring](deepseek-harness/README.md). Local tokens, first-party wallet balance, and other vendors' subscription windows are different metrics.

## Verification
The browser end-to-end test uses the real OrbitRun server, a synthetic two-model DSH session, and a deterministic local API endpoint. It validates selected-source isolation, confirmation cancellation, request delivery to the exact destination, returned text, and export/re-import. This does not verify live credentials, production provider account access, the separately configured DSH SDK runtime, or Windows WebView2 behavior.

Primary references: [DSH official SDK](https://github.com/deepseek-ai/deepseek-harness/tree/master/python/sdk), [DSH official export](https://github.com/deepseek-ai/deepseek-harness/tree/master/packages/session-query/session-log-export), [Codex rollout fixtures](https://github.com/openai/codex/blob/main/codex-rs/app-server/tests/common/rollout.rs), [Claude Code session storage](https://code.claude.com/docs/en/how-claude-code-works), [Gemini CLI recording schema](https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/services/chatRecordingTypes.ts).
