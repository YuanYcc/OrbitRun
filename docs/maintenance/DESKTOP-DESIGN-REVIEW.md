# OrbitRun Windows desktop design review

This preview is a review branch, not a release. The stable/default branch is
unchanged. Do not install or publish from this branch.

## Product and existing features

- Agents (default): compare observed quotas and reset windows for existing
  official agents. Unknown and stale data must remain visibly distinct.
- Usage: provider switcher, quota and consumption, history, charts, and API
  integrations including ingest health, source files, and optional setup guide.
- Handoff: choose a target, enter goal, reported changes/checks and next step,
  then review and copy the exact note. Nothing is automatically sent. Preserve
  typed notes, secret detection, and local language choice.
- Scheduling: experimental budget reservation, disabled by default. It does not
  actually run jobs. Keep the setting and the disabled state honest.
- Settings: providers, notifications, appearance, theme and locale.

## Whole-window design brief

Use the existing application window and behavior. Propose one consistent title
bar and navigation pattern, including the location of the product mark, menu,
current status and native window controls. No duplicate title bar, command
prompt, external browser, or large undifferentiated dashboard. Include layouts
for all five destinations and API integration details. Cover empty, loading,
error, offline, long text, narrow windows, keyboard focus, and light/dark themes.
Keep Agents as the baseline entry point and preserve direct provider links.
Use restrained spacing and color, not a clone of another application. Leave
provider logic, security, licensing, and update behavior alone.

The menu and translation fixes here are scaffolding for review. No claim is made
that the complete visual redesign or all older settings strings are finished.
Native WebView2 interaction, installer, and upgrade remain separate acceptance
steps. Do not remove existing features or enable experimental features by default.

Relevant files: internal/web/templates/{layout,dashboard,settings}.html,
internal/web/static/{workspace.css,workspace.js,handoff.js,style.css},
internal/web/static/i18n/, and cmd/onwatch/desktop_windows.go.
