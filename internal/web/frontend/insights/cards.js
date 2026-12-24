import { escapeHTML, renderMarkup } from '../dom.js';
import { uiString } from '../i18n.js';
import { insightIcons, insightTitleIcons, quotaIcons } from './icons.js';
import { saveHiddenInsights, toggleInsightVisibility } from './preferences.js';
import { State, getCurrentProvider } from '../state.js';

// insightStatValueHTML renders a stat value that stays inside its card: long
// strings (for example a provider account name) get a smaller class so they
// ellipsize instead of overlapping the neighbouring stat, and the full value
// is always available through the title tooltip.
export function insightStatValueHTML(value) {
  const text = value == null ? '' : String(value);
  const isLong = text.length > 12;
  return `<div class="insight-stat-value${isLong ? ' is-long' : ''}" title="${escapeHTML(text)}">${escapeHTML(text)}</div>`;
}

// Insight cards: the header is the expand/collapse control and the hide (eye)
// button is its sibling, never its descendant, so neither interactive element
// nests inside the other. A collapsed detail stays aria-hidden.
let insightDetailSeq = 0;

function nextInsightDetailId() {
  insightDetailSeq += 1;
  return `insight-detail-${insightDetailSeq}`;
}

function insightToggleAttrs(detailId) {
  return ` role="button" tabindex="0" aria-expanded="false" aria-controls="${detailId}"`;
}

function setInsightCardExpanded(card, expanded) {
  card.classList.toggle('expanded', expanded);
  card.querySelector('.insight-card-header[aria-expanded]')?.setAttribute('aria-expanded', String(expanded));
  card.querySelector('.insight-card-detail')?.setAttribute('aria-hidden', String(!expanded));
}

export function buildEnrichedStatHTML(s) {
  const icon = insightIcons[s.severity] || insightIcons.info;
  const hideBtn = s.key ? `<button class="insight-eye-btn" data-key="${escapeHTML(s.key)}" aria-label="${escapeHTML(uiString('codex.insight.hide', 'Hide this insight'))}" title="${escapeHTML(uiString('codex.insight.hide', 'Hide this insight'))}">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
    </button>` : '';
  const chevron = s.desc ? `<svg class="insight-card-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6"/></svg>` : '';
  const displayMetric = s.metric || s.value || '--';
  const detailId = s.desc ? nextInsightDetailId() : '';
  return `<article class="insight-card severity-${escapeHTML(s.severity || 'info')}" data-key="${escapeHTML(s.key || '')}">
    <div class="insight-card-header"${detailId ? insightToggleAttrs(detailId) : ''}>
      <svg class="insight-card-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
      <span class="insight-card-title">${escapeHTML(s.label)}</span>
      <span class="insight-card-values">
        <span class="insight-card-metric">${escapeHTML(displayMetric)}</span>
        ${s.sublabel ? `<span class="insight-card-sublabel">${escapeHTML(s.sublabel)}</span>` : ''}
      </span>
      ${chevron}
    </div>
    ${hideBtn}
    ${s.desc ? `<div class="insight-card-detail" id="${detailId}" aria-hidden="true"><div class="insight-card-desc">${escapeHTML(s.desc)}</div></div>` : ''}
  </article>`;
}

export function buildInsightCardsHTML(insights) {
  if (insights.length === 0) return '<p class="insight-text">' + escapeHTML(uiString('codex.insight.empty','Keep tracking to see deep analytics.')) + '</p>';
  return insights.map((i, idx) => {
    const icon = insightTitleIcons[i.title] || (i.quotaType && quotaIcons[i.quotaType]) || insightIcons[i.severity] || insightIcons.info;
    const hideBtn = i.key ? `<button class="insight-eye-btn" data-key="${escapeHTML(i.key)}" aria-label="${escapeHTML(uiString('codex.insight.hide', 'Hide this insight'))}" title="${escapeHTML(uiString('codex.insight.hide', 'Hide this insight'))}">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
      </button>` : '';
    const detailId = nextInsightDetailId();
    return `<article class="insight-card severity-${escapeHTML(i.severity || 'info')}" data-insight-idx="${idx}" data-key="${escapeHTML(i.key || '')}">
      <div class="insight-card-header"${insightToggleAttrs(detailId)}>
        <svg class="insight-card-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
        <span class="insight-card-title">${escapeHTML(i.title)}</span>
        ${i.metric || i.sublabel ? `<span class="insight-card-values">${i.metric ? `<span class="insight-card-metric">${escapeHTML(i.metric)}</span>` : ''}${i.sublabel ? `<span class="insight-card-sublabel">${escapeHTML(i.sublabel)}</span>` : ''}</span>` : ''}
        <svg class="insight-card-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6"/></svg>
      </div>
      ${hideBtn}
      <div class="insight-card-detail" id="${detailId}" aria-hidden="true">
        <div class="insight-card-desc">${escapeHTML(i.description)}</div>
      </div>
    </article>`;
  }).join('');
}

