import { uiString } from '../i18n.js';
import { State } from '../state.js';

// Providers whose insights read history over the chosen range. Every other
// provider's insights describe the current cycle only, so the 1d/7d/30d
// buttons would change nothing there and are hidden. Keep in step with the
// insight builders in handlers.go that use rangeDur.
const INSIGHTS_RANGE_PROVIDERS = new Set(['synthetic', 'copilot', 'antigravity', 'minimax']);

export function renderInsightsRangePills(provider) {
  const header = document.querySelector('.insights-panel .section-header');
  if (!header) return;
  const existing = header.querySelector('.insights-range-selector');
  if (existing) {
    existing.hidden = !INSIGHTS_RANGE_PROVIDERS.has(provider);
    return;
  }

  const selector = document.createElement('div');
  selector.hidden = !INSIGHTS_RANGE_PROVIDERS.has(provider);
  selector.className = 'range-selector insights-range-selector';
  selector.setAttribute('role', 'group');
  selector.setAttribute('data-i18n-aria', 'codex.insight.ranges');
  selector.setAttribute('aria-label', uiString('codex.insight.ranges','Insights time range'));

  const ranges = [
    { value: '1d', label: '1d' },
    { value: '7d', label: '7d' },
    { value: '30d', label: '30d' },
  ];

  for (const r of ranges) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'range-btn' + (r.value === State.insightsRange ? ' active' : '');
    button.dataset.insightsRange = r.value;
    button.dataset.i18n = 'codex.insight.range' + r.value;
    button.textContent = uiString(button.dataset.i18n, r.label);
    selector.appendChild(button);
  }

  selector.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-insights-range]');
    if (!btn) return;
    State.insightsRange = btn.dataset.insightsRange;
    selector.querySelectorAll('.range-btn').forEach(b => b.classList.remove('active'));
    btn.classList.add('active');
    document.dispatchEvent(new Event('orbitrun:insights-change'));
  });

  header.appendChild(selector);
}
