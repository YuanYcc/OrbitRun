import { BASE_PATH, authFetch } from '../api/http.js';
import { showSettingsFeedback } from './feedback.js';

export function setupSettingsPassword() {
  const saveBtn = document.getElementById('password-save-btn');
  const feedback = document.getElementById('settings-password-feedback');
  if (!saveBtn) return;

  saveBtn.addEventListener('click', async () => {
    if (feedback) { feedback.hidden = true; }
    const currentPass = document.getElementById('settings-current-password')?.value;
    const newPass = document.getElementById('settings-new-password')?.value;
    const confirmPass = document.getElementById('settings-confirm-password')?.value;

    if (!currentPass || !newPass) {
      showSettingsFeedback(feedback, 'Please fill in all password fields.', 'error');
      return;
    }
    if (newPass !== confirmPass) {
      showSettingsFeedback(feedback, 'New passwords do not match.', 'error');
      return;
    }
    if (newPass.length < 6) {
      showSettingsFeedback(feedback, 'New password must be at least 6 characters.', 'error');
      return;
    }

    saveBtn.disabled = true;
    saveBtn.textContent = 'Updating...';

    try {
      const resp = await authFetch('/api/password', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ current_password: currentPass, new_password: newPass }),
      });
      const data = await resp.json();
      if (!resp.ok) {
        showSettingsFeedback(feedback, data.error || 'Failed to update password.', 'error');
      } else {
        showSettingsFeedback(feedback, 'Password updated! Redirecting to login...', 'success');
        setTimeout(() => { window.location.href = BASE_PATH + '/login'; }, 1500);
      }
    } catch (e) {
      showSettingsFeedback(feedback, 'Network error.', 'error');
    } finally {
      saveBtn.disabled = false;
      saveBtn.textContent = 'Update Password';
    }
  });
}
