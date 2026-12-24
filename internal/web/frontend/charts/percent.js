import { getSegmentStyle, processDataWithGaps } from './options.js';
import { State } from '../state.js';
import { getThemeColors } from '../ui/colors.js';

// renderPercentModalChart draws a single 0-100% usage line into the detail
// modal. rawData is [{x: Date, y: percent}].
export function renderPercentModalChart(ctx, label, rawData, range) {
  const rangeKey = range.toLowerCase();
  const timeUnit = ['7d', '30d', '15d'].includes(rangeKey) ? 'day' : 'hour';
  const colors = getThemeColors();
  if (State.modalChart) State.modalChart.destroy();
  const processed = processDataWithGaps(rawData, range);
  const borderColor = '#6e40c9';

  State.modalChart = new Chart(ctx, {
    type: 'line',
    data: {
      datasets: [{
        label,
        data: processed.data,
        borderColor: borderColor,
        backgroundColor: 'rgba(110, 64, 201, 0.1)',
        tension: 0.3,
        borderWidth: 2.5,
        pointRadius: processed.pointRadii,
        pointHoverRadius: 5,
        fill: true,
        spanGaps: true,
        segment: getSegmentStyle(processed.gapSegments, borderColor)
      }]
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      plugins: { legend: { display: false } },
      scales: {
        x: { type: 'time', time: { unit: timeUnit, displayFormats: { minute: 'HH:mm', hour: ['7d', '30d', '15d', '24h', '3d'].includes(rangeKey) ? 'MMM d, HH:mm' : 'HH:mm', day: 'MMM d' } }, grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text, maxTicksLimit: 6, source: 'auto' }, title: { display: true, text: 'Time', color: colors.text } },
        y: { beginAtZero: true, max: 100, grid: { color: colors.grid, drawBorder: false }, ticks: { color: colors.text }, title: { display: true, text: 'Usage %', color: colors.text } }
      }
    }
  });
}
