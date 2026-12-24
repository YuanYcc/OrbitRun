import { escapeHTML, renderMarkup } from '../dom.js';

export function setupOverrides() {
  const addBtn = document.getElementById('add-override-btn');
  if (addBtn) {
    addBtn.addEventListener('click', () => addOverrideRow('', 'anthropic', 80, 95, false, false, false, false));
  }
}

const _overrideQuotasByProvider = {
  anthropic: [
    { key: 'five_hour', label: '5-Hour Limit' },
    { key: 'seven_day', label: 'Weekly All-Model' },
    { key: 'seven_day_sonnet', label: 'Weekly Sonnet' },
    { key: 'monthly_limit', label: 'Monthly Limit' },
    { key: 'extra_usage', label: 'Extra Usage' },
  ],
  codex: [
    { key: 'five_hour', label: '5-Hour Limit' },
    { key: 'seven_day', label: 'Weekly All-Model' },
    { key: 'code_review', label: 'Review Requests' },
  ],
  copilot: [
    { key: 'premium_interactions', label: 'Premium Requests' },
    { key: 'chat', label: 'Chat' },
    { key: 'completions', label: 'Completions' },
  ],
  minimax: [
    { key: 'coding_plan', label: 'Coding Plan (Shared Pool)' },
  ],
  antigravity: [
    { key: 'antigravity_claude_gpt', label: 'Claude + GPT Quota' },
    { key: 'antigravity_gemini', label: 'Gemini Quota' },
  ],
  gemini: [
    { key: 'gemini-3-pro-preview', label: 'Gemini 3 Pro' },
    { key: 'gemini-2.5-pro', label: 'Gemini 2.5 Pro' },
    { key: 'gemini-3-flash-preview', label: 'Gemini 3 Flash' },
    { key: 'gemini-2.5-flash', label: 'Gemini 2.5 Flash' },
    { key: 'gemini-3.1-flash-lite-preview', label: 'Gemini 3.1 Flash Lite' },
    { key: 'gemini-2.5-flash-lite', label: 'Gemini 2.5 Flash Lite' },
  ],
  synthetic: [
    { key: 'subscription', label: 'Subscription' },
    { key: 'search', label: 'Search Queries' },
    { key: 'toolcall', label: 'Tool Calls' },
  ],
  zai: [
    { key: 'tokens', label: 'Tokens Limit' },
    { key: 'time', label: 'Time Limit' },
  ],
  mistral: [ {key:'api_included',label:'Included API',groupBy:'api_included'}, {key:'vibe_included',label:'Included Vibe Code',groupBy:'vibe_included'} ],
  opencode: [
    { key: 'five_hour', label: '5-Hour Limit' },
    { key: 'weekly', label: 'Weekly Limit' },
    { key: 'monthly', label: 'Monthly Limit' },
  ],
  ollama: [
    { key: 'session', label: 'Session Usage' },
    { key: 'weekly', label: 'Weekly Usage' },
    { key: 'monthly', label: 'Monthly Included Usage' },
  ],
  muse: [
    { key: 'window_5h', label: '5h Prompts' },
    { key: 'weekly', label: 'Weekly' },
  ],
};

function _isAbsoluteProvider(provider) {
  return provider === 'synthetic' || provider === 'zai';
}

function _updateOverrideQuotas(row) {
  const provSelect = row.querySelector('.override-provider-select');
  const quotaSelect = row.querySelector('.override-quota');
  const warnInput = row.querySelector('.override-warning');
  const critInput = row.querySelector('.override-critical');
  const absInput = row.querySelector('.override-is-absolute');
  const provider = provSelect.value;
  const quotas = _overrideQuotasByProvider[provider] || [];
  const prevQuota = quotaSelect.value;

  renderMarkup(quotaSelect, '<option value="">Select quota...</option>');
  quotas.forEach(q => {
    const opt = document.createElement('option');
    opt.value = q.key;
    opt.textContent = q.label;
    if (q.key === prevQuota) opt.selected = true;
    quotaSelect.appendChild(opt);
  });

  const isAbs = _isAbsoluteProvider(provider);
  absInput.value = isAbs ? 'true' : 'false';
  if (isAbs) {
    warnInput.removeAttribute('max');
    warnInput.placeholder = 'Warn';
    warnInput.title = 'Warning threshold (absolute value)';
    critInput.removeAttribute('max');
    critInput.placeholder = 'Crit';
    critInput.title = 'Critical threshold (absolute value)';
  } else {
    warnInput.setAttribute('max', '100');
    warnInput.placeholder = 'Warn%';
    warnInput.title = 'Warning threshold (%)';
    critInput.setAttribute('max', '100');
    critInput.placeholder = 'Crit%';
    critInput.title = 'Critical threshold (%)';
  }
}

