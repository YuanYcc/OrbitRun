// Never log request bodies, tokens or exception messages from provider APIs.
// Optional panels keep the last good state. Report each failure type once.
const dashboardFailures = new Set();
export function reportDashboardError(operation, error) {
  const kind = error instanceof TypeError ? 'type' : error instanceof SyntaxError ? 'parse' : 'unavailable';
  const key = operation + '/' + kind;
  if (dashboardFailures.has(key)) return;
  dashboardFailures.add(key);
  console.warn('Dashboard operation failed', { operation, kind });
}