// Insight lists show the first INSIGHT_LIST_VISIBLE rows and put the rest
// behind a labelled disclosure. An opened list stays open across the
// auto-refresh re-render; listKey names the list (provider, account box).
const INSIGHT_LIST_VISIBLE = 6;
const expandedInsightLists = new Set();

function applyInsightDisclosure(list, listKey) {
  list.querySelector(':scope > .insights-more-btn')?.remove();
  const cards = [...list.querySelectorAll(':scope > .insight-card')];
  const extra = cards.length - INSIGHT_LIST_VISIBLE;
  if (extra <= 0) return;
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'insights-more-btn';
  const apply = (open) => {
    cards.slice(INSIGHT_LIST_VISIBLE).forEach(card => {
      if (open) card.removeAttribute('data-overflow');
      else card.setAttribute('data-overflow', 'hidden');
    });
    btn.setAttribute('aria-expanded', String(open));
    btn.textContent = open ? 'Show fewer' : `Show ${extra} more`;
  };
  btn.addEventListener('click', () => {
    const open = btn.getAttribute('aria-expanded') !== 'true';
    if (open) expandedInsightLists.add(listKey);
    else expandedInsightLists.delete(listKey);
    apply(open);
  });
  apply(expandedInsightLists.has(listKey));
  list.appendChild(btn);
}

function insightListKey(provider) {
  return provider === 'codex' ? `codex:${State.codexAccount || ''}` : provider;
}

export function renderInsightCards(container, insights) {
  if (insights.length > 0) {
    renderMarkup(container, buildInsightCardsHTML(insights));
    container.querySelectorAll('.insight-card').forEach(card => {
      attachInsightCardEvents(card, container);
    });
    applyInsightDisclosure(container, insightListKey(getCurrentProvider()));
    container.querySelectorAll('.insight-eye-btn').forEach(btn => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        toggleInsightVisibility(btn.dataset.key);
      });
    });
  } else {
    renderMarkup(container, '<p class="insight-text">Keep tracking to see deep analytics.</p>');
  }
}

export function attachInsightCardEvents(card, container) {
  const toggle = (e) => {
    if (e.target.closest('.insight-eye-btn')) return;
    const wasExpanded = card.classList.contains('expanded');
    // Only collapse siblings within the same parent container
    const parent = card.closest('.insights-cards') || container;
    parent.querySelectorAll('.insight-card.expanded').forEach(c => setInsightCardExpanded(c, false));
    if (!wasExpanded) setInsightCardExpanded(card, true);
  };
  card.addEventListener('click', toggle);
  card.querySelector('.insight-card-header[role="button"]')?.addEventListener('keydown', e => {
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(e); }
  });
}

// ── Hidden Insights Badge ──

export function renderHiddenInsightsBadge() {
  const panel = document.querySelector('.insights-panel');
  if (!panel) return;

  // Remove existing badge
  const existing = panel.querySelector('.hidden-insights-badge');
  if (existing) existing.remove();

  const hiddenCount = State.hiddenInsights.size;
  if (hiddenCount === 0) return;

  const badge = document.createElement('div');
  badge.className = 'hidden-insights-badge';
  renderMarkup(badge, `
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" class="hidden-badge-icon">
      <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/>
      <path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/>
      <line x1="1" y1="1" x2="23" y2="23"/>
    </svg>
    <span>${hiddenCount} hidden</span>
    <button class="hidden-badge-show" title="Show all hidden insights">Show all</button>
  `);

  badge.querySelector('.hidden-badge-show').addEventListener('click', async () => {
    State.hiddenInsights.clear();
    await saveHiddenInsights();
    document.dispatchEvent(new Event('orbitrun:insights-change'));
  });

  // Insert after section header
  const header = panel.querySelector('.section-header');
  if (header) {
    header.after(badge);
  } else {
    panel.prepend(badge);
  }
}
