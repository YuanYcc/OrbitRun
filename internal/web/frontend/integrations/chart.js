import { computeYMax, initChart } from '../charts/chart.js';
import { getSegmentStyle, processDataWithGaps, updateTimeScale } from '../charts/options.js';
import { formatCurrencyUSD, formatNumber } from '../format.js';
import { uiString } from '../i18n.js';
import { apiIntegrationsChartColorFallback } from './health.js';
import { normalizeAPIIntegrationsMetric } from './preferences.js';
import { State } from '../state.js';

function buildAPIIntegrationsChartDatasets(historyRows, range, metric) {
  const integrationNames = Object.keys(historyRows || {}).sort((a, b) => {
    const aTotal = (historyRows[a] || []).reduce((sum, row) => sum + Number(row.totalTokens || 0), 0);
    const bTotal = (historyRows[b] || []).reduce((sum, row) => sum + Number(row.totalTokens || 0), 0);
    if (bTotal !== aTotal) return bTotal - aTotal;
    return a.localeCompare(b);
  });

  let colorIndex = 0;
  return integrationNames.reduce((datasets, integrationName) => {
    const rows = Array.isArray(historyRows[integrationName]) ? historyRows[integrationName] : [];
    if (metric === 'totalCostUsd' && !rows.some((row) => row.totalCostUsd != null)) {
      return datasets;
    }
    const integrationTotalTokens = Number(State.apiIntegrationsCurrent?.[integrationName]?.totalTokens || 0);
    const visibleTotalTokens = rows.reduce((sum, row) => sum + Number(row.totalTokens || 0), 0);
    const accumulatedBaseline = Math.max(0, integrationTotalTokens - visibleTotalTokens);
    const color = apiIntegrationsChartColorFallback[colorIndex++ % apiIntegrationsChartColorFallback.length];
    let runningTotal = accumulatedBaseline;
    const rawData = rows.map((row) => {
      let value = 0;
      if (metric === 'tokenPerCall') {
        const requestCount = Number(row.requestCount || 0);
        value = requestCount > 0 ? Number(row.totalTokens || 0) / requestCount : 0;
      } else if (metric === 'accumulatedTokens') {
        runningTotal += Number(row.totalTokens || 0);
        value = runningTotal;
      } else {
        value = Number(row[metric] || 0);
      }
      return {
        x: new Date(row.capturedAt),
        y: value,
      };
    });
    const processed = processDataWithGaps(rawData, range);
    datasets.push({
      label: integrationName,
      data: processed.data,
      borderColor: color.border,
      backgroundColor: color.bg,
      fill: true,
      tension: 0.4,
      borderWidth: 2,
      pointRadius: processed.pointRadii,
      pointHoverRadius: 4,
      spanGaps: true,
      segment: getSegmentStyle(processed.gapSegments, color.border),
    });
    return datasets;
  }, []);
}

export function renderAPIIntegrationsChart(range = State.currentRange || '6h') {
  if (!State.chart) initChart();
  if (!State.chart) return;

  const metric = normalizeAPIIntegrationsMetric(State.apiIntegrationsSelectedMetric);
  State.apiIntegrationsSelectedMetric = metric;
  const datasets = buildAPIIntegrationsChartDatasets(State.apiIntegrationsHistory || {}, range, metric);
  State.chart.data.datasets = datasets;
  updateTimeScale(State.chart, range);
  State.chartYMax = computeYMax(State.chart.data.datasets, State.chart, { cap: false });
  State.chart.options.scales.y.max = State.chartYMax;
  const yAxisTitles = {
    tokenPerCall: uiString('copy.e8c0b1c887eb97', 'Tokens per call'),
    requestCount: uiString('copy.ada27592c9578e', 'API calls'),
    accumulatedTokens: uiString('copy.83d4dbf27653e3', 'Accumulated tokens'),
    totalCostUsd: uiString('copy.069b57ba1dda66', 'Cost (USD)'),
    totalTokens: uiString('ingest.cardTokens', 'Total tokens'),
  };
  const chartConfig = State.chart.config.options || {};
  const configScales = chartConfig.scales || {};
  const currentYScale = configScales.y || {};
  const currentYTitle = currentYScale.title || {};
  const currentYTicks = currentYScale.ticks || {};
  const configPlugins = chartConfig.plugins || {};
  const currentTooltip = configPlugins.tooltip || {};
  const currentTooltipCallbacks = currentTooltip.callbacks || {};

  const tickFormatter = (value) => {
    if (metric === 'totalCostUsd') return formatCurrencyUSD(Number(value || 0));
    if (metric === 'tokenPerCall') return formatNumber(Number(value || 0).toFixed(1));
    return formatNumber(Number(value || 0));
  };
  const tooltipLabelFormatter = (ctx) => {
    if (ctx.parsed.y == null) return null;
    if (metric === 'totalCostUsd') {
      return `${ctx.dataset.label}: ${formatCurrencyUSD(Number(ctx.parsed.y || 0))}`;
    }
    if (metric === 'tokenPerCall') {
      return `${ctx.dataset.label}: ${formatNumber(Number(ctx.parsed.y || 0).toFixed(1))} (${uiString('copy.e8c0b1c887eb97', 'Tokens per call')})`;
    }
    return `${ctx.dataset.label}: ${formatNumber(Number(ctx.parsed.y || 0))}`;
  };

  State.chart.config.options.scales = {
    ...configScales,
    y: {
      ...currentYScale,
      max: State.chartYMax,
      title: {
        ...currentYTitle,
        display: true,
        text: yAxisTitles[metric] || yAxisTitles.tokenPerCall,
      },
      ticks: {
        ...currentYTicks,
        callback: tickFormatter,
      },
    },
  };

  State.chart.config.options.plugins = {
    ...configPlugins,
    tooltip: {
      ...currentTooltip,
      callbacks: {
        ...currentTooltipCallbacks,
        label: tooltipLabelFormatter,
      },
    },
  };

  State.chart.update();
}
