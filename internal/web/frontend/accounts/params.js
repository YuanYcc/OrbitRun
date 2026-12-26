import { State, getCurrentProvider } from '../state.js';

export function providerParam() {
  const provider = getCurrentProvider();
  let param = `provider=${provider}`;
  // Append account parameter for multi-account providers
  if (provider === 'codex') {
    param += codexAccountParam();
  } else if (provider === 'minimax') {
    param += minimaxAccountParam();
  } else if (provider === 'alibaba') {
    param += alibabaAccountParam();
  } else if (provider === 'anthropic') {
    param += anthropicAccountParam();
  }
  return param;
}

export function codexAccountParam() {
  if (!State.codexAccount || State.codexAccount === 'all') return '';
  return `&account=${encodeURIComponent(State.codexAccount)}`;
}

export function minimaxAccountParam() {
  if (!State.minimaxAccount || State.minimaxAccount === 'all') return '';
  return `&account=${encodeURIComponent(State.minimaxAccount)}`;
}

export function alibabaAccountParam() {
  if (!State.alibabaAccount || State.alibabaAccount === 'all') return '';
  return `&account=${encodeURIComponent(State.alibabaAccount)}`;
}

// ── Anthropic accounts (one per Claude login) ──
// Each Claude login on the machine (System default, orca profiles, any
// CLAUDE_CONFIG_DIR) is tracked separately. The picker beside the page title
// chooses which one the page shows; it appears only with two or more logins.

export function anthropicAccountParam() {
  if (!State.anthropicAccount) return '';
  return `&account=${encodeURIComponent(State.anthropicAccount)}`;
}
