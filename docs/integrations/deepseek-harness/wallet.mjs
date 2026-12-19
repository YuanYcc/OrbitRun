// SPDX-License-Identifier: AGPL-3.0-only
import { randomUUID } from 'node:crypto'
import { rm, rename, writeFile } from 'node:fs/promises'
import { isAbsolute } from 'node:path'

export const name = 'orbitrun-wallet'
export const inject = ['deepseekAccount']

const decimal = /^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$/
const normalize = list => {
  if (!Array.isArray(list) || list.length > 8) return null
  if (list.some(item => !item || !['CNY', 'USD'].includes(item.currency)
      || typeof item.balance !== 'string' || item.balance.length > 80 || !decimal.test(item.balance))) return null
  return list.map(({ currency, balance }) => ({ currency, balance }))
}

export function walletSnapshot(reply, at = new Date()) {
  if (reply?.status !== 'ready') return null
  const balances = normalize(reply.value)
  const bonus = normalize(reply.bonusWallets)
  if (balances === null || bonus === null) return null
  return {
    version: 1, source: 'deepseek-harness-account', observed_at: at.toISOString(),
    balances, bonus_balances: bonus,
  }
}

export function apply(ctx) {
  const file = process.env.ORBITRUN_DSH_WALLET_FILE
  const version = process.env.ORBITRUN_DSH_VERSION
  // No opt-in, no collection. Pass the installed DSH version, not an invented client identity.
  if (!file || !isAbsolute(file) || !version || !/^[0-9][a-zA-Z0-9.+-]{0,45}$/.test(version)) return
  const stateFile = process.env.ORBITRUN_DSH_STATE_FILE
  // Only the optional OrbitRun-managed instance requests these path-free diagnostics.
  // Never persist a reason, response, URL, identity, credential, or session data.
  const signal = async (value, seq) => {
    if (!stateFile || !isAbsolute(stateFile) || seq !== generation) return
    const tmp = stateFile + '.' + randomUUID() + '.tmp'
    try {
      await writeFile(tmp, value, { mode: 0o600, flag: 'wx' })
      if (!disposed && seq === generation) await rename(tmp, stateFile)
    } catch { /* missing diagnostics must not break the bridge */ }
    finally { await rm(tmp, { force: true }).catch(() => {}) }
  }
  let disposed = false
  let generation = 0
  let busy = false
  async function poll() {
    if (disposed || busy) return
    busy = true
    const started = generation
    const tmp = file + '.' + randomUUID() + '.tmp'
    try {
      const reply = await ctx.deepseekAccount.getBalance({
        version, locale: Intl.DateTimeFormat().resolvedOptions().locale,
        timezoneOffsetSeconds: -new Date().getTimezoneOffset() * 60,
      })
      if (disposed || generation !== started) return
      const snapshot = walletSnapshot(reply)
      if (snapshot === null) {
        // Failed transient requests leave the last sample to age. Signed-out removes it.
        if (reply === null) await rm(file, { force: true })
        await signal(reply === null ? 'signed_out' : 'unavailable', started)
        return
      }
      await writeFile(tmp, JSON.stringify(snapshot) + '\n', { mode: 0o600, flag: 'wx' })
      if (!disposed && generation === started) await rename(tmp, file)
      if (generation !== started) await rm(file, { force: true })
      else await signal('available', started)
    } catch {
      await signal('unavailable', started)
      // The monitor marks stale snapshots; never print wallet contents or account errors.
    } finally {
      await rm(tmp, { force: true }).catch(() => {})
      busy = false
    }
  }
  ctx.on('deepseek-account/signed-out', () => {
    generation++
    void signal('signed_out', generation)
    void rm(file, { force: true }).catch(() => {})
  })
  ctx.effect(() => {
    void poll()
    const timer = setInterval(poll, 2 * 60 * 1000)
    return () => {
      disposed = true
      clearInterval(timer)
    }
  })
}
