import { fetchHistory } from './charts/history.js';
import { fetchCurrent } from './current.js';
import { fetchDeepInsights } from './insights/view.js';
import { shouldShowCyclesTable, shouldShowOverviewTable, shouldShowSessionsTable } from './state.js';
import { fetchCycles } from './tables/cycles.js';
import { fetchCycleOverview } from './tables/overview.js';
import { fetchSessions } from './tables/sessions.js';

export const REFRESH_INTERVAL = 120000;

// Refresh all dashboard data (used when switching profiles)
export function refreshAll() {
  const refreshBtn = document.getElementById('refresh-btn');
  if (refreshBtn) refreshBtn.classList.add('spinning');
  const tasks = [fetchCurrent(), fetchDeepInsights(), fetchHistory()];
  if (shouldShowCyclesTable()) tasks.push(fetchCycles());
  if (shouldShowSessionsTable()) tasks.push(fetchSessions());
  if (shouldShowOverviewTable()) tasks.push(fetchCycleOverview());
  Promise.all(tasks).finally(() => {
    if (refreshBtn) setTimeout(() => refreshBtn.classList.remove('spinning'), 600);
  });
}
