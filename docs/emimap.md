# Local quota and reservation API

[EMIMAP](https://github.com/YuanYcc/EMIMAP) can read stored usage and register manual reservations over HTTP. The applications run as separate processes. No EMIMAP source or distribution is required to use OrbitRun. Keep OrbitRun behind a trusted boundary with a dedicated dashboard account. Use HTTPS outside loopback unless both services are on an isolated, trusted container network.

## Optional desktop pairing

For OrbitRun 1.6.0 Preview 2, get the Windows client from [EMIMAP 0.5.1 Preview 1](https://github.com/YuanYcc/EMIMAP/releases/tag/v0.5.1-preview.1). [EMIMAP Preview 2](https://github.com/YuanYcc/EMIMAP/releases/tag/v0.5.1-preview.2) updates the server and retains the same client.

In OrbitRun Desktop, turn on EMIMAP access above the Agent list. Confirm read-only pairing in the EMIMAP desktop console. Both programs must run under the same OS account. The [platform guide](platforms.md) explains manual reservations and revocation.

The desktop listener binds to IPv4 loopback. The permission is off by default and persists locally. A fresh per-run secret goes into the private desktop profile only while enabled. Signed requests and authenticated responses use a separate path with a narrow set of quota and queue operations. Revoking permission invalidates the active secret. Keep the profile out of shared folders and treat other programs running under the same OS account as trusted. Disconnect in EMIMAP too if it should not reconnect on a later grant.

The desktop channel is independent of the server configuration below. No admin password or API token needs to be passed to the EMIMAP renderer. The connection does not allow agent execution.

## Read paths

All paths below use the existing dashboard authentication, except the public health probe. Use Basic credentials on the server, never in the browser or URL. Send `X-Requested-With: EMIMAP` on writes. Responses with user data use `Cache-Control: private, no-store`.

| Path | Meaning |
| --- | --- |
| `GET /api/v1/health` | Checks liveness only. Does not authenticate a user or confirm quota availability. |
| `GET /api/v1/agents?view=summary` | Reports tools without the detection evidence path. Stored Codex and Anthropic windows may include `five_hour` and `seven_day` under `windows`, each with its own `observed_at`, `remaining_percent`, `fresh` and optional `resets_at`. A missing window stays unknown. |
| `GET /api/v1/quota?provider=codex&quota=five_hour` | Supplies the 5-hour reset reference and latest observation time. A usable reference has `reset: "known"`, `fresh: true` and a future reset. The optional `task_cost_bps` on quota and agent reads is an integer from 0 to 10000. Legacy `task_cost` remains in percentage points (0 to 100). /quota also accepts `weekly_cost_bps` or legacy `weekly_cost`. Do not supply both forms for the same window. |
| `GET /api/v1/queue?view=summary` | Returns up to 40 latest jobs, oldest first, with `total` and `idempotency_key: true`. Command lines, output, authorization flags and CLI identifiers are omitted. Invalid project labels are masked. Check `reason_code` for blocked jobs. |

A current sample must be at most 15 minutes old, at or before now, within 0 to 100 percent used and have a known future reset. All named windows use the account of the newest primary reading. Forecasts use observations for the same account and reset cycle and need at least four usable samples. The queue uses the Codex five-hour window and allocates fractions of the remaining capacity by priority. A 1% usage reading leaves 99%. The API reads stored samples without asking providers to poll.

### Units are part of the API contract

For new read integrations prefer integer basis points (bps): 1 bps = 0.01 percentage points. Legacy read clients are unchanged. Queue writes still use fractions; convert deliberately at that boundary.

| Intended fraction of a window | Read `task_cost_bps` | Legacy read `task_cost` | Legacy queue cost/reservation fraction |
| --- | ---: | ---: | ---: |
| 0.5% | 50 | 0.5 | 0.005 |
| 50% | 5000 | 50 | 0.5 |

For example, `GET /api/v1/quota?provider=codex&quota=five_hour&task_cost_bps=50&weekly_cost_bps=5000`. Do **not** copy `task_cost=0.5` from a GET URL into a POST expecting the same amount. Bps aliases are read/estimate inputs only, not a new queue-write API.

## Manual writes

The queue is [experimental](EXPERIMENTAL.md) and requires a file-backed database. Enabling `ONWATCH_EXPERIMENTAL=1` opts into the full experimental feature set. `POST /api/v1/queue?view=summary` accepts JSON, including a manual reservation like the following. The timestamp is an example. Use the latest confirmed reset or omit it to register a blocked entry.

```json
{
  "mode": "manual",
  "project": "Local review",
  "task_type": "review",
  "priority": 3,
  "reserved": 0.1,
  "min_remaining": 0.3,
  "resets_at": "2031-01-15T12:00:00Z"
}
```

- Queue fields `reserved`, `task_cost`, `budget` and `min_remaining` use fractions in 0 to 1. The existing queue defaults `min_remaining` to 0.95 when omitted or zero.
- Use one canonical lowercase UUID v4 as `Idempotency-Key` per reservation. Keyed writes require explicit manual mode and do not allow budget changes or unknown fields. They cannot authorize a job or provide commands.
- A successful keyed summary write returns HTTP 200 with a `receipt` whose `id` is `manual-<uuid>` and whose status reflects the queue decision when rendered. A blocked entry has still been saved. No commands are run.
- The key is persisted as the job ID. Retrying the same key with the same fields returns the stored job, even after restart or when outside the most recent 40 jobs. Reusing the key with different fields returns HTTP 409. Removing or changing the queue removes this guarantee.
- After an ambiguous network result, check the queue before trying again. Clients using an older endpoint without `idempotency_key` should avoid automatic retries. The unsummarized API remains available for the existing dashboard.

## Queue storage and checks

The CLI and HTTP service coordinate edits to the same `queue.json` through a stable sibling `.lock` file and a bounded OS lock. A save writes a unique temporary file in the same directory, syncs and closes it, then renames it over the queue. Use a local filesystem supporting file locking and atomic rename. Keep the lock file in place, and upgrade every writer. Legacy writers and manual edits do not acquire this lock.

Run `./app.sh --test` for the Go regression tests, including concurrent writes, duplicate requests, missing resets, stale data, account isolation and threshold boundaries. The optional EMIMAP integration runner also launches the actual binaries with temporary homes, an isolated SQLite fixture and loopback ports. Its `--stress` mode submits 24 CLI writes and 24 pairs of repeated HTTP writes with eight concurrent workers and expects 48 unique jobs.
