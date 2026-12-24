import { legendLabelOptions } from './options.js';
import { formatCurrencyUSD, formatNumber } from '../format.js';
import { uiString } from '../i18n.js';
import { formatBalanceAmount, isBalanceProvider } from '../providers/balance.js';
import { zaiQuotaLabel } from '../quotas/labels.js';
import { State, getCurrentProvider } from '../state.js';
import { getThemeColors } from '../ui/colors.js';

// ── Chart: Crosshair Plugin ──

export const crosshairPlugin = {
  id: 'crosshair',
  afterDraw(chart, args, options) {
    const { ctx, chartArea, tooltip } = chart;
    if (!tooltip || !tooltip.opacity || tooltip.dataPoints.length === 0) return;
    const x = tooltip.dataPoints[0].element.x;
    ctx.save();
    ctx.beginPath();
    ctx.setLineDash([4, 4]);
    ctx.strokeStyle = getComputedStyle(document.documentElement).getPropertyValue('--border-default').trim() || '#E5E7EB';
    ctx.lineWidth = 1;
    ctx.moveTo(x, chartArea.top);
    ctx.lineTo(x, chartArea.bottom);
    ctx.stroke();
    ctx.restore();
  }
};

// Axis maxima Chart.js can split into even ticks: with its default 10 spaces it
// steps by niceNum(max / 10) (1, 2 or 5 x 10^n), so 75 ends 0..70 then a stray 75.
const NICE_AXIS_STEPS = [1, 1.2, 1.4, 1.6, 1.8, 2, 2.5, 3, 3.5, 4, 4.5, 5, 6, 7, 8, 9, 10];

function niceAxisMax(value) {
  const magnitude = 10 ** Math.floor(Math.log10(value));
  const step = NICE_AXIS_STEPS.find(s => s * magnitude >= value - 1e-9) || 10;
  return Number((step * magnitude).toPrecision(12));
}

export function computeYMax(datasets, chart, options = {}) {
  // Filter out hidden datasets - check both ds.hidden and chart metadata visibility
  const visibleDatasets = datasets.filter((ds, i) => {
    if (ds.hidden) return false;
    if (chart && chart.getDatasetMeta(i).hidden) return false;
    return ds.data && ds.data.length > 0;
  });

  const cap = options.cap === false ? Number.POSITIVE_INFINITY : 100;

  // If no visible datasets, return default 10%
  if (visibleDatasets.length === 0) return 10;

  let maxVal = 0;
  visibleDatasets.forEach(ds => {
    ds.data.forEach(v => {
      // Handle both {x, y} objects and raw numbers
      const val = typeof v === 'number' ? v : (v && typeof v.y === 'number' ? v.y : 0);
      if (val > maxVal) maxVal = val;
    });
  });

  // If max is 0 or very low, show up to 10% to give visual context
  if (maxVal <= 0) return 10;
  if (maxVal < 5) return 10;

  // Add 30% headroom above the max value for better visualization, then round
  // up to a maximum the axis divides into even ticks.
  const paddedMax = maxVal * 1.3;
  const yMax = Math.min(Math.max(niceAxisMax(paddedMax), 10), cap);

  return yMax;
}

