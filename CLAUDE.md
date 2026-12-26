# OrbitRun

Go CLI for AI quota tracking. Polls 21 providers → SQLite → Material Design 3 dashboard.

## Task

Background daemon (<50MB RAM) tracking: Anthropic, Synthetic, Z.ai, Copilot, Codex, MiniMax, Antigravity, Gemini, Cursor, Kimi Code, Grok, Moonshot, DeepSeek, OpenRouter, OpenCode Go, Ollama Cloud, Muse, Command Code, Mistral, Zenmux, Alibaba Token Plan.

## Code Map

```
cmd/onwatch/
├── main.go, cli.go         # Startup sequence and CLI dispatch
├── runtime_config.go       # Configuration and provider detection
├── database.go             # Database location and startup migrations
├── provider_*.go           # Clients, trackers, polling, notifications and agent factories
├── dashboard_server.go     # Handler dependencies and trusted proxy configuration
├── service_lifecycle.go    # Start, readiness, maintenance and graceful shutdown
└── daemon.go, process.go   # Subprocesses and PID ownership
internal/
├── api/                    # HTTP clients + types per provider
│   └── {provider}_client.go, {provider}_types.go
├── store/                  # SQLite persistence per provider
│   └── store.go (schema), {provider}_store.go
├── tracker/                # Poll orchestration per provider
├── agent/                  # Background polling agents
├── web/                    # Dashboard server
│   ├── handlers.go         # Handler dependencies and wiring
│   ├── *_handlers.go       # HTTP endpoints grouped by feature and provider
│   ├── frontend/           # Dashboard JS source (ES modules); edit these
│   ├── static/             # Embedded JS/CSS (embed.FS); app.js is generated from frontend/
│   └── templates/          # HTML templates
├── config/                 # Config + container detection
└── notify/                 # Email + push notifications
```

## Objectives

1. **TDD-first**: Test → fail → implement → pass
2. **RAM-bounded**: 40MB limit, single SQLite conn, lean HTTP
3. **Single binary**: All assets via `embed.FS`

## Operations

**Always use `app.sh` for build and test - never run `go build` or `go test` directly.**

```bash
./app.sh --build            # Build production binary
./app.sh --test             # Run Go tests with race detection and coverage
./app.sh --test-frontend    # Run the dashboard JS tests (vitest; opt-in, needs node)
./app.sh --smoke            # Quick validation: vet + build check + short tests
go test -race ./... && go vet ./...   # Pre-commit (mandatory for Go)
```

**Nix (alternative to app.sh, for build + dev shell):**

```bash
nix build .#onwatch         # Pure-Go static binary -> ./result/bin/onwatch
nix run .#onwatch           # Build + run
nix develop                 # Shell with go/gopls/gotools/gofumpt (or `direnv allow`)
```

On `go.sum` changes, update `vendorHash` in `flake.nix` (run `nix build .#onwatch`, paste the `got: sha256-...` from the error, or run `tools/nix-vendor-hash.sh --write`, which needs podman or docker but not nix). Flake tracks `nixos-unstable` because `go.mod` requires Go >= 1.25.7.

**JS tests (vitest + happy-dom)**

Dashboard JS tests run under vitest from `internal/web/frontend/`, next to the modules they import (`test/*.test.js`). New frontend tests go there, and the older node-driven Go tests (the ones that use `runNodeScript`) should be migrated to it as they are touched.

> [!NOTE]
> Node is only needed to run these tests, never to build: esbuild is a Go tool, so `./app.sh --build` and `--generate` need no node.

```bash
cd internal/web/frontend && npm ci --ignore-scripts   # once, and when package-lock.json changes
npm test                             # vitest run
```

The Go pre-commit line above no longer covers these tests, so run `./app.sh --test-frontend` (or `--release`, which runs them too) when touching `internal/web/frontend/`. They are opt-in on purpose: `--test` stays Go only because npm runs as the developer, with access to the Keychain, `~/.claude` and provider API keys. `internal/web/frontend/.npmrc` sets `ignore-scripts=true` and CI installs with `npm ci --ignore-scripts`. `--test-frontend` fails clearly when npm is missing or node is older than 22.12 (the floor of vitest 5); CI runs them in the `Frontend tests` job on node 24. Import dashboard functions by name from their owning ES modules in tests. Keep shared dashboard state in `state.js`, HTTP and request caching in `api/`, and cross-page event binding in `events.js`. The production bundle does not publish test functions or State as globals. Browser fixtures that need the renderer API install `window.onOrbitRunTestReady` before the page loads. Use DOM text and attribute APIs for data. Escape dynamic template text and quoted attributes with `escapeHTML` from `dom.js` before handing assembled markup to `renderMarkup`. Run `./app.sh --generate` and commit `static/app.js` with source changes. The tests check the module graph and HTML writes. They run in vitest's `vmThreads` pool, so each file gets a fresh vm context: don't compare Node built-ins across the realm boundary (`instanceof Error` / `Array`), and `vmMemoryLimit` is the knob if the run starts recycling workers.

