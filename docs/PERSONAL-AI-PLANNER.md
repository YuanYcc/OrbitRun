# Personal AI planner (1.4.2 development line)

**Local, optional, suggestion-only.** Open the desktop **Dispatch workbench → Personal AI planner**. It starts off. Ordinary monitoring, draft creation, manual handoff and the scheduler do not require this feature, an API key or an AI provider.

## Use it

1. Select **Enable planner**. Pick an investigation, documentation, or comparison workflow. You can preview a goal split without creating any drafts. Alternatively, import a small **structured JSON proposal** supplied by your own model. The file is read in the browser; raw chats, files, commands, tool lists, budgets, account grants and provider URLs are not accepted. OrbitRun does not contact a model to generate that proposal.
2. In the normal workbench, create drafts with explicit platform, account, exact model, workspace, intended input and an expected-reply SHA-256 verifier. Return to the planner and select up to four equivalent drafts per step. Alternatives must commit to the same input, expected reply and workspace. Nothing else is authorized implicitly.
3. Select **Evaluate this proposal**. The page explains eligibility, holds, and the recommended exact choice. For eligible candidates you can inspect the quoted cost and the margin left in the tightest window after the conservative task estimate and reserve. Unknown totals are labelled unknown, not zero. Re-evaluate a saved plan at most twice; no automatic retries or relaxations.
4. Review the destinations and dependencies before checking the confirmation box. **Queue recommended drafts** requires a fresh, still-identical, fully admissible no-charge recommendation. **Queue my fixed choices offline** saves only the exact one-per-step drafts you explicitly selected; it does not certify permission, capability, quotas or billability. Both save an **unbound, non-running DAG** atomically in the existing queue. Execution still needs workspace binding, all normal gate checks and separate explicit run confirmation.
5. Reopen a plan to read progress. An enqueue receipt, process exit, model text, or “looks good” is not verification. A step is marked verified only after the existing dispatch verifier has completed it using its precommitted criterion and local native evidence. Failed work stops. Forgetting a plan removes the plan record, not queued or running tasks.

## What a recommender may return

Version 1 accepts 1–12 steps, with roles `analyze`, `compose`, `review`, `verify`. New node IDs can be `s1`–`s12`; shipped template labels are also valid. Context tokens are 1–1,000,000; priority is 0–100. Dependencies must exist in this proposal and cannot cycle; `independentOf` must name a direct prerequisite and requires a different exact model. The following **contains no user content, route or permission**:

```json
{
  "version": 1,
  "steps": [
    {"id":"s1","role":"analyze","contextTokens":1024,"priority":80},
    {"id":"s2","role":"review","dependsOn":["s1"],"independentOf":"s1","contextTokens":1024,"priority":50}
  ]
}
```

The same-origin desktop API is `/api/v1/personal-ai`. A proposal cannot set `policy.drafts`, enable a provider, run an executable or submit its own evidence. The authenticated local user binds separate existing draft IDs. No prompt, transcript, executable, environment, filesystem path or verifier digest is returned by this API. The sidecar stores only typed proposal fields, selected draft IDs, the bounded policy, report and approval fingerprint. The desktop UI defaults to a zero monetary budget. A separate positive metered estimate is **never** execution authority; the shipping native admission route requires included-only billing.

## Admission and integration boundary

- Reuses `dispatchplan`'s exact candidate/window/charge checks and the existing `dispatchqueue` transaction. For ranking, the host must prove exact platform, account, model, workspace/isolation and entitlements, capability, fresh windows, and **an exact-draft estimate** bound to the immutable input and verifier. The optional in-process `dispatchapp.PlanningQuoter` is local-cache-only. An installed CLI or configured API key alone is not a trusted binding. A host without these proofs gets an outline or explicit offline queue, **not a green recommendation**.
- Actual required context is at least the larger of the host's exact-draft estimate and the proposal's requested size. Unknown, future-dated, reset, or older-than-two-minutes evidence fails closed. A budget and estimated account-window usage are accumulated across the whole plan (including different models sharing an account). Rank eligible options deterministically by lower estimated charge, host preference, greater post-reserve margin and stable draft ID.
- Recommendations are advisory snapshots, not capacity reservations. Adoption checks the reviewed fingerprint again, and the runtime separately revalidates each run. No fallback model, no automatically enabled paid route, no unrestricted OS tools, no in-product external model inference or automatic repair loop is included here.
- At most 64 stored plans; remove an old record explicitly if full. A changed or stale review must be re-evaluated before adopting.
- The four-language planner has its own English / 简体中文 / 日本語 / 한국어 selector. This does not assert that the main dashboard has four complete translations.

## 中文快速上手

桌面端进入 **调度工作台 → 个人 AI 规划**，手动开启。可以先看目标拆分，也可以从文件导入你自己的模型给出的 JSON 步骤建议。然后自行勾选每一步允许使用的已有草稿。没有 API 或账户权限凭据时仍可规划、把自己指定的草稿离线入队；不会因此启动 Agent、传出聊天、替换模型或付费。只有目标、额度、能力和任务级估算都有可信证据才显示推荐，且建议入队前要重新核对。终态由原队列的预设验收条件决定，不把「已提交」写成「成功」。

## Offline verification

Run `./app.sh --test-personal-ai` for the focused race suite. To exercise real Chromium controls against the authenticated, loopback-only synthetic desktop fixture, additionally set `ORBITRUN_PERSONAL_AI_BROWSER` to a local Chromium executable (Python Playwright required). `ORBITRUN_PERSONAL_AI_EVIDENCE` optionally names an existing directory for screenshots. No provider access, real accounts, native Windows testing or model charges are part of that fixture.

### 用已有 Agent 帮一个步骤排序（可选）

在桌面「个人 AI 规划」保存一个方案。如果某个步骤有至少两个已授权、
当前符合条件且无需付费回退的候选，会显示「请现有 AI 排序」。选步骤，
可填写脱敏的任务概要，然后生成提示词。自行复制到已有 Agent，
将返回的 JSON（如 `{"order":[2,1]}`）贴回核对。

提示词只包含角色、候选的临时编号、平台和模型，另加你自己输入的脱敏概要。
不会自动传输，也不含账号、路径、任务原文、内部标识、权限或额度。
重新核对时只接受完整的候选编号排序；方案、额度或权限证据变化导致
原有评估失效时，需先重新评估。模型排序作为对照建议，不改默认推荐、
不改队列，也不能授权、启动或付费。缺少可信的候选和任务估算时不显示该入口。
