<!-- SPDX-License-Identifier: AGPL-3.0-only -->
# Local native dispatch contracts

The two adapters prepare a bounded read-only **model turn** and validate its child-process event stream. They do not launch an agent, connect to a running terminal, grant file access, or assert that a software task is complete.

| Mode | Native behavior |
| --- | --- |
| New | Start a new headless turn with the exact profile and model. |
| Resume | Resume a previously acknowledged, closed session UUID on the **same platform, account, workspace, and model**. No “last session” lookup. |
| Reviewed handoff | Start a **new** destination session with only the approved, redacted summary on stdin. The source session is provenance, not a session that can be resumed by another vendor. The trusted export record binds the checkpoint, source, destination and exact summary bytes. |

### Calling the contract

1. The broker looks up its installed `Binding`, revocable named `Grant`, any `ReviewedExport`, and prior closed sessions in trusted local state. Treat form fields, imported transcripts and model output as untrusted. `Commitment(request)` binds scope and request text; a self-consistent digest is not evidence of authorization.
2. Call `Prepare(binding, grant, request, now)`. It rejects unknown/rolling models, paths that are missing or symlinks, binaries inside the workspace, unavailable exact profiles, stale grants and mismatched sessions. The allowlist must itself contain exact supported model IDs, not remappable aliases. Text is bounded to 32 KiB.
3. A separate authorized runtime must atomically reserve the run ID, recheck revocation, authenticate the selected account, pin the verified executable and workspace against replacement, isolate the environment and limit time/network/filesystem resources. Pass the returned program and argv **directly** to the child, with the exact working directory and stdin; no shell, ambient credential inheritance, fallback or retry. A CLI read-only flag does not itself confine reads to one directory; a pathname is not proof of binary identity. Never log whole invocations/requests, raw stdout or stderr.
4. Feed only that child's stdout pipe and trusted exit status to `plan.Observe(observation)`. Use `Watch` for partial, sanitized event notifications. A PID, process exit code, prose or session UUID alone is not a completed turn. Store receipts by reserved run ID and native session ID; an evidence ID is an unsigned local correlation token. The package contains no state store, authorization UI or production launcher.
5. `native-turn-finished` means the CLI reported a completed model turn. `native-reported-failure` is an explicit correlated terminal error. `needs-evidence` includes malformed/truncated events, wrong sessions, ambiguous concurrent prompts, unsupported versions or a lost exit/read result. **Do not redispatch an uncertain turn**; let the user reconcile it first. None of these statuses certify billing, content quality, a changed file, passing tests, or a user-facing deliverable.

### Provider contracts and limits

- [Codex noninteractive mode](https://developers.openai.com/codex/noninteractive/) and [CLI reference](https://developers.openai.com/codex/cli/reference/): `exec --json`, exact model, read-only sandbox, approval never, explicit working directory and optional exact `resume` ID. The parser needs a single thread/turn, an agent message, terminal usage, and successful exit. Codex JSONL does **not** attest the actual resolved model: `ObservedModel` stays empty.
- [Claude Code headless](https://code.claude.com/docs/en/headless) and [CLI reference](https://code.claude.com/docs/en/cli-reference): one print-mode, restricted, no-tools turn; exact model and optional exact resume ID. The [official SDK client](https://github.com/anthropics/claude-agent-sdk-python/blob/main/src/claude_agent_sdk/client.py) documents the stream-input message envelope; the [SDK protocol types](https://github.com/anthropics/claude-agent-sdk-python/blob/main/src/claude_agent_sdk/types.py) document result origins and the attributed user message UUID(s). Only an authorized input UUID and exact observed model are accepted. CLI versions omitting the correlation, rejecting flags or adding unknown event types do not silently downgrade.
- No vendor was invoked during acceptance. Actual authorized runtime integration requires independent verification for the installed CLI versions/account, and a Windows real-host smoke test. The fixture tests validate our contract, not vendor compatibility or production readiness.
