import { createProviderToggleRow } from './toggles.js';

// createCodexProviderSection creates a consolidated Codex card with sub-profiles.
export function createCodexProviderSection(profiles, codexStatus, baseVisibility) {
  // Single account - render as a regular provider row (same as other providers)
  if (profiles.length <= 1) {
    const vis = baseVisibility.codex || {
      polling: codexStatus ? codexStatus.pollingEnabled !== false : true,
      dashboard: codexStatus ? codexStatus.dashboardVisible !== false : true
    };
    return createProviderToggleRow({
      key: 'codex',
      name: 'Codex',
      desc: codexStatus?.description || 'OpenAI Codex usage tracking',
      vis,
      configured: codexStatus ? codexStatus.configured !== false : true,
      autoDetectable: codexStatus ? !!codexStatus.autoDetectable : true,
      isPolling: codexStatus ? !!codexStatus.isPolling : profiles.length === 1,
    });
  }

  // Multiple accounts - consolidated card with nested sub-profiles
  const wrapper = document.createElement('div');
  wrapper.className = 'codex-provider-section';

  const anyPolling = profiles.some(p => !p.deletedAt);

  const headerVis = baseVisibility.codex || {
    polling: codexStatus ? codexStatus.pollingEnabled !== false : true,
    dashboard: codexStatus ? codexStatus.dashboardVisible !== false : true
  };

  // Header row with gear icon (shared settings for all accounts)
  const headerRow = createProviderToggleRow({
    key: 'codex',
    name: 'Codex',
    desc: `${profiles.length} accounts configured`,
    vis: headerVis,
    configured: codexStatus ? codexStatus.configured !== false : true,
    autoDetectable: codexStatus ? !!codexStatus.autoDetectable : true,
    isPolling: anyPolling,
  });
  wrapper.appendChild(headerRow);

  // Sub-profiles - only telemetry & dashboard toggles, no gear
  const subProfilesDiv = document.createElement('div');
  subProfilesDiv.className = 'codex-subprofiles';

  profiles.forEach(profile => {
    const isDeleted = !!profile.deletedAt;
    const key = `codex:${profile.id}`;
    const vis = isDeleted
      ? { polling: false, dashboard: false }
      : (baseVisibility[key] || baseVisibility.codex || headerVis);

    const subRow = createProviderToggleRow({
      key,
      name: profile.name,
      desc: isDeleted
        ? 'Profile deleted - credentials removed'
        : `ChatGPT account: ${profile.name}`,
      vis,
      configured: !isDeleted,
      autoDetectable: true,
      isPolling: false,
      isDeleted,
    });
    subRow.classList.add('codex-subprofile-row');
    subProfilesDiv.appendChild(subRow);
  });

  wrapper.appendChild(subProfilesDiv);

  return wrapper;
}

