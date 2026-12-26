import { escapeHTML } from '../dom.js';
import { formatDuration, formatNumber } from '../format.js';
import { localizeInsightRow } from '../i18n.js';
import { quotaIcons } from '../insights/icons.js';
import { getAPIIntegrationsStatusMeta, ingestLabel } from '../integrations/health.js';
import { codexAutoStartBadge } from '../providers/codex.js';
import { minimaxSharedSubtitle } from '../providers/minimax.js';
import { mistralMoney } from '../providers/mistral.js';
import { ollamaCardLabel, ollamaUnknownStatus, ollamaUtilizationUnknown } from '../providers/ollama.js';
import { zenmuxCardsHTML } from '../providers/zenmux.js';
import { anthropicQuotaIcons } from '../quotas/anthropic.js';
import { statusConfig } from '../quotas/labels.js';
import { sortItemsByPreference } from '../quotas/order.js';
import { formatResetTime } from '../time/format.js';
import { peakChipHTML } from '../ui/peak.js';

export function renderProviderKPIHTML(quotas, provider) {
  if (provider === 'zenmux') return zenmuxCardsHTML(quotas);
  if (!Array.isArray(quotas) || quotas.length === 0) {
    return '<p class="insight-text">No KPI data available yet.</p>';
  }
  return quotas.map((quota, index) => {
    const utilizationUnknown = provider === 'ollama' && ollamaUtilizationUnknown(quota);
    const percent = utilizationUnknown ? 0 : Number(quota.cardPercent ?? 0);
    const status = utilizationUnknown ? 'unknown' : (quota.status || 'healthy');
    const statusCfg = utilizationUnknown ? ollamaUnknownStatus : (statusConfig[status] || statusConfig.healthy);
    const displayName = quota.displayName || quota.name || 'Quota';
    const label = quota.cardLabel || 'Utilization';
    const subtitle = quota.subtitle || minimaxSharedSubtitle(quota.sharedModels);
    const usageFraction = provider === 'ollama' ? ollamaCardLabel(quota) : provider === "mistral" ? (quota.percentOnly ? "Allowance amount unavailable" : mistralMoney(quota.used,quota.currency)+" / "+mistralMoney(quota.limit,quota.currency)) : Number.isFinite(Number(quota.used)) && Number.isFinite(Number(quota.total)) && Number(quota.total) > 0
      ? `${formatNumber(quota.used)} / ${formatNumber(quota.total)}`
      : label;
    const icon = anthropicQuotaIcons[quota.name]
      || quotaIcons[quota.name]
      || '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>';
    const resetText = quota.resetsAt ? formatResetTime(quota.resetsAt) : '';
    const resetAttr = quota.resetsAt ? ` data-reset-at="${escapeHTML(quota.resetsAt)}"` : '';
    const countdown = quota.timeUntilResetSeconds > 0 ? formatDuration(quota.timeUntilResetSeconds) : '--:--';

    return `<article class="quota-card provider-kpi-card" data-quota="${escapeHTML(quota.name || '')}">
      <header class="card-header">
        <div class="quota-title-block">
          <h2 class="quota-title">
            <svg class="quota-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">${icon}</svg>
            ${escapeHTML(displayName)}
            ${provider === 'codex' ? codexAutoStartBadge(quota.name) : ''}
            ${provider === 'cursor' && index === 0 && quota.credentialWritesPending ? '<span class="cursor-credential-write-dot codex-paused-dot" role="img" aria-label="Credential writes pending - OAuth refresh blocked" title="Credential writes pending - OAuth refresh blocked"></span>' : ''}
          </h2>
          ${index === 0 ? peakChipHTML(provider) : ''}
          ${subtitle ? `<div class="quota-subtitle">${escapeHTML(subtitle)}</div>` : ''}
        </div>
        <span class="countdown">${escapeHTML(countdown)}</span>
      </header>
      <div class="progress-stats">
        <span class="usage-percent">${utilizationUnknown ? '--' : `${percent.toFixed(1)}%`}</span>
        <span class="usage-fraction">${escapeHTML(usageFraction)}</span>
      </div>
      <div class="progress-wrapper">
        <div class="progress-bar" role="progressbar"${utilizationUnknown ? '' : ` aria-valuenow="${Math.round(percent)}"`} aria-valuemin="0" aria-valuemax="100">
          <div class="progress-fill" style="width: ${Math.max(0, Math.min(percent, 100)).toFixed(1)}%" data-status="${escapeHTML(status)}"></div>
        </div>
      </div>
      <footer class="card-footer">
        <span class="status-badge" data-status="${escapeHTML(status)}">
          <svg class="status-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="${statusCfg.icon}"/></svg>
          ${escapeHTML(statusCfg.label)}
        </span>
        <span class="reset-time"${resetAttr}>${escapeHTML(resetText)}</span>
        ${quota.timeUntilResetSeconds > 0 ? `<span class="kpi-resets-in">resets in ${escapeHTML(countdown)}</span>` : ''}
      </footer>
    </article>`;
  }).join('');
}

