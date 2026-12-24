import { loadAnthropicAccounts } from './accounts/anthropic.js';
import { fetchHistory } from './charts/history.js';
import { fetchCurrent } from './current.js';
import { fetchDeepInsights } from './insights/view.js';
import { _lazyLoaded } from './lazy-load.js';
import { refreshResetChipTips } from './providers/codex.js';
import { REFRESH_INTERVAL } from './refresh.js';
import {
  State,
  getCurrentProvider,
  shouldShowCyclesTable,
  shouldShowOverviewTable,
  shouldShowSessionsTable,
} from './state.js';
import { fetchCycles } from './tables/cycles.js';
import { fetchCycleOverview } from './tables/overview.js';
import { fetchSessions } from './tables/sessions.js';

export function startAutoRefresh() {
  if (State.refreshInterval) clearInterval(State.refreshInterval);
  State.refreshInterval = setInterval(() => {
    // Always refresh above-fold data
    fetchCurrent(); fetchDeepInsights(); fetchHistory();
    // A Claude login first used after page load joins the picker.
    if (getCurrentProvider() === 'anthropic') loadAnthropicAccounts(true);
    // Only refresh below-fold sections that have been loaded
    if (shouldShowCyclesTable() && _lazyLoaded.has('.cycles-section')) fetchCycles();
    if (shouldShowOverviewTable() && _lazyLoaded.has('.cycle-overview-section')) fetchCycleOverview();
    if (shouldShowSessionsTable() && _lazyLoaded.has('.sessions-section')) fetchSessions();
  }, REFRESH_INTERVAL);
  // Peak chips count down from the page clock, so their 30s ticker makes no
  // API calls and keeps the state in step between refreshes.
  if (State.peakTickInterval) clearInterval(State.peakTickInterval);
  State.peakTickInterval = setInterval(() => {
    if (window.OnWatchPeak) window.OnWatchPeak.refreshPeakChips();
    refreshResetChipTips();
  }, 30000);
  if (window.OnWatchPeak) {
    window.OnWatchPeak.initPeakChipTooltips();
    window.OnWatchPeak.refreshPeakChips();
  }
}
