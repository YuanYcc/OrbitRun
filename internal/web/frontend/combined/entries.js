import { bothProviderNames } from './names.js';
import { isProviderTelemetryEnabled, sanitizeProviderCardKey } from './preferences.js';
import { toTitleCase } from '../format.js';
import { uiString } from '../i18n.js';
import { formatCodexPlan } from '../providers/codex.js';
import { anthropicDisplayNames } from '../quotas/anthropic.js';
import { codexDisplayNames, filterCodexQuotasForPlan } from '../quotas/codex.js';
import { copilotDisplayNames, geminiDisplayNames, minimaxDisplayNames, zaiQuotaLabel } from '../quotas/labels.js';
import { sortQuotaEntriesForProvider } from '../quotas/order.js';
import { getQuotaDisplayName } from '../quotas/overview.js';
import { State, getBothViewProviders } from '../state.js';
import { peakMetaForProvider } from '../ui/peak.js';

export function normalizeBothQuotas(provider, payload) {
  if (!payload) return [];

  if (provider === 'synthetic') {
    const map = [
      { key: 'subscription', label: 'Subscription' },
      { key: 'search', label: 'Search (Hourly)' },
      { key: 'toolCalls', label: 'Tool Calls' },
    ];
    return map
      .map(({ key, label }) => {
        const item = payload[key];
        if (!item) return null;
        return {
          name: key,
          displayName: label,
          cardPercent: item.percent ?? 0,
          cardLabel: 'Utilization',
          status: item.status || 'healthy',
          timeUntilResetSeconds: item.timeUntilResetSeconds || 0,
          resetsAt: item.renewsAt || '',
        };
      })
      .filter(Boolean);
  }

  if (provider === 'zai') {
    const map = [
      { key: 'tokensLimit', label: zaiQuotaLabel('tokensLimit', 'Tokens Limit') },
      { key: 'timeLimit', label: zaiQuotaLabel('timeLimit', 'Time Limit') },
      { key: 'toolCalls', label: 'Tool Calls' },
    ];
    return map
      .map(({ key, label }) => {
        const item = payload[key];
        if (!item) return null;
        return {
          name: key,
          displayName: label,
          cardPercent: item.percent ?? 0,
          cardLabel: 'Utilization',
          status: item.status || 'healthy',
          timeUntilResetSeconds: item.timeUntilResetSeconds || 0,
          resetsAt: item.renewsAt || '',
        };
      })
      .filter(Boolean);
  }

  if (!Array.isArray(payload.quotas)) return [];
  if (provider === 'zenmux') return payload.quotas;
  const rawQuotas = provider === 'codex'
    ? filterCodexQuotasForPlan(payload.quotas, payload.planType || State.codexPlanType)
    : sortQuotaEntriesForProvider(payload.quotas, provider);
  return rawQuotas.map((quota) => {
    const percent = quota.cardPercent != null
      ? quota.cardPercent
      : (quota.usagePercent != null
        ? quota.usagePercent
        : (quota.utilization != null ? quota.utilization : (quota.percent ?? 0)));
    return {
      ...quota,
      credentialWritesPending: provider === 'cursor' && payload.credentialWritesPending === true,
      cardPercent: percent,
      displayName: quota.displayName
        || codexDisplayNames[quota.name]
        || anthropicDisplayNames[quota.name]
        || copilotDisplayNames[quota.name]
        || minimaxDisplayNames[quota.name]
        || geminiDisplayNames[quota.name]
        || getQuotaDisplayName(quota.name, provider),
      cardLabel: quota.cardLabel || 'Utilization',
      status: quota.status || 'healthy',
      timeUntilResetSeconds: quota.timeUntilResetSeconds || 0,
      resetsAt: quota.resetsAt || quota.renewsAt || quota.resets_at || quota.resetAt || '',
    };
  });
}

