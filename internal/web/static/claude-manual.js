// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  var card = document.getElementById('claude-manual');
  var enabled = false, suppressed = false;
  var busy = false, hydrated = false, tipRequested = false;
  // Called only by the paths whose selected manual target is Claude Code.
  // Opening or hiding the tip never authorizes a network send or a CLI action.
  window.orbitClaudeManualAllowed = function () { return enabled; };
  window.orbitClaudeManualShowTip = function () {
    if (!card) return;
    if (!hydrated && card.dataset.localProfile === 'true') {
      tipRequested = true;
      return;
    }
    if (!enabled || !suppressed) card.open = true;
  };
  if (!card) return;

  var target = document.getElementById('handoff-target');
  if (target) target.addEventListener('change', function () {
    if (target.value === 'Claude Code') window.orbitClaudeManualShowTip();
  });

  if (card.dataset.localProfile !== 'true') return;
  var version = card.dataset.riskVersion;
  var base = (document.querySelector('meta[name=base-path]') || {}).content || '';
  var endpoint = base + '/api/v1/ui-claude-manual';
  var state = document.getElementById('claude-manual-state');
  var request = document.getElementById('claude-manual-request');
  var prefs = document.getElementById('claude-manual-preferences');
  var ack = document.getElementById('claude-manual-ack');
  var on = document.getElementById('claude-manual-enable');
  var off = document.getElementById('claude-manual-disable');
  var suppress = document.getElementById('claude-manual-suppress');
  var feedback = document.getElementById('claude-manual-feedback');
  var fallback = {
    on: 'Enabled for this profile', off: 'Off',
    saveEnableFailed: 'Could not enable. Claude Code handoff is still off.',
    saveDisableFailed: 'Could not save the off setting. Claude Code handoff is blocked on this page; reopen it to check the saved setting.',
    saveTipFailed: 'Could not update the tip. Reopen this page to check the saved preferences.',
    readFailed: 'Could not read this profile’s preference. Claude Code handoff is off.',
    saved: 'Enabled on this profile. Only you can paste and send the text in Claude Code.',
    disabled: 'Claude Code handoff is off. This profile’s acknowledgment and tip choices were reset.',
    tipHidden: 'The tip will no longer open automatically. You can still open it here.',
    tipShown: 'The tip can open again when you choose Claude Code.'
  };
  function copy(id, element) {
    var key = 'claudeManual.' + id;
    element.dataset.i18n = key;
    element.textContent = window.slT ? window.slT(key, null, fallback[id]) : fallback[id];
  }
  function render() {
    copy(enabled ? 'on' : 'off', state);
    request.hidden = enabled;
    prefs.hidden = !enabled;
    ack.disabled = !hydrated || busy;
    on.disabled = !hydrated || busy || !ack.checked;
    suppress.checked = suppressed;
    suppress.disabled = !enabled || busy;
    off.disabled = busy;
  }
  function apply(value, hideTip) {
    var change = enabled !== value;
    enabled = value;
    suppressed = enabled && hideTip;
    render();
    if (change) window.dispatchEvent(new Event('orbitrun:claude-manual-consent'));
  }
  async function read(response) {
    if (!response.ok) throw new Error('preference unavailable');
    var data = await response.json();
    if (data.riskVersion !== version || typeof data.enabled !== 'boolean' || typeof data.suppressTip !== 'boolean') {
      throw new Error('risk notice version mismatch');
    }
    return data;
  }
  async function save(mode) {
    if (!hydrated || busy || (mode === 'on' && !ack.checked) || (mode === 'tip' && !enabled)) return;
    var value = mode !== 'off';
    var hideTip = mode === 'tip' && suppress.checked;
    var acknowledged = mode === 'on' && ack.checked;
    busy = true;
    ack.checked = false;
    if (!value) apply(false, false); // Gate closes immediately, even if a write fails.
    if (mode === 'tip') {
      suppress.disabled = true;
      off.disabled = true;
    } else render();
    try {
      var stored = await read(await fetch(endpoint, {
        method: 'PUT', cache: 'no-store', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'OrbitRun-Claude-Manual' },
        body: JSON.stringify({ enabled: value, suppressTip: hideTip, acknowledged: acknowledged, riskVersion: version })
      }));
      if (stored.enabled !== value || stored.suppressTip !== hideTip) throw new Error('unexpected saved state');
      apply(stored.enabled, stored.suppressTip);
      copy(mode === 'tip' ? (hideTip ? 'tipHidden' : 'tipShown') : (value ? 'saved' : 'disabled'), feedback);
    } catch (_) {
      apply(false, false);
      copy(mode === 'tip' ? 'saveTipFailed' : (value ? 'saveEnableFailed' : 'saveDisableFailed'), feedback);
    } finally {
      busy = false;
      render();
      if (card.open) (mode === 'tip' && enabled ? suppress : (enabled ? off : ack)).focus();
    }
  }
  ack.checked = false;
  ack.addEventListener('change', render);
  on.addEventListener('click', function () { save('on'); });
  off.addEventListener('click', function () { save('off'); });
  suppress.addEventListener('change', function () { save('tip'); });
  render();
  fetch(endpoint, {cache: 'no-store', credentials: 'same-origin'}).then(read).then(function (stored) {
    hydrated = true;
    apply(stored.enabled, stored.suppressTip);
    if (tipRequested && (!target || target.value === 'Claude Code')) window.orbitClaudeManualShowTip();
  }).catch(function () {
    copy('readFailed', feedback);
    if (tipRequested) card.open = true;
  });
})();
