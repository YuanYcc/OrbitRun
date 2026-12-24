import { afterEach, expect, it, vi } from 'vitest';
import { authFetch } from '../api/http.js';
import { getSettingsData, invalidateSettingsData } from '../api/settings.js';

afterEach(() => {
  vi.unstubAllGlobals();
  invalidateSettingsData();
});

it('marks writes for CSRF protection and preserves custom request headers', async () => {
  const fetch = vi.fn().mockResolvedValue({ status: 200 });
  vi.stubGlobal('fetch', fetch);
  await authFetch('/api/settings', { method: 'patch', headers: { 'Content-Type': 'application/json' } });
  expect(fetch.mock.calls[0][1].headers).toEqual({
    'Content-Type': 'application/json',
    'X-Requested-With': 'XMLHttpRequest',
  });
  await authFetch('/api/settings');
  expect(fetch.mock.calls[1][1].headers).toBeUndefined();
});

it('shares concurrent settings requests and retries after a failed read', async () => {
  const fetch = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue({
    status: 200, ok: true, json: async () => ({ timezone: 'UTC' }),
  });
  vi.stubGlobal('fetch', fetch);
  const first = getSettingsData();
  expect(getSettingsData()).toBe(first);
  expect(await first).toBeNull();
  expect(await getSettingsData()).toEqual({ timezone: 'UTC' });
  expect(fetch).toHaveBeenCalledTimes(2);
  invalidateSettingsData();
  await getSettingsData();
  expect(fetch).toHaveBeenCalledTimes(3);
});