// createMiniMaxProviderSection creates a consolidated MiniMax card with sub-accounts.
// Mirrors createCodexProviderSection pattern.
export function createMiniMaxProviderSection(accounts, minimaxStatus, baseVisibility) {
  if (accounts.length <= 1) {
    const vis = baseVisibility.minimax || {
      polling: minimaxStatus ? minimaxStatus.pollingEnabled !== false : true,
      dashboard: minimaxStatus ? minimaxStatus.dashboardVisible !== false : true
    };
    return createProviderToggleRow({
      key: 'minimax',
      name: 'MiniMax',
      desc: minimaxStatus?.description || 'MiniMax Coding Plan usage tracking',
      vis,
      configured: minimaxStatus ? minimaxStatus.configured !== false : true,
      autoDetectable: false,
      isPolling: minimaxStatus ? !!minimaxStatus.isPolling : accounts.length === 1,
    });
  }

  const wrapper = document.createElement('div');
  wrapper.className = 'minimax-provider-section';

  const headerVis = baseVisibility.minimax || {
    polling: minimaxStatus ? minimaxStatus.pollingEnabled !== false : true,
    dashboard: minimaxStatus ? minimaxStatus.dashboardVisible !== false : true
  };

  const headerRow = createProviderToggleRow({
    key: 'minimax',
    name: 'MiniMax',
    desc: `${accounts.length} accounts configured`,
    vis: headerVis,
    configured: minimaxStatus ? minimaxStatus.configured !== false : true,
    autoDetectable: false,
    isPolling: accounts.some(a => !a.deletedAt),
  });
  wrapper.appendChild(headerRow);

  const subProfilesDiv = document.createElement('div');
  subProfilesDiv.className = 'minimax-subprofiles';

  accounts.forEach(account => {
    const isDeleted = !!account.deletedAt;
    const key = `minimax:${account.id}`;
    const vis = isDeleted
      ? { polling: false, dashboard: false }
      : (baseVisibility[key] || baseVisibility.minimax || headerVis);

    const subRow = createProviderToggleRow({
      key,
      name: account.name,
      desc: isDeleted
        ? 'Account deleted'
        : `MiniMax account: ${account.name}${account.region ? ' (' + account.region + ')' : ''}`,
      vis,
      configured: !isDeleted && account.hasKey,
      autoDetectable: false,
      isPolling: false,
      isDeleted,
    });
    subRow.classList.add('minimax-subprofile-row');
    subProfilesDiv.appendChild(subRow);
  });

  wrapper.appendChild(subProfilesDiv);
  return wrapper;
}

// createAlibabaProviderSection creates a consolidated Alibaba card with sub-accounts.
// Mirrors createMiniMaxProviderSection.
export function createAlibabaProviderSection(accounts, alibabaStatus, baseVisibility) {
  if (accounts.length <= 1) {
    const vis = baseVisibility.alibaba || {
      polling: alibabaStatus ? alibabaStatus.pollingEnabled !== false : true,
      dashboard: alibabaStatus ? alibabaStatus.dashboardVisible !== false : true
    };
    return createProviderToggleRow({
      key: 'alibaba',
      name: 'Alibaba Token Plan',
      desc: alibabaStatus?.description || 'Alibaba Token Plan usage tracking',
      vis,
      configured: alibabaStatus ? alibabaStatus.configured !== false : true,
      autoDetectable: false,
      isPolling: alibabaStatus ? !!alibabaStatus.isPolling : accounts.length === 1,
    });
  }

  const wrapper = document.createElement('div');
  wrapper.className = 'alibaba-provider-section';

  const headerVis = baseVisibility.alibaba || {
    polling: alibabaStatus ? alibabaStatus.pollingEnabled !== false : true,
    dashboard: alibabaStatus ? alibabaStatus.dashboardVisible !== false : true
  };

  const headerRow = createProviderToggleRow({
    key: 'alibaba',
    name: 'Alibaba Token Plan',
    desc: `${accounts.length} accounts configured`,
    vis: headerVis,
    configured: alibabaStatus ? alibabaStatus.configured !== false : true,
    autoDetectable: false,
    isPolling: accounts.some(a => !a.deletedAt),
  });
  wrapper.appendChild(headerRow);

  const subProfilesDiv = document.createElement('div');
  subProfilesDiv.className = 'alibaba-subprofiles';

  accounts.forEach(account => {
    const isDeleted = !!account.deletedAt;
    const key = `alibaba:${account.id}`;
    const vis = isDeleted
      ? { polling: false, dashboard: false }
      : (baseVisibility[key] || baseVisibility.alibaba || headerVis);

    const subRow = createProviderToggleRow({
      key,
      name: account.name,
      desc: isDeleted
        ? 'Account deleted'
        : `Alibaba account: ${account.name}${account.region ? ' (' + account.region + ')' : ''}`,
      vis,
      configured: !isDeleted && account.hasCookies,
      autoDetectable: false,
      isPolling: false,
      isDeleted,
    });
    subRow.classList.add('alibaba-subprofile-row');
    subProfilesDiv.appendChild(subRow);
  });

  wrapper.appendChild(subProfilesDiv);
  return wrapper;
}
