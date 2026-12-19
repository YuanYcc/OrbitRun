# Legacy conditional HTTP handoff (retired)

Starting with v1.4.2, no setting, including experimental mode, re-enables the legacy HTTP provider-URL relay. The authenticated old auto-rule and auto-event endpoints return HTTP 410; an old producer bearer token no longer grants access. The retired endpoints never read or update a stored rule or reveal old tokens, rules, or results. An old rule never becomes a new authorization.

Remove obsolete build hooks that invoke tools/milestone/notify.py, and remove the old producer token from your own local secret store. The shipped script now refuses without opening the event, using the token, or opening a connection. Do not retry the old delivery. If a request was sent by an older version without a confirmed result, check the destination independently before sending new work.

Use [reviewed manual handoff](architecture/manual-handoff-acceptance.zh-CN.md) to prepare and move approved text yourself. A separately configured and explicitly confirmed API transfer is not automatic continuation. The new onwatch handoff relay CLI development workflow is separate; local fixture success does not prove live-provider availability or migrate previous authorizations.

For the replacement workflow, see the [1.4.2 continuation guide (Chinese)](architecture/V1.4.2-automatic-continuation.zh-CN.md). Author exact, expiring provider plans and run hypothetical, typed trigger previews from the desktop Handoff page. The separate offline exercise demonstrates a durable two-agent transfer and verified stop. Live provider execution is unavailable until a supported endpoint satisfies the identity, stop/lookup and enforceable budget contracts; a working manual API route is not such a contract.

Local same-machine Git/state verification (no dispatch): [private task checkpoint](LOCAL-TASK-CHECKPOINT.md).
