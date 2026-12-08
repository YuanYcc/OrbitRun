# Upstream baseline

Measured on 2026-12-08 on this Linux machine, from onWatch v2.15.0
(`c922db6a`, tag `v2.15.0`, identical to `upstream/main`). Go 1.25.7 was
installed under `$HOME/sdk/go` because the image's default Go was 1.22.2 and
`go.mod` requires 1.25.7.

The baseline binary is `go build -o /tmp/onwatch-baseline ./cmd/onwatch`
with no `-ldflags`, so it prints `onWatch vdev`.

| Measurement | Result |
| --- | --- |
| Build, including module download | 26.0 s |
| Binary size | 32,732,551 bytes, ELF x86-64, not stripped |
| `version` wall time | 0.0068 s |
| `version` max RSS | 15,512 KB |
| `status` with no daemon | 0.0052 s, exit 0, "onwatch is not running", 16,024 KB |
| `help` | 0.0049 s, 15,576 KB |

The same command after the Phase 1 code was added produced a 32,910,527 byte
binary. `version` took 0.0050 s and 15,956 KB. The added code is about 178 KB
on this unstripped build.

A full `go test -race ./...` of upstream was not finished in this run. Upstream
issue #154 records that its author ran `go test -race ./...` with 4,754 tests
passing on an older branch. What this run executed is in
[PROGRESS.md](../maintenance/PROGRESS.md). `go test -count=1 ./internal/store` on the
Phase 1 tree passed in 12.2 s, which includes the existing store tests plus the
new history reader.

Upstream advertises a 40 MiB soft memory limit in `cmd/onwatch/main.go`
(`debug.SetMemoryLimit(40 * 1024 * 1024)`). The `version` and `status`
commands exit before that path. A long-running daemon was not left polling
live provider APIs, because this run has no account credentials and was not
going to spend quota.
