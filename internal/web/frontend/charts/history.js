import { providerParam } from '../accounts/params.js';
import { API_BASE, authFetch } from '../api/http.js';
import { renderMultiAccountChart } from './accounts.js';
import { computeYMax, initChart } from './chart.js';
import { buildDynamicDatasetsForRows } from './datasets.js';
import { mergeAllProvidersHistory } from './merge.js';
import { getSegmentStyle, isChartSeriesKey, processDataWithGaps, updateTimeScale } from './options.js';
import {
  historyBodyError,
  historyRequestIsCurrent,
  markHistoryFailureStale,
  recordChartRendered,
  requestAccountFor,
  warnHistoryFailure,
} from './status.js';
import { buildProviderCardDatasets } from '../combined/datasets.js';
import { renderAllProvidersView } from '../combined/view.js';
import { reportDashboardError } from '../errors.js';
import { renderAPIIntegrationsChart } from '../integrations/chart.js';
import { renderAPIIntegrationsInsights } from '../integrations/insights.js';
import { buildBalanceDatasets, isBalanceProvider } from '../providers/balance.js';
import { mistralChartColors, mistralDisplayNames } from '../providers/mistral.js';
import { zenmuxHistoryDatasets } from '../providers/zenmux.js';
import {
  alibabaChartColorFallback,
  alibabaChartColorMap,
  alibabaDisplayNames,
  alibabaQuotaOrder,
} from '../quotas/alibaba.js';
import { anthropicChartColorFallback, anthropicChartColorMap, anthropicQuotaLabel } from '../quotas/anthropic.js';
import { codexDisplayNames } from '../quotas/codex.js';
import {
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
  commandCodeQuotaOrder,
} from '../quotas/command-code.js';
import {
  copilotDisplayNames,
  cursorDisplayNames,
  geminiDisplayNames,
  minimaxDisplayNames,
  quotaWord,
  zaiQuotaLabel,
} from '../quotas/labels.js';
import { opencodeChartColorFallback } from '../quotas/opencode.js';
import { sortQuotaKeysForProvider } from '../quotas/order.js';
import { State, getCurrentProvider, isAccountsOverviewMode } from '../state.js';

