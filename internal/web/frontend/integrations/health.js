import { escapeHTML, renderMarkup } from '../dom.js';
import { formatBytes, formatCurrencyUSD, formatNumber } from '../format.js';
import { uiString } from '../i18n.js';
import { State } from '../state.js';
import { formatDateTime } from '../time/format.js';

export const apiIntegrationsChartColorFallback = [
  { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
  { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
  { border: '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' },
  { border: '#EF4444', bg: 'rgba(239, 68, 68, 0.06)' },
  { border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' },
  { border: '#10B981', bg: 'rgba(16, 185, 129, 0.06)' },
];

export function getAPIIntegrationEntries(current = State.apiIntegrationsCurrent) {
  if (!current || typeof current !== 'object') return [];
  return Object.entries(current)
    .map(([integration, payload]) => ({ integration, ...(payload || {}) }))
    .sort((a, b) => {
      const totalDiff = Number(b.totalTokens || 0) - Number(a.totalTokens || 0);
      if (totalDiff !== 0) return totalDiff;
      return String(a.integration || '').localeCompare(String(b.integration || ''));
    });
}

function getAPIIntegrationsHealthStatus(health = State.apiIntegrationsHealth) {
  if (!health || health.enabled === false) return 'disabled';
  if (Array.isArray(health.alerts) && health.alerts.length > 0) return 'alert';
  if (health.running) return 'running';
  return 'idle';
}

export function getAPIIntegrationsStatusMeta(health = State.apiIntegrationsHealth) {
  const status = getAPIIntegrationsHealthStatus(health);
  if (status === "disabled") return { label: ingestLabel("disabled","Disabled"), badgeStatus: "critical" };
  if (status === "alert") return { label: ingestLabel("alert","Alert"), badgeStatus: "warning" };
  if (status === "running") return { label: ingestLabel("running","Running"), badgeStatus: "healthy" };
  return { label: ingestLabel("idle","Idle"), badgeStatus: "danger" };
}

export function renderAPIIntegrationsCards() {
  const container = document.getElementById("api-integrations-grid");
  if (!container || State.apiIntegrationsCurrent == null) return;
  const entries = getAPIIntegrationEntries();
  if (entries.length === 0) {
    renderMarkup(container, '<p class="insight-text" data-i18n="ingest.noUsage">' + ingestLabel("noUsage","No API integration usage yet.") + '</p>');
    return;
  }
  renderMarkup(container, entries.map((entry) => {
    const providers = Array.isArray(entry.providers) ? entry.providers : [];
    const providerNames = providers.map((p) => p.provider).filter(Boolean);
    const providerSummary = providerNames.length > 2 ? `${providerNames.slice(0, 2).join(", ")} +${providerNames.length - 2}` : providerNames.join(", ");
    const promptTokens = Number(entry.promptTokens || 0);
    const completionTokens = Number(entry.completionTokens || 0);
    return `<article class="quota-card api-integrations-card">
    <header class="card-header">
      <div class="quota-title-block">
        <h2 class="quota-title">${escapeHTML(entry.integration)}</h2>
        <div class="api-integrations-header-meta">
          <span class="api-integrations-provider-pill"><strong>${ingestLabel("cardProviders", "Providers")}:</strong> ${providerSummary ? escapeHTML(providerSummary) : ingestLabel("cardNoProviders", "No providers yet")}</span>
        </div>
      </div>
      <span class="countdown">${entry.lastCapturedAt ? escapeHTML(formatDateTime(entry.lastCapturedAt)) : "--"}</span>
    </header>
    <div class="api-integrations-card-stats">
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("cardRequests", "Requests")}: </span><span class="api-integrations-stat-value">${formatNumber(Number(entry.requestCount || 0))}</span></div>
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("cardTokens", "Total Tokens")}: </span><span class="api-integrations-stat-value">${formatNumber(Number(entry.totalTokens || 0))}</span></div>
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("cardIO", "Input / Output")}: </span><span class="api-integrations-stat-value">${formatNumber(promptTokens)} / ${formatNumber(completionTokens)}</span></div>
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("cardCost", "Cost (where available)")}: </span><span class="api-integrations-stat-value">${entry.totalCostUsd != null ? formatCurrencyUSD(Number(entry.totalCostUsd || 0)) : "--"}</span></div>
    </div>
  </article>`;
  }).join(""));
}

export function ingestLabel(key, fallback, vars = {}) {
  let value = uiString('ingest.' + key, fallback);
  for (const [name, replacement] of Object.entries(vars)) value = value.split('{' + name + '}').join(String(replacement));
  return escapeHTML(value);
}
export function renderAPIIntegrationsHealth() {
  const summaryEl = document.getElementById("api-integrations-health-summary");
  const alertsEl = document.getElementById("api-integrations-health-alerts");
  const tbody = document.getElementById("api-integrations-health-tbody");
  if (!summaryEl || !alertsEl || !tbody) return;
  const health = State.apiIntegrationsHealth;
  if (!health) {
    renderMarkup(summaryEl, `<p class="insight-text">${ingestLabel("loading","Loading API integration status…")}</p>`);
    alertsEl.textContent = "";
    renderMarkup(tbody, `<tr><td colspan="3" class="empty-state">${ingestLabel("empty","No API integration events recorded yet.")}</td></tr>`);
    return;
  }
  const statusMeta = getAPIIntegrationsStatusMeta(health);
  renderMarkup(summaryEl, `
  <div class="api-integrations-health-grid">
    <div class="api-integrations-health-item"><span class="api-integrations-health-label">${ingestLabel("status","Status")}: </span><span class="status-badge" data-status="${escapeHTML(statusMeta.badgeStatus)}">${statusMeta.label}</span></div>
    <div class="api-integrations-health-item"><span class="api-integrations-health-label">${ingestLabel("tracked","Tracked files")}: </span><span class="api-integrations-health-value">${formatNumber((Array.isArray(health.files) ? health.files : []).length)}</span></div>
    <div class="api-integrations-health-item"><span class="api-integrations-health-label">${ingestLabel("alerts","Alerts")}: </span><span class="api-integrations-health-value">${formatNumber((Array.isArray(health.alerts) ? health.alerts : []).length)}</span></div>
  </div>
  <div class="api-integrations-health-copy">
    <p>${ingestLabel("rotate","Rename the active JSONL file and let your script create a new one. Existing charts keep their historical data.")}</p>
  </div>
`);
  const alerts = Array.isArray(health.alerts) ? health.alerts : [];
  renderMarkup(alertsEl, alerts.length > 0 ? alerts.slice(0, 3).map((alert2) => `
    <article class="insight-card provider-mini-insight severity-${escapeHTML(alert2.severity || "warning")}">
      <div class="insight-card-header">
        <span class="insight-card-title">${escapeHTML(alert2.title || "Alert")}</span>
      </div>
      <div class="provider-mini-insight-note">${escapeHTML(alert2.message || "")}</div>
    </article>
  `).join("") : "");
  const files = Array.isArray(health.files) ? health.files : [];
  if (files.length === 0) {
    renderMarkup(tbody, `<tr><td colspan="3" class="empty-state">${ingestLabel("empty","No API integration events recorded yet.")}</td></tr>`);
    return;
  }
  renderMarkup(tbody, files.map((file) => `
  <tr>
    <td>${escapeHTML(file.sourcePath || "--")}</td>
    <td>${formatBytes(Number(file.fileSize || 0))}</td>
    <td>${file.lastCapturedAt ? escapeHTML(formatDateTime(file.lastCapturedAt)) : "--"}</td>
  </tr>
`).join(""));
}
