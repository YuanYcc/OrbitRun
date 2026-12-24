import { authFetch } from '../api/http.js';
import { renderMarkup } from '../dom.js';

export function setupSMTPTest() {
  const testBtn = document.getElementById('smtp-test-btn');
  const result = document.getElementById('smtp-test-result');
  if (!testBtn) return;

  testBtn.addEventListener('click', async () => {
    testBtn.disabled = true;
    testBtn.textContent = 'Sending...';
    if (result) { result.textContent = ''; result.className = 'settings-test-result'; }

    try {
      const resp = await authFetch('/api/settings/smtp/test', { method: 'POST' });
      const data = await resp.json();
      if (result) {
        result.textContent = data.message || (data.success ? 'Test email sent.' : 'Test failed.');
        result.className = 'settings-test-result ' + (data.success ? 'success' : 'error');
      }
      // Show diagnostics if available
      const diagEl = document.getElementById('smtp-diagnostics');
      if (diagEl && data.diagnostics) {
        diagEl.textContent = data.diagnostics;
        diagEl.parentElement.hidden = false;
      }
    } catch (e) {
      if (result) {
        result.textContent = 'Network error.';
        result.className = 'settings-test-result error';
      }
    } finally {
      testBtn.disabled = false;
      renderMarkup(testBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 2L11 13M22 2l-7 20-4-9-9-4 20-7z"/></svg> Send Test Email');
    }
  });
}
