// OrbitRun dashboard

export const BASE_PATH = (document.querySelector('meta[name="base-path"]') || {}).content || '';
export const API_BASE = BASE_PATH;

// ── Auth helper: redirect to login on 401 ──
export async function authFetch(url, options) {
  // Add CSRF protection header for state-changing requests
  options = options || {};
  const method = (options.method || 'GET').toUpperCase();
  if (method !== 'GET' && method !== 'HEAD') {
    options.headers = options.headers || {};
    if (!options.headers['X-Requested-With']) {
      options.headers['X-Requested-With'] = 'XMLHttpRequest';
    }
  }
  const res = await fetch(url, options);
  if (res.status === 401) {
    // Don't redirect if already on the login page (avoids infinite refresh loop)
    if (window.location.pathname !== BASE_PATH + '/login') {
      window.location.href = BASE_PATH + '/login';
    }
    throw new Error('Session expired');
  }
  return res;
}
