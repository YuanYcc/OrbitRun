export function showSettingsFeedback(el, msg, type) {
  if (!el) return;
  el.textContent = msg;
  el.className = 'settings-feedback ' + type;
  el.hidden = false;
  setTimeout(() => { el.hidden = true; }, 5000);
}
