#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
binary=$(realpath "${1:?path to OrbitRun binary}")
d=$(mktemp -d)
p=""
cleanup(){ if [[ -n "$p" ]]; then kill "$p" 2>/dev/null || true; wait "$p" 2>/dev/null || true; fi; rm -rf -- "$d"; }
trap cleanup EXIT
mkdir "$d/home"
port=43971
base="http://127.0.0.1:$port"
pass="disposable-only-${RANDOM}-${RANDOM}-preview"
env -i PATH="$PATH" HOME="$d/home" ONWATCH_HOST=127.0.0.1 ONWATCH_PORT="$port" ONWATCH_ADMIN_USER=admin ONWATCH_ADMIN_PASS="$pass" "$binary" --debugstdout --db "$d/local.db" >"$d/service.log" 2>&1 &
p=$!
healthy=0
for _ in $(seq 1 30); do
  if curl --noproxy '*' -fsS --max-time 2 "$base/api/v1/health" -o "$d/health.json" 2>/dev/null; then healthy=1; break; fi
  kill -0 "$p" 2>/dev/null || break
  sleep 1
done
if [[ "$healthy" != 1 ]]; then echo 'Local service did not start'; exit 1; fi
python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))["ok"] is True' "$d/health.json"
curl --noproxy '*' -fsS --max-time 5 --data-urlencode 'username=admin' --data-urlencode "password=$pass" -c "$d/session" "$base/login" -o /dev/null
curl --noproxy '*' -fsS --max-time 5 -b "$d/session" "$base/" -o "$d/dashboard.html"
for marker in handoff-workbench agent-min-remaining appearance-dialog; do grep -Fq "$marker" "$d/dashboard.html"; done
curl --noproxy '*' -fsS --max-time 5 -b "$d/session" "$base/settings" -o "$d/settings.html"
grep -Fq 'id="pet-studio"' "$d/settings.html"
grep -Fq 'href="https://github.com/YuanYcc/OrbitRun/releases/download/pet-pack-v1.0.0/OrbitRun-Desktop-Pets-HD.zip" data-pet-download data-i18n="wallet.petDownload"' "$d/settings.html"
grep -Fq '/static/pet-studio.js?v=' "$d/settings.html"
for asset in handoff.js handoff.css appearance.js pet-studio.js; do curl --noproxy '*' -fsS --max-time 5 "$base/static/$asset" -o /dev/null; done
curl --noproxy '*' -fsS --max-time 5 -b "$d/session" "$base/api/v1/agents" -o "$d/agents.json"
python3 -c 'import json,sys; rows=json.load(open(sys.argv[1]))["agents"]; assert rows and all("remaining_percent" not in row for row in rows)' "$d/agents.json"
printf 'Goal: verify a sample import.\nVerified: local parser fixture.\nNext: review the output.\n' >"$d/notes.md"
"$binary" handoff export --task-file "$d/notes.md" --out "$d/packet"
"$binary" handoff brief --in "$d/packet" --to claude > "$d/brief.md"
grep -Fq 'Receiving agent: Claude Code' "$d/brief.md"
grep -Fq 'Verified: local parser fixture.' "$d/brief.md"
echo 'PASS: native Linux startup, sign-in, dashboard, unknown quota, local handoff.'