export function buildAllProviderEntries() {
  const current = State.allProvidersCurrent || {};
  const insights = State.allProvidersInsights || {};
  const history = State.allProvidersHistory || {};
  const configuredOrder = getBothViewProviders();
  const providerSet = new Set(configuredOrder);
  const addProviderFromKey = (key) => {
    if (!key) return;
    if (key === 'codex' || key === 'codexAccounts') {
      providerSet.add('codex');
      return;
    }
    if (key === 'minimax' || key === 'minimaxAccounts') {
      providerSet.add('minimax');
      return;
    }
    if (key === 'alibaba' || key === 'alibabaAccounts') {
      providerSet.add('alibaba');
      return;
    }
    if (bothProviderNames[key]) {
      providerSet.add(key);
    }
  };
  Object.keys(current).forEach(addProviderFromKey);
  Object.keys(insights).forEach(addProviderFromKey);
  Object.keys(history).forEach(addProviderFromKey);

  const order = [];
  const seen = new Set();
  configuredOrder.forEach((provider) => {
    if (providerSet.has(provider) && !seen.has(provider)) {
      seen.add(provider);
      order.push(provider);
    }
  });
  [...providerSet]
    .filter(provider => !seen.has(provider))
    .sort((a, b) => a.localeCompare(b))
    .forEach((provider) => {
      seen.add(provider);
      order.push(provider);
    });

  const entries = [];

  const addProviderEntry = (provider) => {
    if (provider === 'api-integrations') {
      const payload = current.apiIntegrations;
      if (!payload || State.apiIntegrationsVisibility?.dashboard === false) return;
      const summaryCurrent = payload.current && typeof payload.current === 'object' ? payload.current : {};
      const integrationEntries = Object.entries(summaryCurrent);
      const summary = integrationEntries.reduce((acc, [, integration]) => {
        acc.integrationCount++;
        acc.requestCount += Number(integration.requestCount || 0);
        acc.totalTokens += Number(integration.totalTokens || 0);
        return acc;
      }, { integrationCount: 0, requestCount: 0, totalTokens: 0 });
      entries.push({
        provider: 'api-integrations',
        cardKey: sanitizeProviderCardKey('api-integrations-summary'),
        title: uiString('workspace.api', 'API integrations'),
        summary,
        health: payload.health || null,
        summaryOnly: true,
      });
      return;
    }

    if (provider === 'codex') {
      const currentAccounts = Array.isArray(current.codexAccounts)
        ? current.codexAccounts
        : (current.codex ? [current.codex] : []);
      if (currentAccounts.length === 0) return;

      const insightAccounts = Array.isArray(insights.codexAccounts) ? insights.codexAccounts : [];
      const historyAccounts = Array.isArray(history.codexAccounts) ? history.codexAccounts : [];

      // Multiple accounts: group into one compact card instead of N stacked cards.
      if (currentAccounts.length > 1) {
        const groupAccounts = currentAccounts.filter((acc, idx) =>
          isProviderTelemetryEnabled('codex', acc.accountId || acc.id || idx + 1));
        if (groupAccounts.length === 0) return;
        entries.push({
          provider: 'codex',
          cardKey: sanitizeProviderCardKey('codex'),
          title: 'Codex',
          badge: `${groupAccounts.length} accounts`,
          accountsGroup: groupAccounts,
        });
        return;
      }

      currentAccounts.forEach((account, idx) => {
        const accountID = account.accountId || account.id || idx + 1;
        if (!isProviderTelemetryEnabled('codex', accountID)) return;
        const accountName = account.accountName || account.name || `Account ${idx + 1}`;
        const cardKey = sanitizeProviderCardKey(`codex-${accountID}`);
        const insightPayload = insightAccounts.find(acc => String(acc.accountId || '') === String(accountID))
          || insights.codex
          || { stats: [], insights: [] };
        const historyPayload = historyAccounts.find(acc => String(acc.accountId || '') === String(accountID));
        entries.push({
          provider: 'codex',
          cardKey,
          title: `Codex - Account: ${accountName}`,
          badge: account.planLabel || account.planType ? formatCodexPlan(account.planType, account.planLabel) : '',
          planType: account.planType || '',
          usageSourceNote: account.usageSourceNote || '',
          quotas: normalizeBothQuotas('codex', account),
          insights: insightPayload,
          historyRows: Array.isArray(historyPayload?.history)
            ? historyPayload.history
            : (Array.isArray(history.codex) ? history.codex : []),
          historyErrorKey: `codex:${accountID}`,
        });
      });
      return;
    }

    if (provider === 'minimax') {
      const currentAccounts = Array.isArray(current.minimaxAccounts)
        ? current.minimaxAccounts
        : (current.minimax ? [current.minimax] : []);
      if (currentAccounts.length === 0) return;

      const insightAccounts = Array.isArray(insights.minimaxAccounts) ? insights.minimaxAccounts : [];
      const historyAccounts = Array.isArray(history.minimaxAccounts) ? history.minimaxAccounts : [];

      // Single account - render as a normal provider entry
      if (currentAccounts.length === 1 && !currentAccounts[0].accountId) {
        const payload = currentAccounts[0];
        if (!isProviderTelemetryEnabled('minimax')) return;
        entries.push({
          provider: 'minimax',
          cardKey: sanitizeProviderCardKey('minimax'),
          title: bothProviderNames.minimax || 'MiniMax',
          badge: '',
          quotas: normalizeBothQuotas('minimax', payload),
          insights: insights.minimax || { stats: [], insights: [] },
          historyRows: Array.isArray(history.minimax) ? history.minimax : [],
          historyErrorKey: 'minimax',
        });
        return;
      }

      // Multiple accounts: group into one compact card.
      if (currentAccounts.length > 1) {
        const groupAccounts = currentAccounts.filter((acc, idx) =>
          isProviderTelemetryEnabled('minimax', acc.accountId || acc.id || idx + 1));
        if (groupAccounts.length === 0) return;
        entries.push({
          provider: 'minimax',
          cardKey: sanitizeProviderCardKey('minimax'),
          title: bothProviderNames.minimax || 'MiniMax',
          badge: `${groupAccounts.length} accounts`,
          accountsGroup: groupAccounts,
        });
        return;
      }

      currentAccounts.forEach((account, idx) => {
        const accountID = account.accountId || account.id || idx + 1;
        if (!isProviderTelemetryEnabled('minimax', accountID)) return;
        const accountName = account.accountName || account.name || `Account ${idx + 1}`;
        const cardKey = sanitizeProviderCardKey(`minimax-${accountID}`);
        const insightPayload = insightAccounts.find(acc => String(acc.accountId || '') === String(accountID))
          || insights.minimax
          || { stats: [], insights: [] };
        const historyPayload = historyAccounts.find(acc => String(acc.accountId || '') === String(accountID));
        entries.push({
          provider: 'minimax',
          cardKey,
          title: `MiniMax - ${accountName}`,
          badge: '',
          quotas: normalizeBothQuotas('minimax', account),
          insights: insightPayload,
          historyRows: Array.isArray(historyPayload?.history)
            ? historyPayload.history
            : (Array.isArray(history.minimax) ? history.minimax : []),
          historyErrorKey: `minimax:${accountID}`,
        });
      });
      return;
    }

    if (provider === 'alibaba') {
      const currentAccounts = Array.isArray(current.alibabaAccounts)
        ? current.alibabaAccounts
        : (current.alibaba ? [current.alibaba] : []);
      if (currentAccounts.length === 0) return;

      const insightAccounts = Array.isArray(insights.alibabaAccounts) ? insights.alibabaAccounts : [];
      const historyAccounts = Array.isArray(history.alibabaAccounts) ? history.alibabaAccounts : [];

      // Single account - render as a normal provider entry
      if (currentAccounts.length === 1 && !currentAccounts[0].accountId) {
        const payload = currentAccounts[0];
        if (!isProviderTelemetryEnabled('alibaba')) return;
        entries.push({
          provider: 'alibaba',
          cardKey: sanitizeProviderCardKey('alibaba'),
          title: bothProviderNames.alibaba || 'Alibaba Token Plan',
          badge: '',
          quotas: normalizeBothQuotas('alibaba', payload),
          insights: insights.alibaba || { stats: [], insights: [] },
          historyRows: Array.isArray(history.alibaba) ? history.alibaba : [],
          historyErrorKey: 'alibaba',
        });
        return;
      }

      // Multiple accounts: group into one compact card.
      if (currentAccounts.length > 1) {
        const groupAccounts = currentAccounts.filter((acc, idx) =>
          isProviderTelemetryEnabled('alibaba', acc.accountId || acc.id || idx + 1));
        if (groupAccounts.length === 0) return;
        entries.push({
          provider: 'alibaba',
          cardKey: sanitizeProviderCardKey('alibaba'),
          title: bothProviderNames.alibaba || 'Alibaba Token Plan',
          badge: `${groupAccounts.length} accounts`,
          accountsGroup: groupAccounts,
        });
        return;
      }

      currentAccounts.forEach((account, idx) => {
        const accountID = account.accountId || account.id || idx + 1;
        if (!isProviderTelemetryEnabled('alibaba', accountID)) return;
        const accountName = account.accountName || account.name || `Account ${idx + 1}`;
        const cardKey = sanitizeProviderCardKey(`alibaba-${accountID}`);
        const insightPayload = insightAccounts.find(acc => String(acc.accountId || '') === String(accountID))
          || insights.alibaba
          || { stats: [], insights: [] };
        const historyPayload = historyAccounts.find(acc => String(acc.accountId || '') === String(accountID));
        entries.push({
          provider: 'alibaba',
          cardKey,
          title: `Alibaba - ${accountName}`,
          badge: '',
          quotas: normalizeBothQuotas('alibaba', account),
          insights: insightPayload,
          historyRows: Array.isArray(historyPayload?.history)
            ? historyPayload.history
            : (Array.isArray(history.alibaba) ? history.alibaba : []),
          historyErrorKey: `alibaba:${accountID}`,
        });
      });
      return;
    }

    const payload = current[provider];
    if (!payload) return;
    if (!isProviderTelemetryEnabled(provider)) return;
    entries.push({
      provider,
      cardKey: sanitizeProviderCardKey(provider),
      title: bothProviderNames[provider] || toTitleCase(provider),
      badge: provider === 'copilot'
        ? 'Beta'
        : (provider === 'ollama'
          ? toTitleCase(payload.plan || '')
          : (provider === 'mistral' || provider === 'cursor' || provider === 'opencode'
            ? (payload.planName || toTitleCase(payload.accountType || ''))
            : toTitleCase(payload.planType || ''))),
      peakMeta: peakMetaForProvider(provider),
      planType: payload.planType || '',
      quotas: normalizeBothQuotas(provider, payload),
      billing: provider === "mistral" ? payload.billing : null,
      showBilling: payload.showBilling !== false,
      insights: insights[provider] || { stats: [], insights: [] },
      historyRows: Array.isArray(history[provider]) ? history[provider] : [],
      historyErrorKey: provider,
      // Balance and credit payloads always carry a zeroed shape; a stored
      // snapshot adds the balance status (DeepSeek, Moonshot) or hasData.
      hasSnapshot: payload.hasData === true || Boolean(payload.balance && payload.balance.status),
    });
  };

  order.forEach(addProviderEntry);
  return entries;
}
