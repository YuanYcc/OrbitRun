import { formatDuration } from '../format.js';
import { State } from '../state.js';

export function animateValue(el, from, to, duration, formatter) {
  const start = performance.now();
  function step(now) {
    const progress = Math.min((now - start) / duration, 1);
    const eased = 1 - Math.pow(1 - progress, 3); // ease-out cubic
    const val = from + (to - from) * eased;
    el.textContent = formatter(val);
    if (progress < 1) requestAnimationFrame(step);
  }
  requestAnimationFrame(step);
}

export function startCountdowns() {
  if (State.countdownInterval) clearInterval(State.countdownInterval);
  State.countdownInterval = setInterval(() => {
    // The chip shows only a duration; say what it counts down to.
    document.querySelectorAll('.countdown:not([title])').forEach(el => { el.title = 'Time until this limit resets'; });
    Object.keys(State.currentQuotas).forEach(type => {
      const data = State.currentQuotas[type];
      if (data && data.timeUntilResetSeconds > 0) {
        data.timeUntilResetSeconds--;
        const el = document.getElementById(`countdown-${type}`);
        if (el) {
          el.textContent = formatDuration(data.timeUntilResetSeconds);
          el.classList.toggle('imminent', data.timeUntilResetSeconds < 1800);
        }
      }
    });
    document.querySelectorAll('.zenmux-countdown[data-reset-at]').forEach(el => {
      const seconds = Math.floor((new Date(el.dataset.resetAt).getTime() - Date.now()) / 1000);
      if (seconds > 0) {
        el.textContent = formatDuration(seconds);
        el.classList.toggle('imminent', seconds < 1800);
      } else {
        el.hidden = true;
        const reset = el.closest('.quota-card')?.querySelector('.reset-time');
        if (reset) reset.hidden = true;
      }
    });
  }, 1000);
}