export function initChart() {
  if (getCurrentProvider() === 'both') return; // Both mode uses dual charts
  const ctx = document.getElementById('usage-chart');
  if (!ctx || typeof Chart === 'undefined') return;

  Chart.register(crosshairPlugin);

  const colors = getThemeColors();

  // Map dataset indices to quota types for visibility toggle
  const provider = getCurrentProvider();
  let defaultDatasets;
  if (provider === 'api-integrations') {
    defaultDatasets = [];
  } else if (provider === 'antigravity') {
    defaultDatasets = []; // Antigravity datasets are dynamic - populated when history data arrives
  } else if (provider === 'minimax') {
    defaultDatasets = []; // MiniMax datasets are dynamic - populated when history data arrives
  } else if (provider === 'gemini') {
    defaultDatasets = []; // Gemini datasets are dynamic - populated when history data arrives
  } else if (provider === 'cursor') {
    defaultDatasets = []; // Cursor datasets are dynamic - populated when history data arrives
  } else if (provider === 'openrouter') {
    defaultDatasets = []; // OpenRouter datasets are dynamic - populated when history data arrives
  } else if (provider === 'grok') {
    defaultDatasets = []; // Grok datasets are dynamic - populated when history data arrives
  } else if (provider === 'kimi') {
    defaultDatasets = []; // Kimi datasets are dynamic - populated when history data arrives
  } else if (provider === 'mistral') {
    defaultDatasets = [];
  } else if (provider === 'opencode') {
    defaultDatasets = []; // OpenCode datasets are dynamic
  } else if (provider === 'ollama') {
    defaultDatasets = []; // Ollama datasets are dynamic
  } else if (provider === 'zenmux' || provider === 'commandcode') {
    defaultDatasets = []; // Command Code datasets are dynamic (five_hour/weekly/monthly)
  } else if (provider === 'alibaba') {
    defaultDatasets = []; // Alibaba datasets are dynamic (five_hour/weekly/monthly)
  } else if (isBalanceProvider(provider)) {
    defaultDatasets = []; // Balance datasets are built when history data arrives
  } else if (provider === 'zai') {
    defaultDatasets = [
      { label: zaiQuotaLabel('tokensLimit', 'Tokens Limit'), data: [], borderColor: getComputedStyle(document.documentElement).getPropertyValue('--chart-subscription').trim() || '#0D9488', backgroundColor: 'rgba(13, 148, 136, 0.06)', fill: true, tension: 0.4, borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, hidden: State.hiddenQuotas.has('tokensLimit') },
      { label: zaiQuotaLabel('timeLimit', 'Time Limit'), data: [], borderColor: getComputedStyle(document.documentElement).getPropertyValue('--chart-search').trim() || '#F59E0B', backgroundColor: 'rgba(245, 158, 11, 0.06)', fill: true, tension: 0.4, borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, hidden: State.hiddenQuotas.has('timeLimit') },
      { label: 'Tool Calls', data: [], borderColor: getComputedStyle(document.documentElement).getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', backgroundColor: 'rgba(59, 130, 246, 0.06)', fill: true, tension: 0.4, borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, hidden: State.hiddenQuotas.has('toolCalls') }
    ];
  } else {
    defaultDatasets = [
      { label: 'Subscription', data: [], borderColor: getComputedStyle(document.documentElement).getPropertyValue('--chart-subscription').trim() || '#0D9488', backgroundColor: 'rgba(13, 148, 136, 0.06)', fill: true, tension: 0.4, borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, hidden: State.hiddenQuotas.has('subscription') },
      { label: 'Search', data: [], borderColor: getComputedStyle(document.documentElement).getPropertyValue('--chart-search').trim() || '#F59E0B', backgroundColor: 'rgba(245, 158, 11, 0.06)', fill: true, tension: 0.4, borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, hidden: State.hiddenQuotas.has('search') },
      { label: 'Tool Calls', data: [], borderColor: getComputedStyle(document.documentElement).getPropertyValue('--chart-toolcalls').trim() || '#3B82F6', backgroundColor: 'rgba(59, 130, 246, 0.06)', fill: true, tension: 0.4, borderWidth: 2, pointRadius: 0, pointHoverRadius: 4, hidden: State.hiddenQuotas.has('toolCalls') }
    ];
  }
  const quotaMap = provider === 'zai'
    ? ['tokensLimit', 'timeLimit', 'toolCalls']
    : provider === 'minimax'
      ? []
    : provider === 'gemini'
      ? []
    : provider === 'cursor'
      ? []
    : provider === 'openrouter'
      ? []
    : provider === 'grok'
      ? []
    : provider === 'kimi'
      ? []
    : provider === 'mistral'
      ? []
    : provider === 'opencode'
      ? []
    : provider === 'ollama'
      ? []
    : isBalanceProvider(provider)
      ? []
    : provider === 'api-integrations'
      ? []
    : ['subscription', 'search', 'toolCalls'];

  const isAPIIntegrations = provider === 'api-integrations';
  const isBalance = isBalanceProvider(provider);
  State.chart = new Chart(ctx, {
    type: 'line',
    data: {
      labels: [],
      datasets: defaultDatasets
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      interaction: { mode: 'index', intersect: false },
      plugins: {
        legend: {
          labels: legendLabelOptions(colors),
          onClick: function(e, legendItem, legend) {
            // Default toggle behavior
            const index = legendItem.datasetIndex;
            const ci = legend.chart;
            const meta = ci.getDatasetMeta(index);
            meta.hidden = meta.hidden === null ? !ci.data.datasets[index].hidden : null;
            ci.update('none');
            // Recalculate Y-axis based on visible datasets
            State.chartYMax = computeYMax(ci.data.datasets, ci, isBalance ? { cap: false } : {});
            ci.options.scales.y.max = State.chartYMax;
            ci.update();
          }
        },
        tooltip: {
          mode: 'index',
          intersect: false,
          backgroundColor: colors.surfaceContainer || '#1E1E1E',
          titleColor: colors.onSurface || '#E6E1E5',
          bodyColor: colors.text || '#CAC4D0',
          borderColor: colors.outline || '#938F99',
          borderWidth: 1,
          padding: 12,
          displayColors: true,
          usePointStyle: true,
          callbacks: {
            label: function(ctx) {
              if (ctx.parsed.y == null) return null;
              if (isAPIIntegrations) {
                const metric = State.apiIntegrationsSelectedMetric || 'tokenPerCall';
                if (metric === 'totalCostUsd') {
                  return `${ctx.dataset.label}: ${formatCurrencyUSD(Number(ctx.parsed.y || 0))}`;
                }
                if (metric === 'tokenPerCall') {
                  return `${ctx.dataset.label}: ${formatNumber(Number(ctx.parsed.y || 0).toFixed(1))} (${uiString('copy.e8c0b1c887eb97', 'Tokens per call')})`;
                }
                return `${ctx.dataset.label}: ${formatNumber(Number(ctx.parsed.y || 0))}`;
              }
              if (isBalance) {
                return `${ctx.dataset.label}: ${formatBalanceAmount(ctx.parsed.y, State.balanceCurrency)}`;
              }
              return `${ctx.dataset.label}: ${ctx.parsed.y.toFixed(1)}%`;
            }
          }
        }
      },
      scales: {
        x: {
          type: 'time',
          time: { unit: 'hour', displayFormats: { minute: 'HH:mm', hour: 'HH:mm', day: 'MMM d' } },
          grid: { color: colors.grid, drawBorder: false },
          ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' }
        },
        y: {
          grid: { color: colors.grid, drawBorder: false },
          ticks: {
            color: colors.text,
            callback: v => isAPIIntegrations
              ? ((State.apiIntegrationsSelectedMetric || 'tokenPerCall') === 'totalCostUsd'
                ? formatCurrencyUSD(Number(v || 0))
                : ((State.apiIntegrationsSelectedMetric || 'tokenPerCall') === 'tokenPerCall'
                  ? formatNumber(Number(v || 0).toFixed(1))
                  : formatNumber(Number(v || 0))))
              : (isBalance ? formatBalanceAmount(v, State.balanceCurrency) : v + '%')
          },
          title: {
            display: isAPIIntegrations,
            text: isAPIIntegrations ? uiString('copy.e8c0b1c887eb97', 'Tokens per call') : '',
            color: colors.text,
          },
          min: 0,
          max: State.chartYMax
        }
      }
    }
  });
}
