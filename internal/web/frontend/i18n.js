import { formatDuration } from './format.js';
import { codexDisplayNames } from './quotas/codex.js';
import { quotaWord } from './quotas/labels.js';

// Typed copy keys come from the local Go server; opaque plan/model names and
// unrecognized display metadata are preserved. Never parse translated text.
export function localizeInsightRow(row) {
  if (!row?.copy || typeof window.slT !== 'function') return row;
  const {fields, args, window: windowKey, reset_seconds: secs} = row.copy;
  const variables = {...args};
  if (windowKey) variables.window = quotaWord(codexDisplayNames[windowKey] || windowKey);
  if (secs != null) variables.time = formatDuration(secs);
  const out = {...row};
  for (const field of ['label', 'title', 'metric', 'sublabel', 'description']) {
    if (fields?.[field] && typeof row[field] === 'string')
      out[field] = window.slT('codex.insight.' + fields[field], variables, row[field]);
  }
  return out;
}

export function uiString(key, fallback) {
  const value = window.slT ? window.slT(key) : key;
  return value === key ? fallback : value;
}
