import { buildDynamicDatasetsForRows, buildFixedDatasetsForRows } from '../charts/datasets.js';
import { buildBalanceDatasets, isBalanceProvider } from '../providers/balance.js';
import { mistralChartColors, mistralDisplayNames } from '../providers/mistral.js';
import { ollamaUtilizationUnknown } from '../providers/ollama.js';
import { zenmuxHistoryDatasets } from '../providers/zenmux.js';
import { alibabaChartColorFallback, alibabaChartColorMap, alibabaDisplayNames } from '../quotas/alibaba.js';
import { anthropicChartColorFallback, anthropicChartColorMap, anthropicDisplayNames } from '../quotas/anthropic.js';
import { codexDisplayNames } from '../quotas/codex.js';
import {
  antigravityChartColorFallback,
  antigravityChartColorMap,
  codexChartColorFallback,
  codexChartColorMap,
  copilotChartColorFallback,
  copilotChartColorMap,
  cursorChartColorFallback,
  cursorChartColorMap,
  geminiChartColorFallback,
  geminiChartColorMap,
  minimaxChartColorFallback,
  minimaxChartColorMap,
} from '../quotas/colors.js';
import {
  commandCodeChartColorFallback,
  commandCodeChartColorMap,
  commandCodeDisplayNames,
} from '../quotas/command-code.js';
import {
  copilotDisplayNames,
  cursorDisplayNames,
  geminiDisplayNames,
  minimaxDisplayNames,
} from '../quotas/labels.js';
import { museChartColorFallback, museChartColorMap, museDisplayNames } from '../quotas/muse.js';
import { ollamaChartColorFallback, ollamaChartColorMap, ollamaDisplayNames } from '../quotas/ollama.js';
import { opencodeChartColorFallback, opencodeChartColorMap, opencodeDisplayNames } from '../quotas/opencode.js';

