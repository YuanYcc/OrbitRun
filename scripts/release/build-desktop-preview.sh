#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
cd "$(dirname "$0")/../.."
version=$(<VERSION)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
output=${1:?supply an output directory}
mkdir -p "$output"
output=$(cd "$output" && pwd)
tag="v$version"
linux="OrbitRun-${tag}-Linux-x64.tar.gz"
windows="OrbitRun-${tag}-Windows-x64.zip"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
for platform in Linux Windows; do
  target="$scratch/$platform/OrbitRun"
  mkdir -p "$target/examples"
  cp LICENSE LICENSE-GPL-3.0 README.md README.zh-CN.md CHANGELOG.md "$target/"
  cp tests/fixtures/pets/Orbit-Bot.opet "$target/examples/"
  printf 'Version: %s\nSource commit: %s\n' "$tag" "$(git rev-parse HEAD)" > "$target/BUILD.txt"
  if [[ $platform == Linux ]]; then
    [[ "$(go env GOHOSTOS)" == linux && "$(go env GOHOSTARCH)" == amd64 ]]
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -tags orbitdesktop -ldflags "-X main.version=$version" -o "$target/OrbitRun" ./cmd/onwatch
    "$target/OrbitRun" --version | grep -F "v$version"
    tar -czf "$output/$linux" -C "$scratch/$platform" OrbitRun
  else
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags orbitdesktop -ldflags "-H windowsgui -X main.version=$version" -o "$target/OrbitRun.exe" ./cmd/onwatch
    (cd "$scratch/$platform" && zip -q -r "$output/$windows" OrbitRun)
    unzip -tq "$output/$windows"
  fi
done
(cd "$output" && sha256sum "$linux" "$windows" > SHA256SUMS && sha256sum -c SHA256SUMS)