## Guardrails

| Rule | Reason |
|------|--------|
| Never commit `.env`, `.db`, binaries | Security |
| Never log API keys | Security |
| Parameterized SQL only | Injection prevention |
| `context.Context` always | Leak prevention |
| `-race` before commit | Data race detection |
| `subtle.ConstantTimeCompare` for creds | Timing attacks |
| Bounded queries (cycles≤200, insights≤50) | Memory caps |

## Notes

**Adding a provider:**
1. `internal/api/{provider}_client.go` + `_types.go`
2. `internal/store/{provider}_store.go`
3. `internal/tracker/{provider}_tracker.go`
4. `internal/agent/{provider}_agent.go`
5. Add endpoints in `internal/web/<provider>_handlers.go` and wire routes in `internal/web/server.go`
6. Update dashboard JS in `internal/web/frontend/` (add a module, import it from `main.js`), then run `./app.sh --generate`; `static/app.js` is generated and committed, never edited by hand

**API Docs:** See `docs/` for provider-specific setup (COPILOT_SETUP.md, CODEX_SETUP.md, ANTIGRAVITY_SETUP.md, GEMINI_SETUP.md, CURSOR_SETUP.md, KIMI_SETUP.md, GROK_SETUP.md, MOONSHOT_SETUP.md, DEEPSEEK_SETUP.md, OPENCODE_SETUP.md, OLLAMA_SETUP.md, MUSE_SETUP.md, COMMANDCODE_SETUP.md, MISTRAL_SETUP.md, ZENMUX_SETUP.md, ALIBABA_SETUP.md), ANTHROPIC_ACCOUNTS.md for multiple Claude accounts (local logins read-only, profile accounts owned) and WEBHOOK_SETUP.md for outbound HTTP notifications

**Containers:** `IsDockerEnvironment()` in `config.go` detects Docker/K8s. Containers run foreground only.

**Release process (all 3 steps required):**
1. Update version in all 3 places:
   - `VERSION` file (the single source of truth, e.g. `2.11.42`)
   - `README.md` version badge text (`Version-v2.11.42`)
   - `README.md` version badge link (`/releases/tag/v2.11.42`)
2. Commit, push to main, and create a git tag (`git tag v2.11.42 && git push origin main --tags`)
3. Trigger the GitHub Actions release workflow: `gh workflow run release.yml -f tag=v2.11.42`
   - Do NOT use `gh release create` - the workflow handles release creation, cross-compilation (5 platforms), and binary uploads
   - Do NOT run `./app.sh --release` locally - the release must happen through the GitHub Actions pipeline

**Anthropic Rate Limit Bypass:** Anthropic's usage API has aggressive rate limits (~5 requests per token, then 429 for ~5 min). onWatch bypasses this by refreshing the OAuth token when rate limited - each new access token gets a fresh rate limit window. Implementation details:
- `internal/agent/anthropic_agent.go`: Detects 429, calls `RefreshAnthropicToken`, saves new tokens, retries
- `internal/api/anthropic_oauth.go`: OAuth token refresh endpoint (`platform.claude.com/v1/oauth/token`). Sends a `claude-cli/<version> (external, cli)` User-Agent - the endpoint 429s every `claude-code/2.1.x` UA before reading the token. Both Anthropic clients share `claudeCodeVersion`; bump it with new Claude Code releases, along with the literal UAs in `anthropic_client_test.go` and `anthropic_oauth_request_test.go` ([issue #145](https://github.com/onllm-dev/onWatch/issues/145))
- `internal/api/anthropic_token_unix.go`: Writes to macOS Keychain + file for persistence
- `internal/api/anthropic_token_windows.go`: Writes to credentials file
- Refresh tokens are one-time use (OAuth rotation) - MUST save new refresh token after each refresh
- See: [issue #16](https://github.com/onllm-dev/onWatch/issues/16), [anthropics/claude-code#31021](https://github.com/anthropics/claude-code/issues/31021)

## Style

- Use `-` (hyphen) instead of `—` (em dash) in all text