function compactInsightText(text, maxLength = 84) {
  const normalized = String(text || '').replace(/\s+/g, ' ').trim();
  if (!normalized) return '';
  const sentenceMatch = normalized.match(/^(.+?[.!?])(?:\s|$)/);
  const candidate = sentenceMatch && sentenceMatch[1] ? sentenceMatch[1].trim() : normalized;
  if (candidate.length <= maxLength) return candidate;
  return `${candidate.slice(0, maxLength - 3).trimEnd()}...`;
}

export function renderAPIIntegrationsSummaryCard(entry, collapsed) {
  const summary = entry.summary || {};
  const statusMeta = getAPIIntegrationsStatusMeta(entry.health);
  return `<section class="provider-card ${collapsed ? "collapsed" : ""} api-integrations-summary-card" data-card-key="${escapeHTML(entry.cardKey)}" data-provider="api-integrations" data-api-integrations-link="true">
  <header class="provider-card-header">
    <div class="provider-card-title">
      <span>${escapeHTML(entry.title)}</span>
      <span class="provider-card-badge">${statusMeta.label}</span>
    </div>
    <button class="provider-card-collapse-btn" type="button" data-card-key="${escapeHTML(entry.cardKey)}" aria-expanded="${collapsed ? "false" : "true"}" aria-label="${collapsed ? "Expand" : "Collapse"} ${escapeHTML(entry.title)}">
      <svg class="provider-card-collapse-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="m9 6 6 6-6 6"/>
      </svg>
    </button>
  </header>
  <div class="provider-card-body">
    <div class="api-integrations-summary-grid">
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("trackedIntegrations","Tracked Integrations")}:</span><span class="api-integrations-stat-value">${formatNumber(Number(summary.integrationCount || 0))}</span></div>
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("cardRequests","Requests")}:</span><span class="api-integrations-stat-value">${formatNumber(Number(summary.requestCount || 0))}</span></div>
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("cardTokens","Tokens")}:</span><span class="api-integrations-stat-value">${formatNumber(Number(summary.totalTokens || 0))}</span></div>
      <div class="api-integrations-stat"><span class="api-integrations-stat-label">${ingestLabel("status","Status")}:</span><span class="status-badge" data-status="${escapeHTML(statusMeta.badgeStatus)}">${statusMeta.label}</span></div>
    </div>
  </div>
</section>`;
}

export function getSingleViewInsightStats(provider, stats) {
  if (provider !== 'minimax' && provider !== 'gemini' && provider !== 'cursor') return stats;
  const preferred = provider === 'cursor'
    ? ['Plan', 'Total Usage Burn Rate', 'Auto + Composer Burn Rate', 'API Usage Burn Rate']
    : ['Current Usage', 'Burn Rate', 'Resets In'];
  return sortItemsByPreference(
    stats.filter((stat) => stat && stat.label !== 'Current Status'),
    preferred,
    (stat) => stat.label
  );
}