export async function fetchHistory(range) {
  if (range === undefined) {
    const activeBtn = document.querySelector('.range-btn[data-range].active');
    range = activeBtn ? activeBtn.dataset.range : '6h';
  }
  State.currentRange = range;
  const requestProvider = getCurrentProvider();
  const requestAccount = requestAccountFor(requestProvider);
  const requestRange = range;
  const requestSeq = (State.historyRequestSeq || 0) + 1;
  State.historyRequestSeq = requestSeq;

  if (isAccountsOverviewMode(requestProvider)) {
    await renderMultiAccountChart(requestProvider, range, requestSeq);
    return;
  }

  try {
    if (requestProvider === 'api-integrations') {
      const res = await authFetch(`${API_BASE}/api/api-integrations/history?range=${range}`);
      if (!res.ok) {
        warnHistoryFailure(requestProvider, range, `HTTP ${res.status}`, res.status);
        markHistoryFailureStale(requestProvider, range, requestSeq, requestAccount);
        return;
      }
      const data = await res.json();
      if (!data || typeof data !== 'object' || data.error) {
        warnHistoryFailure(requestProvider, range, (data && data.error) || 'invalid body', res.status);
        markHistoryFailureStale(requestProvider, range, requestSeq, requestAccount);
        return;
      }

      if (State.historyRequestSeq !== requestSeq) return;
      if (getCurrentProvider() !== requestProvider) return;
      if (State.currentRange !== requestRange) return;
      if (!State.chart) initChart();
      if (!State.chart) return;
      State.apiIntegrationsHistory = data;
      renderAPIIntegrationsChart(range);
      renderAPIIntegrationsInsights();
      recordChartRendered(requestProvider, range);
      return;
    }

    const res = await authFetch(`${API_BASE}/api/history?range=${range}&${providerParam()}`);
    if (!res.ok) {
      warnHistoryFailure(requestProvider, range, `HTTP ${res.status}`, res.status);
      markHistoryFailureStale(requestProvider, range, requestSeq, requestAccount);
      return;
    }
    const data = await res.json();
    const bodyError = historyBodyError(requestProvider, data);
    if (bodyError) {
      warnHistoryFailure(requestProvider, range, bodyError, res.status);
      markHistoryFailureStale(requestProvider, range, requestSeq, requestAccount);
      return;
    }

    let apiIntegrationsHistoryData = null;
    if (requestProvider === 'both' && State.apiIntegrationsVisibility?.dashboard !== false) {
      try {
        const apiIntegrationsRes = await authFetch(`${API_BASE}/api/api-integrations/history?range=${range}`);
        if (apiIntegrationsRes.ok) {
          apiIntegrationsHistoryData = await apiIntegrationsRes.json();
        }
      } catch (e) {
        reportDashboardError('fetchHistory', e);
      }
    }

    if (!historyRequestIsCurrent(requestProvider, requestAccount, requestRange, requestSeq)) return;

    const provider = requestProvider;

    if (provider === 'both') {
      if (apiIntegrationsHistoryData) {
        data.apiIntegrations = apiIntegrationsHistoryData;
        State.apiIntegrationsHistory = apiIntegrationsHistoryData;
      }
      State.allProvidersHistory = mergeAllProvidersHistory(State.allProvidersHistory, data);
      renderAllProvidersView();
      return;
    }

    if (!State.chart) initChart();
    if (!State.chart) return;

    if (provider === 'antigravity') {
      // Antigravity history: { labels: [...], datasets: [...] }
      const defaultColors = ['#D97757', '#10B981', '#3B82F6'];
      const labels = data.labels || [];
      const datasets = [];
      (data.datasets || []).forEach((ds, idx) => {
        const rawData = (ds.data || []).map((y, i) => ({ x: new Date(labels[i]), y }));
        const color = ds.borderColor || defaultColors[idx % defaultColors.length];
        const { data: processedData, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = {
          label: ds.label || ds.modelId,
          data: processedData,
          borderColor: color,
          backgroundColor: color + '15',
          fill: true,
          tension: 0.4,
          borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(ds.modelId),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color)
        };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    const historyRows = Array.isArray(data) ? data : [];

    if (provider === 'anthropic') {
      // Anthropic history: array of { capturedAt, five_hour, seven_day, ... }
      // Dynamic datasets based on available quota keys
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); });
      });
      const sortedKeys = sortQuotaKeysForProvider(quotaKeys, 'anthropic');
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = anthropicChartColorMap[key] || anthropicChartColorFallback[fallbackIdx++ % anthropicChartColorFallback.length];
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] != null ? d[key] : null }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = {
          label: anthropicQuotaLabel(key),
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true, tension: 0.4, borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'copilot') {
      // Copilot history: array of { capturedAt, quotas: [...] } → transform to flat object
      // Extract quota keys and build datasets
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        if (d.quotas) d.quotas.forEach(q => quotaKeys.add(q.name));
      });
      const sortedKeys = [...quotaKeys].sort();
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = copilotChartColorMap[key] || copilotChartColorFallback[fallbackIdx++ % copilotChartColorFallback.length];
        const rawData = historyRows.map(d => {
          const q = d.quotas ? d.quotas.find(q => q.name === key) : null;
          return { x: new Date(d.capturedAt), y: q ? (q.usagePercent || 0) : 0 };
        });
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = {
          label: copilotDisplayNames[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true, tension: 0.4, borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'cursor') {
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        if (Array.isArray(d.quotas)) d.quotas.forEach(q => quotaKeys.add(q.name));
      });
      const sortedKeys = sortQuotaKeysForProvider(quotaKeys, 'cursor');
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = cursorChartColorMap[key] || cursorChartColorFallback[fallbackIdx++ % cursorChartColorFallback.length];
        const rawData = historyRows.map(d => {
          const q = Array.isArray(d.quotas) ? d.quotas.find(quota => quota.name === key) : null;
          return { x: new Date(d.capturedAt), y: q ? (q.utilization || 0) : 0 };
        });
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({
          label: cursorDisplayNames[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true,
          tension: 0.4,
          borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'minimax') {
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); });
      });
      const sortedKeys = [...quotaKeys].sort();
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = minimaxChartColorMap[key] || minimaxChartColorFallback[fallbackIdx++ % minimaxChartColorFallback.length];
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = {
          label: minimaxDisplayNames[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true,
          tension: 0.4,
          borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'gemini') {
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); });
      });
      const sortedKeys = [...quotaKeys].sort();
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = geminiChartColorMap[key] || geminiChartColorFallback[fallbackIdx++ % geminiChartColorFallback.length];
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = {
          label: geminiDisplayNames[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true,
          tension: 0.4,
          borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'openrouter') {
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); });
      });
      const sortedKeys = [...quotaKeys].sort();
      const openrouterDisplayNames = { usage: 'Total Usage', usageDaily: 'Daily Usage', percent: 'Usage %' };
      const openrouterChartColors = {
        usage: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
        usageDaily: { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
        percent: { border: '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' }
      };
      const openrouterFallback = [
        { border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' },
        { border: '#EC4899', bg: 'rgba(236, 72, 153, 0.06)' }
      ];
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = openrouterChartColors[key] || openrouterFallback[fallbackIdx++ % openrouterFallback.length];
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({
          label: openrouterDisplayNames[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true,
          tension: 0.4,
          borderWidth: 2,
          pointRadius: pointRadii,
          pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'grok') {
      // Grok history: array of { capturedAt, credits: <utilization%> }
      const grokColors = { credits: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' } };
      const grokDisplay = { credits: 'Credits' };
      const quotaKeys = new Set();
      historyRows.forEach(d => { Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); }); });
      const datasets = [];
      [...quotaKeys].sort().forEach((key) => {
        const color = grokColors[key] || { border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' };
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({
          label: grokDisplay[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key), spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'kimi') {
      // Kimi history: array of { capturedAt, seven_day, 5h, ... }
      const kimiColors = {
        weekly: { border: '#6366F1', bg: 'rgba(99, 102, 241, 0.08)' },
        '5h': { border: '#F59E0B', bg: 'rgba(245, 158, 11, 0.08)' },
        total: { border: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
      };
      const kimiDisplay = { seven_day: '7-day', weekly: '7-day', '5h': '5-hour', total: 'Total' };
      const quotaKeys = new Set();
      historyRows.forEach(d => { Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); }); });
      const datasets = [];
      [...quotaKeys].sort().forEach((key) => {
        const color = kimiColors[key] || { border: '#8B5CF6', bg: 'rgba(139, 92, 246, 0.06)' };
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({
          label: kimiDisplay[key] || key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key), spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }
    if (provider === 'mistral') {
      State.chart.data.datasets = buildDynamicDatasetsForRows(historyRows.map(row => {const flat={capturedAt:row.capturedAt}; (row.quotas||[]).forEach(q=>{flat[q.name]=q.utilization;});return flat;}), range, mistralDisplayNames, mistralChartColors, opencodeChartColorFallback, 'mistral');
      updateTimeScale(State.chart, range); State.chart.update();
      recordChartRendered(provider, range);
      return;
    }
    if (provider === 'opencode') {
      const flattenedRows = historyRows.map(row => {
        const flat = { capturedAt: row.capturedAt };
        if (Array.isArray(row.quotas)) {
          row.quotas.forEach(q => { flat[q.name] = q.utilization; });
        }
        return flat;
      });
      const style = getComputedStyle(document.documentElement);
      const datasets = [];
      const configs = [
        { label: '5-Hour Limit', key: 'five_hour', hiddenKey: 'five_hour', color: style.getPropertyValue('--chart-subscription').trim() || '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
        { label: 'Weekly Limit', key: 'weekly', hiddenKey: 'weekly', color: style.getPropertyValue('--chart-search').trim() || '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
        { label: 'Monthly Limit', key: 'monthly', hiddenKey: 'monthly', color: style.getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' }
      ];
      configs.forEach(cfg => {
        const rawData = flattenedRows.map(d => ({ x: new Date(d.capturedAt), y: d[cfg.key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({ label: cfg.label, data: data, borderColor: cfg.color, backgroundColor: cfg.bg, fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4, hidden: State.hiddenQuotas.has(cfg.hiddenKey), spanGaps: true, segment: getSegmentStyle(gapSegments, cfg.color) });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'zenmux') {
      State.chart.data.datasets = zenmuxHistoryDatasets(historyRows, range);
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }
    if (provider === 'commandcode') {
      // Command Code history: array of { capturedAt, quotas: [{ name, utilization }] }.
      // Plot the three credit windows the cards show - five_hour, weekly and
      // monthly - as utilization percentages, matching the Command Code cards
      // and the way the other multi-window providers chart their quotas.
      const flattenedRows = historyRows.map(row => {
        const flat = { capturedAt: row.capturedAt };
        if (Array.isArray(row.quotas)) {
          row.quotas.forEach(q => { flat[q.name] = q.utilization || 0; });
        }
        return flat;
      });
      const datasets = [];
      const configs = commandCodeQuotaOrder.map((key) => {
        const color = commandCodeChartColorMap[key] || commandCodeChartColorFallback[0];
        return {
          label: commandCodeDisplayNames[key] || key,
          key: key,
          hiddenKey: key,
          color: color.border,
          bg: color.bg,
        };
      });
      configs.forEach(cfg => {
        const rawData = flattenedRows.map(d => ({ x: new Date(d.capturedAt), y: d[cfg.key] }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({ label: cfg.label, data: data, borderColor: cfg.color, backgroundColor: cfg.bg, fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4, hidden: State.hiddenQuotas.has(cfg.hiddenKey), spanGaps: true, segment: getSegmentStyle(gapSegments, cfg.color) });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'alibaba') {
      // Alibaba history: array of { capturedAt, quotas: [{ name, utilization }] }.
      // Plot the three windows the cards show - five_hour, weekly and monthly -
      // as utilization percentages.
      const flattenedRows = historyRows.map(row => {
        const flat = { capturedAt: row.capturedAt };
        if (Array.isArray(row.quotas)) {
          row.quotas.forEach(q => { flat[q.name] = q.utilization || 0; });
        }
        return flat;
      });
      const datasets = [];
      const configs = alibabaQuotaOrder.map((key) => {
        const color = alibabaChartColorMap[key] || alibabaChartColorFallback[0];
        return {
          label: alibabaDisplayNames[key] || key,
          key: key,
          hiddenKey: key,
          color: color.border,
          bg: color.bg,
        };
      });
      configs.forEach(cfg => {
        const rawData = flattenedRows.map(d => ({ x: new Date(d.capturedAt), y: d[cfg.key] }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        datasets.push({ label: cfg.label, data: data, borderColor: cfg.color, backgroundColor: cfg.bg, fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4, hidden: State.hiddenQuotas.has(cfg.hiddenKey), spanGaps: true, segment: getSegmentStyle(gapSegments, cfg.color) });
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'ollama') {
      State.chart.data.datasets = buildProviderCardDatasets(provider, historyRows, range);
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (isBalanceProvider(provider)) {
      const lastRow = historyRows[historyRows.length - 1];
      if (lastRow) State.balanceCurrency = lastRow.currency || '';
      State.chart.data.datasets = buildBalanceDatasets(provider, historyRows, range);
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart, { cap: false });
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'codex') {
      // Codex history: array of { capturedAt, five_hour, seven_day, ... }
      const quotaKeys = new Set();
      historyRows.forEach(d => {
        Object.keys(d).forEach(k => { if (isChartSeriesKey(k)) quotaKeys.add(k); });
      });
      const sortedKeys = sortQuotaKeysForProvider(quotaKeys, 'codex');
      let fallbackIdx = 0;
      const datasets = [];
      sortedKeys.forEach((key) => {
        const color = codexChartColorMap[key] || codexChartColorFallback[fallbackIdx++ % codexChartColorFallback.length];
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[key] || 0 }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = {
          label: quotaWord(codexDisplayNames[key] || key), orbitQuota: key,
          data: data,
          borderColor: color.border,
          backgroundColor: color.bg,
          fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4,
          hidden: State.hiddenQuotas.has(key),
          spanGaps: true,
          segment: getSegmentStyle(gapSegments, color.border)
        };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
      updateTimeScale(State.chart, range);
      State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
      State.chart.options.scales.y.max = State.chartYMax;
      State.chart.update();
      recordChartRendered(provider, range);
      return;
    }

    if (provider === 'zai') {
      const style = getComputedStyle(document.documentElement);
      const datasets = [];
      const configs = [
        { label: zaiQuotaLabel('tokensLimit', 'Tokens'), key: 'tokensPercent', hiddenKey: 'tokensLimit', color: style.getPropertyValue('--chart-subscription').trim() || '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
        { label: zaiQuotaLabel('timeLimit', 'Time'), key: 'timePercent', hiddenKey: 'timeLimit', color: style.getPropertyValue('--chart-search').trim() || '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
        { label: 'Tool Calls', key: 'toolCallsPercent', hiddenKey: 'toolCalls', color: style.getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' }
      ];
      configs.forEach(cfg => {
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[cfg.key] }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = { label: cfg.label, data: data, borderColor: cfg.color, backgroundColor: cfg.bg, fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4, hidden: State.hiddenQuotas.has(cfg.hiddenKey), spanGaps: true, segment: getSegmentStyle(gapSegments, cfg.color) };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
    } else {
      const datasets = [];
      const configs = [
        { label: 'Subscription', key: 'subscriptionPercent', hiddenKey: 'subscription', color: '#0D9488', bg: 'rgba(13, 148, 136, 0.06)' },
        { label: 'Search', key: 'searchPercent', hiddenKey: 'search', color: '#F59E0B', bg: 'rgba(245, 158, 11, 0.06)' },
        { label: 'Tool Calls', key: 'toolCallsPercent', hiddenKey: 'toolCalls', color: '#3B82F6', bg: 'rgba(59, 130, 246, 0.06)' }
      ];
      configs.forEach(cfg => {
        const rawData = historyRows.map(d => ({ x: new Date(d.capturedAt), y: d[cfg.key] }));
        const { data, gapSegments, pointRadii } = processDataWithGaps(rawData, range);
        const mainDataset = { label: cfg.label, data: data, borderColor: cfg.color, backgroundColor: cfg.bg, fill: true, tension: 0.4, borderWidth: 2, pointRadius: pointRadii, pointHoverRadius: 4, hidden: State.hiddenQuotas.has(cfg.hiddenKey), spanGaps: true, segment: getSegmentStyle(gapSegments, cfg.color) };
        datasets.push(mainDataset);
      });
      State.chart.data.datasets = datasets;
    }

    updateTimeScale(State.chart, range);
    State.chartYMax = computeYMax(State.chart.data.datasets, State.chart);
    State.chart.options.scales.y.max = State.chartYMax;
    State.chart.update();
    recordChartRendered(provider, range);
  } catch (err) {
    warnHistoryFailure(requestProvider, range, err && err.message ? err.message : String(err), 0);
    markHistoryFailureStale(requestProvider, range, requestSeq, requestAccount);
  }
}
