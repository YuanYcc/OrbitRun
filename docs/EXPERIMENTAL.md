# Experimental features

These are off unless `ONWATCH_EXPERIMENTAL=1` or the process is started with `--experimental`. They are omitted from the default dashboard and are not part of the supported command set a new user should rely on.

| Feature | Why it is hidden |
| --- | --- |
| Dashboard first-run setup form | The API can write host, port, and poll interval. The form was not exercised in a browser. |
| Dashboard project-queue form | `onwatch queue` is tested. The dashboard form was not. |
| DeepSeek Harness adapter | Planned stub only. See `docs/agents.md`. |
| zh-TW and ja wording | Shipped so the switcher has a catalog, and marked for review in `docs/i18n.md`. The switcher itself is visible. |

`GET /api/v1/queue` and `POST /api/v1/setup` return 404 while the flag is off.

Appearance controls and manual handoff are available without enabling setup or the queue. Liquid Glass is opt-in; the opaque surface remains available for low-performance mode.