export function addOverrideRow(quotaKey, provider, warning, critical, isAbsolute, disableReset, disableWarning, disableCrit) {
  const list = document.getElementById('override-list');
  if (!list) return;

  // Determine provider from quota key if not provided
  if (!provider && quotaKey) {
    for (const [prov, quotas] of Object.entries(_overrideQuotasByProvider)) {
      if (quotas.some(q => q.key === quotaKey)) { provider = prov; break; }
    }
  }

  const row = document.createElement('div');
  row.className = 'settings-override-row';
  renderMarkup(row, `
    <select class="settings-input override-provider-select" style="flex:1">
      <option value="anthropic" ${provider === 'anthropic' ? 'selected' : ''}>Anthropic</option>
      <option value="codex" ${provider === 'codex' ? 'selected' : ''}>Codex</option>
      <option value="copilot" ${provider === 'copilot' ? 'selected' : ''}>Copilot</option>
      <option value="minimax" ${provider === 'minimax' ? 'selected' : ''}>MiniMax</option>
      <option value="antigravity" ${provider === 'antigravity' ? 'selected' : ''}>Antigravity</option>
      <option value="gemini" ${provider === 'gemini' ? 'selected' : ''}>Gemini</option>
      <option value="cursor" ${provider === 'cursor' ? 'selected' : ''}>Cursor</option>
      <option value="openrouter" ${provider === 'openrouter' ? 'selected' : ''}>OpenRouter</option>
      <option value="moonshot" ${provider === 'moonshot' ? 'selected' : ''}>Moonshot</option>
      <option value="deepseek" ${provider === 'deepseek' ? 'selected' : ''}>DeepSeek</option>
      <option value="synthetic" ${provider === 'synthetic' ? 'selected' : ''}>Synthetic</option>
      <option value="zai" ${provider === 'zai' ? 'selected' : ''}>Z.ai</option>
    </select>
    <select class="settings-input override-quota" style="flex:2">
      <option value="">Select quota...</option>
    </select>
    <input type="number" class="settings-input settings-input-sm override-warning" value="${escapeHTML(warning)}" min="0" placeholder="Warn%">
    <input type="number" class="settings-input settings-input-sm override-critical" value="${escapeHTML(critical)}" min="0" placeholder="Crit%">
    <label class="override-toggle" title="Send warning notifications"><input type="checkbox" class="override-enable-warning" ${!disableWarning ? 'checked' : ''}> Warn</label>
    <label class="override-toggle" title="Send critical notifications"><input type="checkbox" class="override-enable-critical" ${!disableCrit ? 'checked' : ''}> Crit</label>
    <label class="override-toggle" title="Send reset notifications"><input type="checkbox" class="override-enable-reset" ${!disableReset ? 'checked' : ''}> Reset</label>
    <input type="hidden" class="override-provider" value="${escapeHTML(provider || 'anthropic')}">
    <input type="hidden" class="override-is-absolute" value="${isAbsolute ? 'true' : 'false'}">
    <button class="override-remove" title="Remove override" type="button">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12"/></svg>
    </button>
  `);

  const provSelect = row.querySelector('.override-provider-select');
  const hiddenProv = row.querySelector('.override-provider');
  provSelect.addEventListener('change', () => {
    hiddenProv.value = provSelect.value;
    _updateOverrideQuotas(row);
  });

  row.querySelector('.override-remove').addEventListener('click', () => row.remove());
  list.appendChild(row);

  // Populate quota options for the selected provider
  _updateOverrideQuotas(row);

  // Re-select the quota key if restoring
  if (quotaKey) {
    const quotaSelect = row.querySelector('.override-quota');
    quotaSelect.value = quotaKey;
  }
}
