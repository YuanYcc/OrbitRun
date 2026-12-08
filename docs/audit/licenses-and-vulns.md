# Licenses and vulnerabilities

## Project license

`LICENSE` is the GNU General Public License v3. It was not replaced. The
import commit keeps it at the root. GPL-3.0 is compatible with the MIT, BSD,
and Apache-2.0 dependencies checked below. No dependency license was found
that would forbid shipping this derivative.

## Dependency licenses

`go-licenses` was not run. The check that was run reads the `LICENSE` file
shipped in the module cache for direct modules present after `go build`.

| Module | File header |
| --- | --- |
| github.com/aymanbagabas/go-pty v0.2.3 | MIT-style grant |
| github.com/joho/godotenv v1.5.1 | MIT-style grant (`LICENCE`) |
| github.com/mattn/go-isatty v0.0.22 | MIT-style grant |
| github.com/prometheus/client_golang v1.23.2 | Apache License 2.0 |
| github.com/steipete/sweetcookie v0.0.2 | MIT-style grant |
| github.com/google/uuid v1.6.0 | BSD-style (Google copyright, redistribution conditions) |
| golang.org/x/crypto v0.53.0 | BSD-style (Go Authors) |
| golang.org/x/sys v0.46.0 | BSD-style, same family as x/crypto |
| modernc.org/sqlite v1.53.0 | BSD-style |
| github.com/godbus/dbus/v5 v5.2.2 | BSD-style |
| github.com/zalando/go-keyring v0.2.8 | MIT-style grant |

`fyne.io/systray`, `github.com/jchv/go-webview2`, `github.com/pkg/browser`, and
`github.com/danieljoos/wincred` were not present as unpacked directories under
the names this script tried, so their headers were not read. They are upstream
dependencies, not Phase 1 additions. A later pass should run `go-licenses csv`
once that tool builds with the Go version in `go.mod`.

## govulncheck

Command: `govulncheck ./...` with golang.org/x/vuln v1.10.0, on 2026-12-08.
Exit code 3.

The scanner reported:

- 33 vulnerabilities in the Go 1.25.7 standard library that this code reaches,
  including `net/http`, `crypto/x509`, `crypto/tls`, `html/template`,
  `net/url`, `net/textproto`, `encoding/asn1`, and `net`.
- 9 vulnerabilities in imported packages and 8 in required modules that the
  scanner says this code does not appear to call.

The highest fixed-in lines are Go 1.26.11 (`GO-2026-6859`, HTTP/1
`MaxBytesReader` header race) and Go 1.26.10 (`GO-2026-6809`, distrusted
intermediate certificates). `go.mod` still says `go 1.25.7`, which is the
version upstream requires. Phase 1 did not bump the toolchain, because that
is an upstream-wide change and several fixes land only in 1.26 while others
are fixed in later 1.25 patch releases (for example `net/url` in 1.25.8 and
1.25.13). Moving the build to a current 1.25 patch or to 1.26 is the
remediation. It is recorded as open in [archived handoff](../maintenance/HANDOFF.md), not as done.

No vulnerability was silenced, and no dependency was upgraded in this phase.
