# Native GUI smoke, separate from headless parity

Use an already-built, clean binary from the job's exact source SHA. This probe
does not build, install, run a model, log in, use GitHub credentials, or exercise
the tray. It does not take screenshots. Keep only the probe's status line, not
the temporary profile or bootstrap app log.

## Linux CI

Build on native Linux with CGO_ENABLED=1, GOOS=linux, GOARCH=amd64,
-buildvcs=true and -tags orbitdesktop. The CPU architecture is x64. A graphical
runtime requires GTK3 and WebKitGTK 4.1; Xvfb, xauth, xdpyinfo, xwininfo, xprop
and dbus-run-session are the test dependencies. The probe never installs them.
On the approved runner, the minimal check is:

    xvfb-run -a -s '-screen 0 1280x800x24 -nolisten tcp' bash scripts/parity/linux-gui-smoke.sh "$RUNNER_TEMP/OrbitRun" "$GITHUB_SHA"

Signal: app-owned X11 window named OrbitRun, viewable at three consecutive
observations, with GTK3 and WebKitGTK 4.1 mapped in that process. This is an
actual GTK/WebKit client on virtual X11, not Chromium and not user graphics
hardware. It does not establish page functionality, input, tray, or Wayland.

## Windows CI

Build on native Windows or cross-build; use CGO_ENABLED=0, GOOS=windows,
GOARCH=amd64, -buildvcs=true, -tags orbitdesktop and -ldflags "-H windowsgui".
A headless regression executable is not accepted as a GUI test. Run in
PowerShell 7 on native Windows x64 against the exact GUI executable:

    ./scripts/parity/windows-gui-smoke.ps1 -Binary "$env:RUNNER_TEMP/OrbitRun.exe" -SourceSha $env:GITHUB_SHA

GitHub-hosted Windows is a VM; its use does not prove the runner's current
process has an active interactive desktop. The probe checks the process's
window station, active WTS session, thread and input desktop before launching
anything. It checks for the official Evergreen runtime via its version registry
entries without installing it or modifying settings. A blocked preflight is
not proof of any app failure or success. The VM can prove the hosting window
and WebView2 child were present if those signals are actually observed. This
does not prove user desktop rendering, mouse interaction, tray, scaling or UI
behavior. It never switches desktops or changes the runner's login behavior.

Primary sources: [GitHub-hosted runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners),
[window stations and desktops](https://learn.microsoft.com/en-us/windows/win32/winstation/desktops),
[WebView2 runtime detection](https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution#detect-if-a-webview2-runtime-is-already-installed).

## Result and artifact

- Exit 0 / GUI_WINDOW_OBSERVED: one bounded, same-binary startup signal.
- Exit 78 / GUI_BLOCKED: a prerequisite is unavailable; not a pass. Fail or
  record BLOCKED in the orchestrating job without swallowing the exit code.
- Other nonzero: wrong build metadata, failure to observe the window, or script
  failure. Report it separately. If keeping a downloadable preview artifact,
  keep the exact checked SHA and explicitly say GUI not verified on that host.

Keep the exact tested binary; do not rebuild a different one for artifact
download. Compare its file SHA before and after the check and record ZIP/EXE
and source SHA separately. The status line says release_E=unassessed:
full E still needs the declared cross-platform native user flows.
