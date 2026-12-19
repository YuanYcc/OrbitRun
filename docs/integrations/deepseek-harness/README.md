# DeepSeek Harness monitoring

**OrbitRun desktop:** use Agents → DeepSeek Harness → More details → Connect DSH account wallet. The bridge is built in; the steps below describe the optional legacy manual setup only. [Built-in connection and verification](MANAGED.md).


OrbitRun intentionally treats local model usage, DeepSeek account balances, and provider subscription windows as different measures. The DSH adapter only reports observed usage and wallet amounts; it does not guess subscriptions, expiry, or remaining percentages.

- Set `ORBITRUN_DSH_HOME` in the OrbitRun process to the absolute Harness home (where `sessions/` lives). Without this opt-in no local session contents are read. The monitor counts reported model tokens from up to eight recent official JSONL/Zstandard sessions, not cumulative account usage. Unsupported or truncated logs are marked partial.
- To enable the separate wallet bridge, start an authenticated DSH Web profile with the included overlay. Create a private wallet directory writable by your user. Set an absolute `ORBITRUN_DSH_WALLET_FILE` path in that directory for both DSH and OrbitRun, and set `ORBITRUN_DSH_VERSION` to the installed version from `dsh --version` for DSH. From the directory containing these files, start `dsh web --patch ./wallet-overlay.yml`. This is opt-in executable plugin code; review it before enabling. No credentials are read or copied by OrbitRun.
- The bridge calls the Harness account service every two minutes and updates a local file atomically; bonuses stay separate by currency. After five minutes without successful data, the wallet shows as stale, not as current. Sign-out removes the snapshot while the bridge runs. To disable it, stop launching DSH with the overlay and remove the wallet file or unset its variable. Prefer a user-private path on both Windows and Linux, and keep OrbitRun authentication enabled.
- The bridge is designed against the [official DSH account service](https://github.com/deepseek-ai/deepseek-harness/tree/master/packages/account/deepseek-account) and [official CLI profile loader](https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/cli-help.md); offline tests do not validate a real signed-in account or Desktop package loading.

Run bridge unit tests with `node --test wallet.test.mjs`.
