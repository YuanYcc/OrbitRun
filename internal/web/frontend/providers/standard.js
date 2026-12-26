import { escapeHTML, renderMarkup, renderStatus } from '../dom.js';
import { formatDuration, formatNumber } from '../format.js';
import { statusConfig } from '../quotas/labels.js';
import { State } from '../state.js';
import { setResetTimeElement } from '../time/format.js';
import { animateValue } from '../ui/counters.js';

// ── Card Updates ──

export function updateCard(quotaType, data, suffix) {
  const key = suffix ? `${quotaType}_${suffix}` : quotaType;
  const prev = State.currentQuotas[key];
  State.currentQuotas[key] = data;

  const idSuffix = suffix ? `${quotaType}-${suffix}` : quotaType;
  // Cards whose heading can change with the plan (Z.ai credit windows report
  // "5-Hour Credits" / "Weekly Credits" instead of Time / Tokens) carry a
  // title span; everything else keeps its static heading.
  const titleEl = document.getElementById(`title-${idSuffix}`);
  if (titleEl && data.name && titleEl.textContent !== data.name) {
    titleEl.textContent = data.name;
  }
  const progressEl = document.getElementById(`progress-${idSuffix}`);
  const fractionEl = document.getElementById(`fraction-${idSuffix}`);
  const percentEl = document.getElementById(`percent-${idSuffix}`);
  const statusEl = document.getElementById(`status-${idSuffix}`);
  const resetEl = document.getElementById(`reset-${idSuffix}`);
  const countdownEl = document.getElementById(`countdown-${idSuffix}`);

  const displayPct = data.cardPercent != null ? data.cardPercent : (data.percent || 0);

  if (progressEl) {
    progressEl.style.width = `${displayPct}%`;
    progressEl.setAttribute('data-status', data.status);
    progressEl.parentElement.setAttribute('aria-valuenow', Math.round(displayPct));
  }

  if (fractionEl) {
    fractionEl.textContent = `${formatNumber(data.usage)} / ${formatNumber(data.limit)}`;
  }

  if (percentEl) {
    // Animate percentage from old to new
    const oldVal = prev ? (prev.cardPercent != null ? prev.cardPercent : (prev.percent || 0)) : 0;
    const newVal = displayPct;
    if (Math.abs(oldVal - newVal) > 0.2) {
      animateValue(percentEl, oldVal, newVal, 400, v => `${v.toFixed(1)}%`);
    } else {
      percentEl.textContent = `${displayPct.toFixed(1)}%`;
    }
  }

  if (statusEl) {
    const config = statusConfig[data.status] || statusConfig.healthy;
    const prevStatus = statusEl.getAttribute('data-status');
    statusEl.setAttribute('data-status', data.status);
    renderStatus(statusEl, config.icon, config.label);
  }

  if (resetEl) {
    if (data.renewsAt && data.timeUntilReset !== 'N/A') {
      setResetTimeElement(resetEl, data.renewsAt);
    } else {
      setResetTimeElement(resetEl, '');
      resetEl.style.display = 'none';
    }
  }

  if (countdownEl) {
    if (data.timeUntilResetSeconds > 0) {
      countdownEl.textContent = formatDuration(data.timeUntilResetSeconds);
      countdownEl.classList.toggle('imminent', data.timeUntilResetSeconds < 1800);
      countdownEl.style.display = '';
    } else if (data.timeUntilReset === 'N/A') {
      countdownEl.style.display = 'none';
    } else {
      countdownEl.textContent = '< 1m';
      countdownEl.style.display = '';
    }
  }

  // Render per-tool breakdown for Z.ai Time Limit card
  const detailsEl = document.getElementById(`usage-details-${idSuffix}`);
  if (detailsEl && data.usageDetails && data.usageDetails.length > 0) {
    renderMarkup(detailsEl, data.usageDetails.map(d =>
      `<div class="usage-detail-row">
        <span class="usage-detail-model">${escapeHTML(d.modelCode || d.ModelCode)}</span>
        <span class="usage-detail-count">${formatNumber(d.usage || d.Usage)}</span>
      </div>`
    ).join(''));
    detailsEl.style.display = '';
  } else if (detailsEl) {
    detailsEl.style.display = 'none';
  }
}
