import { accountOverviewCardHTML } from './accounts/overview.js';
import { renderAllProvidersView } from './combined/view.js';
import { renderCodexAccountSections, renderCodexQuotaCards } from './providers/codex.js';
import { fetchCodexUsage } from './providers/codex-usage.js';
import { State } from './state.js';

// Register dashboard listeners before the optional platform center publishes changes.
import './events.js';
import './card-entrance.js';
import './platforms/center.js';

// Only the browser test fixture requests access to these renderers.
if (typeof window.onOrbitRunTestReady === 'function') {
  window.onOrbitRunTestReady({
    State, accountOverviewCardHTML, renderAllProvidersView, renderCodexAccountSections, fetchCodexUsage, renderCodexQuotaCards,
  });
}
