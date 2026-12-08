#!/bin/sh
# Smoke-check a built APK without an emulator. An APK is a zip.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
fail=0
for apk in "$root"/app/build/outputs/apk/debug/app-debug.apk "$root"/app/build/outputs/apk/release/app-release.apk; do
  if [ ! -f "$apk" ]; then
    echo "missing $apk"
    fail=1
    continue
  fi
  python3 - "$apk" <<'PY'
import sys, zipfile
path = sys.argv[1]
z = zipfile.ZipFile(path)
names = set(z.namelist())
need = ["AndroidManifest.xml", "classes.dex"]
missing = [n for n in need if n not in names]
if missing:
    raise SystemExit(f"{path} missing {missing}")
print(f"ok {path} ({len(names)} entries)")
PY
done
exit "$fail"
