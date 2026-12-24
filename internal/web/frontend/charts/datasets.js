import { getSegmentStyle, isChartSeriesKey, processDataWithGaps } from './options.js';
import { anthropicQuotaLabel } from '../quotas/anthropic.js';
import { sortQuotaKeysForProvider } from '../quotas/order.js';
import { getQuotaDisplayName } from '../quotas/overview.js';
import { State } from '../state.js';

export function buildFixedDatasetsForRows(rows, range, configs) {
  const datasets = [];
  configs.forEach((cfg) => {
    const rawData = rows.map(d => ({ x: new Date(d.capturedAt), y: d[cfg.key] }));
    const processed = processDataWithGaps(rawData, range);
    datasets.push({
      label: cfg.label,
      data: processed.data,
      borderColor: cfg.color,
      backgroundColor: cfg.bg,
      fill: true,
      tension: 0.4,
      borderWidth: 2,
      pointRadius: processed.pointRadii,
      pointHoverRadius: 4,
      spanGaps: true,
      segment: getSegmentStyle(processed.gapSegments, cfg.color),
    });
  });
  return datasets;
}

export function buildDynamicDatasetsForRows(rows, range, labelMap, colorMap, colorFallback, providerKey) {
  const keys = new Set();
  rows.forEach((row) => {
    Object.keys(row).forEach((key) => {
      if (isChartSeriesKey(key)) keys.add(key);
    });
  });

  const datasets = [];
  let idx = 0;
  sortQuotaKeysForProvider(keys, providerKey).forEach((key) => {
    const color = colorMap[key] || colorFallback[idx++ % colorFallback.length];
    const rawData = rows.map(d => ({ x: new Date(d.capturedAt), y: providerKey === 'ollama' ? (d[key] ?? null) : (d[key] || 0) }));
    const processed = processDataWithGaps(rawData, range);
    datasets.push({
      label: (labelMap[key] || (providerKey === 'anthropic' ? anthropicQuotaLabel(key) : getQuotaDisplayName(key, providerKey)) || key),
      data: processed.data,
      borderColor: color.border,
      backgroundColor: color.bg,
      fill: true,
      tension: 0.4,
      borderWidth: 2,
      pointRadius: processed.pointRadii,
      pointHoverRadius: 4,
      hidden: providerKey === 'ollama' ? State.hiddenQuotas.has(key) : undefined,
      spanGaps: providerKey !== 'ollama',
      segment: getSegmentStyle(processed.gapSegments, color.border),
    });
  });
  return datasets;
}
