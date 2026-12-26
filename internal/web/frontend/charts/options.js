import { getCurrentProvider } from '../state.js';
import { formatChartXAxisLabel } from '../time/format.js';

// ── Chart Init & Update ──

// Chart.js draws a point-style legend marker with radius boxHeight * sqrt(2) / 2,
// and boxHeight defaults to the font size (12px), so with boxWidth 8 the circle
// was ~17px wide in an 8px slot and ran into its label. boxHeight 6 keeps the
// circle inside the box, which leaves Chart.js's half-font gap before the text;
// padding spaces the items apart.
export function legendLabelOptions(colors) {
  return { color: colors.text, usePointStyle: true, boxWidth: 8, boxHeight: 6, padding: 16 };
}

export function buildChartOptions(colors, yMax, range) {
  const rangeKey = (range || '6h').toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : ['24h', '3d'].includes(rangeKey) ? 'hour' : 'hour';
  const displayFormats = {
    minute: 'HH:mm',
    hour: ['7d', '30d', '15d', '24h', '3d'].includes(rangeKey) ? 'MMM d, HH:mm' : 'HH:mm',
    day: 'MMM d'
  };
  return {
    responsive: true,
    maintainAspectRatio: false,
    interaction: { mode: 'index', intersect: false },
    plugins: {
      legend: { labels: legendLabelOptions(colors) },
      tooltip: {
        mode: 'index', intersect: false,
        backgroundColor: colors.surfaceContainer || '#1E1E1E',
        titleColor: colors.onSurface || '#E6E1E5',
        bodyColor: colors.text || '#CAC4D0',
        borderColor: colors.outline || '#938F99',
        borderWidth: 1, padding: 12, displayColors: true, usePointStyle: true,
        callbacks: {
          label: ctx => ctx.parsed.y != null ? `${ctx.dataset.label}: ${ctx.parsed.y.toFixed(1)}%` : null
        }
      }
    },
    scales: {
      x: {
        type: 'time',
        time: { unit: timeUnit, displayFormats },
        grid: { color: colors.grid, drawBorder: false },
        ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' }
      },
      y: { grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, callback: v => v + '%' }, min: 0, max: yMax || 100 }
    }
  };
}

// Get configured poll interval from page (in seconds), default 120s
function getPollIntervalMs() {
  const app = document.querySelector('.app');
  const intervalSec = app ? parseInt(app.dataset.pollInterval, 10) : 120;
  return (intervalSec || 120) * 1000;
}

// Analyze data and return gap indices + point visibility
// Solid lines for continuous data, dotted/faded for gaps
// Chart series keys: every row field except the timestamp and metadata
// fields, which the API prefixes with an underscore (e.g. Anthropic's
// "_source": "statusline" | "api").
export function isChartSeriesKey(key) {
  return key !== 'capturedAt' && !String(key).startsWith('_');
}

export function processDataWithGaps(dataPoints, range = '6h') {
  // Dynamic gap threshold: multiplier × poll interval
  // 1h: 3 polls, 6h: 5 polls, 24h: 10 polls, 7d: 30 polls, 30d: 60 polls
  const pollMs = getPollIntervalMs();
  const multipliers = {
    '1h': 3,
    '6h': 5,
    '24h': 10,
    '7d': 30,
    '30d': 60
  };
  let gapThresholdMs = pollMs * (multipliers[range] || 5);

  if (!dataPoints || dataPoints.length === 0) return { data: [], gapSegments: new Set(), pointRadii: [] };
  if (dataPoints.length === 1) return { data: dataPoints, gapSegments: new Set(), pointRadii: [2] };

  const gapSegments = new Set();
  const pointRadii = [];
  const getTime = pt => pt.x instanceof Date ? pt.x.getTime() : new Date(pt.x).getTime();

  // Long ranges arrive sampled (about 200 points evenly spread), so normal
  // spacing can exceed the poll-based threshold: 7d samples sit ~50 minutes
  // apart against a 30-minute threshold, which drew every segment as a gap.
  // A real gap is one much longer than the series' typical spacing.
  const spacings = [];
  for (let i = 1; i < dataPoints.length; i++) {
    const d = getTime(dataPoints[i]) - getTime(dataPoints[i - 1]);
    if (d > 0) spacings.push(d);
  }
  if (spacings.length > 0) {
    spacings.sort((a, b) => a - b);
    const median = spacings[Math.floor(spacings.length / 2)];
    gapThresholdMs = Math.max(gapThresholdMs, median * 3);
  }

  for (let i = 0; i < dataPoints.length; i++) {
    const prevGap = i === 0 ? Infinity : getTime(dataPoints[i]) - getTime(dataPoints[i - 1]);
    const nextGap = i === dataPoints.length - 1 ? Infinity : getTime(dataPoints[i + 1]) - getTime(dataPoints[i]);

    // Mark segment as gap
    if (nextGap > gapThresholdMs) {
      gapSegments.add(i);
    }

    // Show point if isolated or at edge of a short burst
    const isIsolated = prevGap > gapThresholdMs && nextGap > gapThresholdMs;
    const isEdgeOfBurst = (prevGap > gapThresholdMs || nextGap > gapThresholdMs);
    pointRadii.push(isIsolated ? 2 : (isEdgeOfBurst ? 1 : 0));
  }

  return { data: dataPoints, gapSegments, pointRadii };
}

// Create segment styling: solid for continuous, dotted/faded for gaps
export function getSegmentStyle(gapSegments, baseColor) {
  let fadedColor = baseColor;
  if (baseColor.startsWith('#')) {
    const r = parseInt(baseColor.slice(1, 3), 16);
    const g = parseInt(baseColor.slice(3, 5), 16);
    const b = parseInt(baseColor.slice(5, 7), 16);
    fadedColor = `rgba(${r}, ${g}, ${b}, 0.35)`;
  }
  return {
    borderColor: ctx => gapSegments.has(ctx.p0DataIndex) ? fadedColor : baseColor,
    borderDash: ctx => gapSegments.has(ctx.p0DataIndex) ? [5, 3] : []
  };
}

export function updateTimeScale(chart, range) {
  if (!chart || !chart.options || !chart.options.scales || !chart.options.scales.x) return;
  const rangeKey = (range || '6h').toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';
  if (getCurrentProvider() === 'codex') {
    chart.options.scales.x.ticks ||= {};
    chart.options.scales.x.ticks.callback = v => formatChartXAxisLabel(v,rangeKey);
    const tooltip = chart.options.plugins?.tooltip;
    if (tooltip) {
      tooltip.callbacks ||= {};
      tooltip.callbacks.title = items => items.length ? formatChartXAxisLabel(items[0].parsed.x,'24h') : '';
    }
  }
  chart.options.scales.x.time = {
    unit: timeUnit,
    displayFormats: {
      minute: 'HH:mm',
      hour: ['7d', '30d', '15d', '24h', '3d'].includes(rangeKey) ? 'MMM d, HH:mm' : 'HH:mm',
      day: 'MMM d'
    }
  };
}
