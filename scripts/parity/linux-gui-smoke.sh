#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Run with xvfb-run on an isolated Linux X11 display; observe native window only.
set -euo pipefail
umask 077
[[ $# = 2 && $2 =~ ^[a-f0-9]{40}$ ]] || { echo 'usage: linux-gui-smoke.sh BINARY EXACT_SOURCE_SHA' >&2; exit 2; }
binary=$(realpath -e -- "$1")
source_sha=$2
blocked(){ printf 'GUI_BLOCKED host=linux-window reason=%s\n' "$1"; exit 78; }
[[ $(uname -sm) = 'Linux x86_64' ]] || blocked native_linux_x64_required
[[ ${DISPLAY:-} =~ ^:[0-9]+(\.[0-9]+)?$ && -f ${XAUTHORITY:-} ]] || blocked no_isolated_local_x11
for tool in go timeout xdpyinfo xwininfo xprop dbus-run-session; do
  command -v "$tool" >/dev/null || blocked missing_gui_probe_tool
done
metadata=$(go version -m "$binary")
for marker in "vcs.revision=$source_sha" 'vcs.modified=false' 'GOOS=linux' 'GOARCH=amd64' 'CGO_ENABLED=1' '-tags=orbitdesktop'; do
  grep -Fqx $'\tbuild\t'"$marker" <<< "$metadata" || { echo "GUI_FAIL exact build metadata mismatch: $marker"; exit 1; }
done
timeout 4 xdpyinfo >/dev/null 2>&1 || blocked x11_connection_failed
d=$(mktemp -d)
pid=
owner=
cleanup(){
  if [[ -n $owner ]]; then kill -TERM "$owner" 2>/dev/null || :; fi
  if [[ -n $pid ]]; then
    for _ in {1..20}; do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
    kill -TERM "$pid" 2>/dev/null || :
    wait "$pid" 2>/dev/null || :
  fi
  rm -rf -- "$d"
}
trap cleanup EXIT
mkdir "$d"/{home,config,data,cache,runtime,work}
cd "$d/work"
# Make the app PID, rather than dbus-run-session, available for _NET_WM_PID.
env -i PATH=/usr/bin:/bin HOME="$d/home" XDG_CONFIG_HOME="$d/config" XDG_DATA_HOME="$d/data" XDG_CACHE_HOME="$d/cache" XDG_RUNTIME_DIR="$d/runtime" DISPLAY="$DISPLAY" XAUTHORITY="$XAUTHORITY" GDK_BACKEND=x11 LC_ALL=C CODEX_AUTO_START_5H=false CODEX_AUTO_START_7D=false ANTHROPIC_AUTO_START_5H=false dbus-run-session -- bash -c 'printf "%s\n" "$BASHPID" > "$1"; exec "$2"' bash "$d/app.pid" "$binary" >"$d/launch.log" 2>&1 &
pid=$!
stable=0
for _ in {1..48}; do
  kill -0 "$pid" 2>/dev/null || break
  if [[ -z $owner && -s "$d/app.pid" ]]; then
    read -r app <"$d/app.pid" || app=
    if [[ $app =~ ^[0-9]+$ && -r /proc/$app/status ]] && awk -v p="$pid" '$1=="PPid:" && $2==p {ok=1} END{exit !ok}' "/proc/$app/status"; then owner=$app; fi
  fi
  candidate=
  if [[ -n $owner && -r /proc/$owner/maps ]]; then
    while read -r xid; do
      props=$(timeout 2 xprop -id "$xid" _NET_WM_PID 2>/dev/null) || continue
      [[ $props = "_NET_WM_PID(CARDINAL) = $owner" ]] || continue
      info=$(timeout 2 xwininfo -id "$xid" 2>/dev/null) || continue
      if grep -q 'Map State: IsViewable' <<< "$info" && grep -qE 'Width: [1-9][0-9]+' <<< "$info" && grep -qE 'Height: [1-9][0-9]+' <<< "$info"; then
        candidate=$xid
        break
      fi
    done < <(timeout 2 xwininfo -root -tree 2>/dev/null | sed -nE 's/^[[:space:]]*(0x[0-9a-f]+) "OrbitRun":.*/\1/p')
    if [[ -n "$candidate" ]] && grep -Fq 'libgtk-3.so.' "/proc/$owner/maps" &&
       grep -Fq 'libwebkit2gtk-4.1.so.' "/proc/$owner/maps"; then
      stable=$((stable+1))
      if (( stable == 3 )); then
        printf 'GUI_WINDOW_OBSERVED host=linux-xvfb source=%s native_stack=GTK3+WebKitGTK4.1 pid=%s xid=%s release_E=unassessed\n' "$source_sha" "$owner" "$candidate"
        exit 0
      fi
    else
      stable=0
    fi
  fi
  sleep 0.5
done
# Do not print the launch log: loopback bootstrap URLs/credentials are private.
echo 'GUI_FAIL no stable viewable OrbitRun window owned by launched GTK/WebKit process'
exit 1
