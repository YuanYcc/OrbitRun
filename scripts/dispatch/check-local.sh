#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# No installation/login, no provider request, no prompt, no token/config/session reads.
set -eu
probe() {
 if command -v "$1" >/dev/null 2>&1; then
   printf '%s: visible on PATH (NOT proof of account, CLI contract, quota or billing)\n' "$1"
 else printf '%s: MISSING\n' "$1"; fi
}
printf 'OS: ';uname -sm
probe codex;probe claude
printf '%s\n' 'No live provider was contacted. A configured, evidence-backed account/workspace registry and explicit per-call approval are still required.'
