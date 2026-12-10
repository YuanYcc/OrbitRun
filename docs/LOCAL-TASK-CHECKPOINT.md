# Private task checkpoint (local Git, no dispatch)

An OrbitRun relay **draft** has a durable random task ID. Use that exact ID across restarts. These local commands record where work stopped; they do not start Codex, send data to another provider, supervise a process, or approve any calls.

**Save** at the root of your own trusted, local checkout, using the same private state directory as the draft. Put the notes and SQLite state **outside** the checkout.

    onwatch handoff relay checkpoint-save --state-dir STATE --id TASK --workspace ABS_GIT_ROOT --notes notes.json

Example notes (all lists are required; use an empty list for “none reported”):

```json
{
  "acceptance":["Unchanged tests pass; input spans are not mutated."],
  "currentGoal":"Merge overlapping intervals",
  "results":["Implemented reversed-span validation"],
  "pending":["Implement interval union"],
  "tests":["go test ./... still fails on overlapping intervals"],
  "knownIssues":["Nonempty input still returns not implemented"],
  "decisions":["Do not modify acceptance tests"],
  "next":"Inspect elapsed.go and complete the union operation"
}
```

**After restart**, use the digest returned by save. A check reports only the task ID, digest, saved change count and reason. Even an exact match does **not** authorize dispatch. If a source stop is unknown, keep its original run under observation; do not send it again.

    onwatch handoff relay checkpoint-check --state-dir STATE --id TASK --workspace ABS_GIT_ROOT --digest CHECKPOINT

Use `checkpoint-inspect` instead of `checkpoint-check` **only to show the private record locally** once it matches. It includes the requirement, intended route, reported notes, branch/HEAD, changed relative paths, recorded run/stop observations, local grant proofs and declared caps. Operator-reported progress/tests are not independently verified runtime results. A declared cap is not an enforced provider spending limit. A stopped fixture is not a stopped native session. The ordinary cross-agent export is unchanged and never includes this private record. Do not paste its contents into a provider on someone else's behalf.

### What matches

- First save binds the task to its physical Git root and administrative directory. Switching clones, including an identical clone at the same path, is rejected. The same task cannot be rebound to a different checkout.
- Verifies branch/detached HEAD, commit, index entries and SHA-256 of the **raw on-disk bytes** of tracked and nonignored untracked regular files. Moving HEAD, staging an edit, or editing the same dirty file again invalidates the checkpoint. Git clean filters and external diffs are not run. CRLF or smudge transformations can therefore appear as raw-byte changes even when Git would display “clean.”
- Rechecks the ledger's task phase, run, grants, revocation, intended routes and budget ceilings. A changed ledger requires a new local checkpoint; an expired grant does not renew. No absolute checkout path, diff, raw file content, or model transcript is saved by workspace inspection. The local SHA-256 is an integrity check, not a signature or remote acknowledgment.
- Intentionally limited: Git must be installed locally, the repo must have a commit, and the selected directory must be its root. Gitignored untracked files and files outside the checkout are **not covered**. Linked/special content, unresolved index stages, sensitive-looking names, or over-limit repositories refuse capture rather than silently saving a partial tree. Bounds: 4,096 paths; 8 MiB per file, 64 MiB total per scan; 128 changed paths; 16 captures/task and 1,024/ledger. No files, Git refs or index entries are restored or modified. A check is not a filesystem lock: native launch gates still need a separately authorized workspace reservation and source-stop receipt.
