# OrbitRun: make switching agents less painful

## First release: one workflow people can try in five minutes

1. **Decide:** compare the recorded quota and reset windows of tools the user already runs. Old or missing data is unknown, not a green check.
2. **Prepare:** open the handoff workbench, choose Codex, Claude Code, Gemini, or another agent, and review a short note: goal, changes and checks, next step.
3. **Continue:** paste the reviewed note into the official agent. It must re-check its workspace and permissions. OrbitRun does not copy session state, assume tool access transfers, start tasks, or send notes in the background.

The pain is documented in the public requests for [cross-platform context export](https://github.com/anthropics/claude-code/issues/107332) and [portable context across surfaces](https://github.com/anthropics/claude-code/issues/71630). These reports establish examples of demand, not that every vendor or current version has the same limitation. For the interface, use GitHub's [edit/review separation](https://docs.github.com/en/pull-requests/how-tos/review-pull-requests/reviewing-proposed-changes) and [Linear's Markdown copy](https://linear.app/docs/editor) as interaction references, not visual templates.

## Next: connections, not another chat shell

- Keep the basics dependable: connect a tracker, see the exact quota window and update time, compare, hand off, and recover cleanly from missing permissions or failed refreshes.
- Add opt-in OpenAI-compatible third-party endpoints with a local connection test and a separate provider profile. Keep keys scoped to the selected origin. Label the requested model, the endpoint's self-reported model, and observed behavior separately. No paid probes without explicit consent and a fixed call cap.
- Model identity is an estimate, not a proof. Start with official reference endpoints, repeated non-sensitive prompts and known false-positive controls. Math can be one signal, not proof or the only signal. Publish the probe version, reference set, tested variants, and error rates. Return **inconclusive** on unknown models, mixed routing, or sparse evidence. Do not scrape private weights or imply access to model parameters. [Behavioral output distributions research](https://arxiv.org/abs/2607.10252) illustrates that similarity has measurable error even in a controlled comparison.
- Publish a tagged, checksummed update after validation; users choose when to install it. Do not auto-update a private fork to upstream binaries.

Suggested user-facing copy: **For major new models, we aim to update detection profiles within 5–7 business days after a usable reference endpoint becomes available. Coverage may take longer if results are inconclusive. Install the newer OrbitRun release when the change is listed in its release notes.** This is a target, not a guarantee or a promise that every new model is supported.

OrbitRun's own agent is secondary; preserve users' control over the official tools they already trust.