export function buildProviderCardDatasets(provider, rows, range) {
  if (provider === 'zenmux') return zenmuxHistoryDatasets(rows, range);
  const style = getComputedStyle(document.documentElement);
  if (provider === 'synthetic') {
    return buildFixedDatasetsForRows(rows, range, [
      { label: 'Subscription', key: 'subscriptionPercent', color: style.getPropertyValue('--chart-subscription').trim() || '#0D9488', bg: 'rgba(13,148,136,0.06)' },
      { label: 'Search', key: 'searchPercent', color: style.getPropertyValue('--chart-search').trim() || '#F59E0B', bg: 'rgba(245,158,11,0.06)' },
      { label: 'Tool Calls', key: 'toolCallsPercent', color: style.getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', bg: 'rgba(59,130,246,0.06)' },
    ]);
  }
  if (provider === 'zai') {
    return buildFixedDatasetsForRows(rows, range, [
      { label: 'Tokens', key: 'tokensPercent', color: style.getPropertyValue('--chart-subscription').trim() || '#0D9488', bg: 'rgba(13,148,136,0.06)' },
      { label: 'Time', key: 'timePercent', color: style.getPropertyValue('--chart-search').trim() || '#F59E0B', bg: 'rgba(245,158,11,0.06)' },
      { label: 'Tool Calls', key: 'toolCallsPercent', color: style.getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', bg: 'rgba(59,130,246,0.06)' },
    ]);
  }
  if (provider === 'anthropic') {
    return buildDynamicDatasetsForRows(rows, range, anthropicDisplayNames, anthropicChartColorMap, anthropicChartColorFallback, 'anthropic');
  }
  if (provider === 'codex') {
    return buildDynamicDatasetsForRows(rows, range, codexDisplayNames, codexChartColorMap, codexChartColorFallback, 'codex');
  }
  if (provider === 'copilot') {
    return buildDynamicDatasetsForRows(rows, range, copilotDisplayNames, copilotChartColorMap, copilotChartColorFallback, 'copilot');
  }
  if (provider === 'antigravity') {
    return buildDynamicDatasetsForRows(rows, range, {}, antigravityChartColorMap, antigravityChartColorFallback, 'antigravity');
  }
  if (provider === 'minimax') {
    return buildDynamicDatasetsForRows(rows, range, minimaxDisplayNames, minimaxChartColorMap, minimaxChartColorFallback, 'minimax');
  }
  if (provider === 'gemini') {
    return buildDynamicDatasetsForRows(rows, range, geminiDisplayNames, geminiChartColorMap, geminiChartColorFallback, 'gemini');
  }
  if (provider === 'mistral' || provider === 'cursor' || provider === 'opencode' || provider === 'ollama' || provider === 'muse' || provider === 'commandcode' || provider === 'alibaba') {
    const normalizedRows = rows.map((row) => {
      if (!Array.isArray(row.quotas)) return row;
      const entry = { capturedAt: row.capturedAt };
      row.quotas.forEach((quota) => {
        entry[quota.name] = provider === 'ollama' && ollamaUtilizationUnknown(quota) ? null : (quota.utilization || 0);
      });
      return entry;
    });
    if (provider === 'cursor') {
      return buildDynamicDatasetsForRows(normalizedRows, range, cursorDisplayNames, cursorChartColorMap, cursorChartColorFallback, 'cursor');
    }
    if (provider === 'mistral') return buildDynamicDatasetsForRows(normalizedRows, range, mistralDisplayNames, mistralChartColors, opencodeChartColorFallback, 'mistral');
    if (provider === 'ollama') {
      return buildDynamicDatasetsForRows(normalizedRows, range, ollamaDisplayNames, ollamaChartColorMap, ollamaChartColorFallback, 'ollama');
    }
    if (provider === 'muse') {
      return buildDynamicDatasetsForRows(normalizedRows, range, museDisplayNames, museChartColorMap, museChartColorFallback, 'muse');
    }
    if (provider === 'commandcode') {
      return buildDynamicDatasetsForRows(normalizedRows, range, commandCodeDisplayNames, commandCodeChartColorMap, commandCodeChartColorFallback, 'commandcode');
    }
    if (provider === 'alibaba') {
      return buildDynamicDatasetsForRows(normalizedRows, range, alibabaDisplayNames, alibabaChartColorMap, alibabaChartColorFallback, 'alibaba');
    }
    return buildDynamicDatasetsForRows(normalizedRows, range, opencodeDisplayNames, opencodeChartColorMap, opencodeChartColorFallback, 'opencode');
  }
  if (provider === 'openrouter') {
    const orDisplayNames = { usage: 'Total Usage', usageDaily: 'Daily Usage', percent: 'Usage %' };
    const orColors = {
      usage: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
      usageDaily: { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
      percent: { border: '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' }
    };
    const orFallback = [{ border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' }];
    return buildDynamicDatasetsForRows(rows, range, orDisplayNames, orColors, orFallback, 'openrouter');
  }
  if (isBalanceProvider(provider)) {
    return buildBalanceDatasets(provider, rows, range);
  }
  if (provider === 'grok') {
    const grokDisplay = { credits: 'Credits' };
    const grokColors = { credits: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' } };
    const grokFallback = [{ border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' }];
    return buildDynamicDatasetsForRows(rows, range, grokDisplay, grokColors, grokFallback, 'grok');
  }
  if (provider === 'kimi') {
    const kimiDisplay = { seven_day: '7-day', weekly: '7-day', '5h': '5-hour', total: 'Total' };
    const kimiColors = {
      seven_day: { border: '#6366F1', bg: 'rgba(99, 102, 241, 0.08)' },
      weekly: { border: '#6366F1', bg: 'rgba(99, 102, 241, 0.08)' },
      '5h': { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.08)' },
      total: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
    };
    const kimiFallback = [{ border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' }];
    return buildDynamicDatasetsForRows(rows, range, kimiDisplay, kimiColors, kimiFallback, 'kimi');
  }
  return [];
}
