// mergeAllProvidersHistory keeps the last rows of providers whose read failed.
// The backend lists those failures in `errors`; a provider missing from the
// response without an entry there was configured away and may be dropped.
export function mergeAllProvidersHistory(previous, data) {
  const prior = previous && typeof previous === 'object' ? previous : {};
  const merged = Object.assign({}, data);
  const errors = data && typeof data.errors === 'object' && data.errors ? data.errors : {};
  merged.errors = errors;
  const errorKeys = Object.keys(errors);

  errorKeys.forEach((key) => {
    const parts = String(key).split(':');
    const provider = parts[0];
    if (parts[1]) {
      const arrayKey = provider === 'codex'
        ? 'codexAccounts'
        : (provider === 'minimax' ? 'minimaxAccounts' : (provider === 'alibaba' ? 'alibabaAccounts' : null));
      const id = parts[1];
      if (arrayKey !== null) {
        const current = Array.isArray(merged[arrayKey]) ? merged[arrayKey].slice() : [];
        const match = (Array.isArray(prior[arrayKey]) ? prior[arrayKey] : [])
          .find(acc => String(acc && acc.accountId) === String(id));
        if (match && !current.some(acc => String(acc && acc.accountId) === String(id))) {
          current.push(match);
        }
        if (current.length) merged[arrayKey] = current;
      }
      // Single-account cards read the flat key when the account list is absent.
      if (merged[provider] == null && prior[provider] != null) {
        merged[provider] = prior[provider];
      }
      return;
    }
    if (merged[provider] == null && prior[provider] != null) {
      merged[provider] = prior[provider];
    }
    if (provider === 'codex' && merged.codexAccounts == null && prior.codexAccounts != null) {
      merged.codexAccounts = prior.codexAccounts;
    }
    if (provider === 'minimax' && merged.minimaxAccounts == null && prior.minimaxAccounts != null) {
      merged.minimaxAccounts = prior.minimaxAccounts;
    }
    if (provider === 'alibaba' && merged.alibabaAccounts == null && prior.alibabaAccounts != null) {
      merged.alibabaAccounts = prior.alibabaAccounts;
    }
  });

  return merged;
}
