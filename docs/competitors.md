# Competitors and the signature work

Checked on 2026-12-08 from public GitHub issues and project descriptions.
The point of the pass is the gap a person would switch for, not a feature grid.

## What already exists

**onWatch** (this upstream, about 782 stars) already polls many providers into
SQLite and a local dashboard. It has history, reset rows, multi-account for
several providers, bcrypt, Anthropic token rotation, and per-provider backoff
in the agents that grew up around rate limits. A reskin of that dashboard does
not give anyone a reason to move.

**CodexBar** (steipete/CodexBar) is the macOS menu-bar meter people actually
live in. Public issues show the demand clearly:

- #1185, closed as implemented: show the reset time in the menu bar, because
  a percentage does not say when the plan can be used again. A follow-up asked
  for percentage and reset together (`S: 20% 2h5m`).
- #249, closed as implemented: absolute local date and time, not only
  "resets in 2h".
- #263, still open when searched: notify when a quota that is currently empty
  resets, so the person can use the agent again.
- #2871: Z.ai's reset clock displayed a 10-hour window for a 5-hour plan. The
  maintainer's fix omitted impossible timestamps and refused to guess which
  field was authoritative without a full payload.
- #2477, closed without building it: do not send a priming request to start a
  weekly timer the provider did not start. A made-up clock is worse than no clock.

**ccusage** and the other Claude Code log readers answer a different question:
what did this repository spend, from local JSONL, after the fact. They do not
know the subscription window's reset, and they do not decide whether the next
task fits.

**Session ledgers** such as onembyte/purser (macOS, Claude Code transcripts)
and **spend gates** such as ROAI Purser and Agent Budget cap or price calls.
They are proxies or log browsers. They are not a local history of the
subscription window plus a handoff to another agent.

**Menu-bar apps** stop at the Mac. onWatch issue #39 asks for a small Windows
agent because remote Docker cannot see local Codex tokens. Pull request #72
is still open on Windows service logging. That demand is real. This run did
not ship a Windows tray, because it could not be executed here and upstream
already has a tray build tag.

## The three gaps worth being known for

1. **A task decision, not another gauge.** People can see "72% of the 5-hour
   window". They cannot ask "this task usually costs about 8% of the window;
   will it finish before the reset?" CodexBar's own maintainer refused to
   invent a clock. The missing piece is a forecast that uses samples the
   machine already stored, shows its residual, and says `unknown` when the
   limit or the reset is missing. That is `onwatch sounding fit`. It is
   ordinary least squares. It does not call a model.

2. **A handoff that can cross a provider without carrying the login.** When
   one window is exhausted, the work dies in that agent's transcript. Nobody
   in this set writes a package another agent can verify, with a budget
   section and a hard stop when the package contains a token. That is
   `onwatch handoff export`. Phase 1 packs the task, the forecast, and files
   the user names. It does not yet launch the next agent. Launching one would
   be a second product, and it would be a shell if it only printed a command.

3. **Reset-aware scheduling that will not spend a reset by itself.** Issue
   #152 and CodexBar #263 and #2477 are the same request from three angles:
   tell me when I can work again, and do not redeem or prime a window unless
   I opted in and the provider actually supports it. Phase 1 does not redeem
   anything. The forecast returns `unknown_reset` when the timestamp is
   missing or already past. A queue that waits until that timestamp and then
   starts a local command is the Phase 2 scheduler. It was not stubbed.

## What Phase 1 deliberately did not copy

Menu-bar percentages, more provider logos, and a new chart library. Upstream
already has those, and copying them would be the reskin this project has to
avoid.
