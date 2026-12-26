import { API_BASE, authFetch } from './http.js';

// One GET /api/settings per page load: init reads it for hidden insights, the
// timezone and provider settings, which used to be three sequential round
// trips before anything else could start. Any settings write clears it.
let _settingsDataPromise = null;
export function getSettingsData() {
  if (!_settingsDataPromise) {
    _settingsDataPromise = authFetch(`${API_BASE}/api/settings`)
      .then(res => (res.ok ? res.json() : null))
      .catch(() => null);
    _settingsDataPromise.then(data => { if (data === null) _settingsDataPromise = null; });
  }
  return _settingsDataPromise;
}
export function invalidateSettingsData() {
  _settingsDataPromise = null;
}
