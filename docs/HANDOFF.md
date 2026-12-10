# Continue a task in a different agent

On the dashboard, open **Hand off to another agent**, choose a destination, fill the task notes, then review and copy. Nothing is sent automatically or saved by the handoff workbench. Once pasted into another service, its data rules apply. The browser blocks some recognizable credential formats; always review the text yourself.

For local packages:

```sh
orbitrun handoff export --task-file notes.md --out ./handoff-2026-12-08
orbitrun handoff brief --in ./handoff-2026-12-08 --to claude
```

The notes can list the goal, changed files by repo-relative name, checks run, and unresolved issues. The directory must be new. The preview verifies selected attachments without embedding them, revealing filenames, or automatically transferring access. The receiving tool should re-check what it can see and do. A hash verifies consistency with the manifest, not the sender's identity.
