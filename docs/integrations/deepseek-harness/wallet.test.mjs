// SPDX-License-Identifier: AGPL-3.0-only
import test from 'node:test'
import assert from 'node:assert/strict'
import { walletSnapshot } from './wallet.mjs'

test('clean recharge/bonus result, without credentials or extra wallet metadata', () => {
  const data = walletSnapshot({
    status: 'ready', token: 'sentinel',
    value: [{ currency: 'CNY', balance: '0E-16', token: 'sentinel' }],
    bonusWallets: [{ currency: 'USD', balance: '1.230000000001' }],
  }, new Date('2026-12-08T00:00:00Z'))
  assert.deepEqual(data, {
    source: 'deepseek-harness-account', version: 1, observed_at: '2026-12-08T00:00:00.000Z',
    balances: [{ currency: 'CNY', balance: '0E-16' }], bonus_balances: [{ currency: 'USD', balance: '1.230000000001' }],
  })
})
test('signed-out, non-ready and non-numeric balance stay unavailable', () => {
  assert.equal(walletSnapshot(null), null)
  assert.equal(walletSnapshot({ status: 'failed' }), null)
  assert.equal(walletSnapshot({ status: 'ready', value: [{ currency: 'USD', balance: 'NaN' }], bonusWallets: [] }), null)
})

test('bridge writes one bounded private snapshot and clears it on sign-out', async t => {
  const { mkdtemp, readFile, rm, stat } = await import('node:fs/promises')
  const { join } = await import('node:path')
  const { tmpdir } = await import('node:os')
  const { apply } = await import('./wallet.mjs')
  const dir = await mkdtemp(join(tmpdir(), 'orbitrun-wallet-'))
  const file = join(dir, 'wallet.json')
  const prior = Object.fromEntries(['ORBITRUN_DSH_WALLET_FILE', 'ORBITRUN_DSH_VERSION'].map(name => [name, process.env[name]]))
  let dispose
  t.after(async () => {
    dispose?.()
    for (const [name, value] of Object.entries(prior)) {
      if (value === undefined) delete process.env[name]
      else process.env[name] = value
    }
    await rm(dir, { force: true, recursive: true })
  })
  process.env.ORBITRUN_DSH_WALLET_FILE = file
  process.env.ORBITRUN_DSH_VERSION = '0.0.0-test'
  let signOut
  let calls = 0
  apply({
    deepseekAccount: {
      getBalance(meta) {
        assert.equal(meta.version, '0.0.0-test')
        calls++
        return Promise.resolve({ status: 'ready', value: [{ currency: 'USD', balance: '7' }], bonusWallets: [] })
      },
    },
    on(name, listener) { assert.equal(name, 'deepseek-account/signed-out'); signOut = listener },
    effect(setup) { dispose = setup() },
  })
  const eventually = async fn => {
    for (let i = 0; i < 60; i++) {
      try { return await fn() } catch (e) {
        if (i === 59) throw e
        await new Promise(resolve => setTimeout(resolve, 10))
      }
    }
  }
  const snapshot = await eventually(async () => JSON.parse(await readFile(file, 'utf-8')))
  assert.equal(calls, 1)
  assert.equal(snapshot.balances[0].balance, '7')
  if (process.platform !== 'win32') assert.equal((await stat(file)).mode & 0o777, 0o600)
  signOut()
  await eventually(async () => assert.rejects(stat(file), { code: 'ENOENT' }))
})
