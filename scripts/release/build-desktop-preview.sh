#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
cd "$(dirname "$0")/../.."
version=$(<VERSION)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-(dev|preview\.[1-9][0-9]*))?$ ]]
output=${1:?supply an output directory}
source_commit=$(git rev-parse --verify HEAD)
source_state=clean
if [[ -n "$(git status --porcelain --untracked-files=normal)" ]]; then
  if [[ "${ORBITRUN_ALLOW_DIRTY_PREVIEW:-0}" != 1 ]]; then
    echo "Refusing to label a dirty checkout as release source. Use a clean commit or ORBITRUN_ALLOW_DIRTY_PREVIEW=1 for a private local build." >&2
    exit 2
  fi
  source_state=dirty
fi
mkdir -p "$output"
output=$(cd "$output" && pwd)
tag="v$version"
label="$tag"
if [[ -n "${ORBITRUN_TEST_VERSION:-}" ]]; then
  [[ $ORBITRUN_TEST_VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+-(dev|preview\.[1-9][0-9]*)$ ]]
  if [[ $version == *-* && $ORBITRUN_TEST_VERSION != "$version" ]]; then
    echo "Preview override does not match VERSION." >&2; exit 2
  fi
  label="v$ORBITRUN_TEST_VERSION"
fi
if [[ $source_state == dirty ]]; then label="$label-local-unverified"; fi
linux="OrbitRun-${label}-Linux-x64.tar.gz"
windows="OrbitRun-${label}-Windows-x64.zip"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
platforms=(Linux Windows)
case "${ORBITRUN_PLATFORM:-all}" in
  all) ;;
  Linux|Windows) platforms=("$ORBITRUN_PLATFORM") ;;
  *) echo "ORBITRUN_PLATFORM must be all, Linux, or Windows" >&2; exit 2 ;;
esac
build_version=${label#v}
assets=()
for platform in "${platforms[@]}"; do
  target="$scratch/$platform/OrbitRun"
  mkdir -p "$target/examples" "$target/optional/dsh-wallet"
  cp docs/integrations/deepseek-harness/{README.md,README.zh-CN.md,MANAGED.md,wallet-overlay.yml,wallet.mjs} "$target/optional/dsh-wallet/"
  mkdir -p "$target/docs/media" "$target/docs/screenshots"
  cp docs/{platforms,emimap,EXPERIMENTAL}.md "$target/docs/"
  cp docs/screenshots/{reset-planner,quota-comparison}.png "$target/docs/screenshots/"
  cp docs/media/{platform-center.webp,orbitrun-logo.svg,orbitrun-preview2-linux.webp} "$target/docs/media/"
  cp LICENSE LICENSE-GPL-3.0 README.md README.zh-CN.md CHANGELOG.md "$target/"
  if [[ -f THIRD_PARTY_NOTICES.md ]]; then cp THIRD_PARTY_NOTICES.md "$target/"; fi
  if [[ -f "docs/RELEASE-$tag.md" ]]; then cp "docs/RELEASE-$tag.md" "$target/"; fi
  if [[ $label != "$tag" && -f "docs/RELEASE-$label.md" ]]; then cp "docs/RELEASE-$label.md" "$target/"; fi
  if [[ -f docs/pets/LINUX-X11.zh-CN.md ]]; then cp docs/pets/LINUX-X11.zh-CN.md "$target/"; fi
  cp tests/fixtures/pets/Orbit-Bot.opet "$target/examples/"
  if [[ -f tests/testdata/manual-handoff/source.jsonl ]]; then
    cp tests/testdata/manual-handoff/source.jsonl "$target/examples/manual-handoff-source.jsonl"
    cp docs/architecture/manual-handoff-acceptance.zh-CN.md "$target/examples/MANUAL-HANDOFF-TEST.zh-CN.md"
  fi
  if [[ $source_state == clean ]]; then
    printf 'Version: %s\nSource commit: %s\nSource state: clean\n' "$label" "$source_commit" > "$target/BUILD.txt"
  else
    printf 'Version: %s\nBase commit only: %s\nSource state: dirty (private local build, do not publish)\n' "$label" "$source_commit" > "$target/BUILD.txt"
  fi
  if [[ $version == *-* || -n "${ORBITRUN_TEST_VERSION:-}" ]]; then
    printf 'Status: Preview build, not a stable release.\n' >> "$target/BUILD.txt"
  fi
  if [[ $platform == Linux ]]; then
    [[ "$(go env GOHOSTOS)" == linux && "$(go env GOHOSTARCH)" == amd64 ]]
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -buildvcs=true -trimpath -tags orbitdesktop -ldflags "-X main.version=$build_version" -o "$target/OrbitRun" ./cmd/onwatch
    "$target/OrbitRun" --version | grep -F "$label"
    assets+=("$linux")
    tar -czf "$output/$linux" -C "$scratch/$platform" OrbitRun
  else
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=true -trimpath -tags orbitdesktop -ldflags "-H windowsgui -X main.version=$build_version" -o "$target/OrbitRun.exe" ./cmd/onwatch
    (cd "$scratch/$platform" && zip -q -r "$output/$windows" OrbitRun)
    unzip -tq "$output/$windows"
    assets+=("$windows")
  fi
done
(cd "$output" && sha256sum "${assets[@]}" > SHA256SUMS && sha256sum -c SHA256SUMS)