export function getSingleViewInsightCards(provider, insights) {
  if (provider !== 'minimax' && provider !== 'gemini' && provider !== 'openrouter' && provider !== 'cursor') return insights;
  const filtered = provider === 'cursor'
    ? insights.filter((insight) => !insight.key || !insight.key.startsWith('forecast_'))
    : insights.filter((insight) => !['shared_status', 'burn_rate'].includes(insight.key));
  const preferred = provider === 'cursor'
    ? []
    : ['trend', 'efficiency', 'burn_rate', 'shared_status'];
  return sortItemsByPreference(
    filtered.length > 0 ? filtered : (provider === 'cursor' ? [] : insights),
    preferred,
    (insight) => insight.key
  );
}

function getCompactProviderStats(provider, stats) {
  let preferred = [];
  if (provider === 'cursor') {
    preferred = ['Plan', 'Total Usage Burn Rate', 'Auto + Composer Burn Rate', 'API Usage Burn Rate'];
  } else if (provider === 'minimax' || provider === 'gemini' || provider === 'openrouter') {
    preferred = ['Burn Rate', 'Current Usage', 'Resets In', 'Current Status'];
  }
  const ordered = preferred.length > 0
    ? sortItemsByPreference(stats, preferred, (stat) => stat.label)
    : stats;
  return ordered.slice(0, 2);
}

function getCompactProviderInsights(provider, insights) {
  let ordered = insights;
  if (provider === 'cursor') {
    ordered = sortItemsByPreference(insights, ['forecast_total_usage', 'forecast_auto_usage', 'forecast_api_usage'], (insight) => insight.key);
  } else if (provider === 'minimax' || provider === 'gemini' || provider === 'openrouter' || provider === 'moonshot' || provider === 'deepseek') {
    ordered = sortItemsByPreference(insights, ['efficiency', 'trend', 'burn_rate', 'shared_status'], (insight) => insight.key);
  }
  const urgent = ordered.filter((insight) => ['warning', 'negative'].includes(insight.severity));
  return urgent.slice(0, 1);
}

export function renderProviderInsightsHTML(provider, payload) {
  const stats = getCompactProviderStats(provider, Array.isArray(payload?.stats) ? payload.stats : []).map(localizeInsightRow);
  const insights = getCompactProviderInsights(provider, Array.isArray(payload?.insights) ? payload.insights : []).map(localizeInsightRow);
  const items = [];

  stats.forEach((stat) => {
    const displayValue = stat.metric || stat.value || '--';
    const severity = (stat.metric && stat.severity) ? stat.severity : 'info';
    items.push(`<article class="insight-card provider-mini-insight severity-${escapeHTML(severity)}">
      <div class="insight-card-header">
        <span class="insight-card-title">${escapeHTML(stat.label || 'Metric')}</span>
        <span class="insight-card-values"><span class="insight-card-metric">${escapeHTML(displayValue)}</span></span>
      </div>
      ${stat.sublabel ? `<div class="provider-mini-insight-note">${escapeHTML(compactInsightText(stat.sublabel, 48))}</div>` : ''}
    </article>`);
  });

  insights.forEach((insight) => {
    const note = compactInsightText(insight.sublabel || insight.description || '', 72);
    items.push(`<article class="insight-card provider-mini-insight severity-${escapeHTML(insight.severity || 'info')}">
      <div class="insight-card-header">
        <span class="insight-card-title">${escapeHTML(insight.title || 'Insight')}</span>
        ${insight.metric ? `<span class="insight-card-values"><span class="insight-card-metric">${escapeHTML(insight.metric)}</span></span>` : ''}
      </div>
      ${note ? `<div class="provider-mini-insight-note">${escapeHTML(note)}</div>` : ''}
    </article>`);
  });

  if (items.length === 0) return '';
  return items.join('');
}
