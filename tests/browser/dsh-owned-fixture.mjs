// SPDX-License-Identifier: AGPL-3.0-only
// Local synthetic DSH profile runner. It never opens a socket or contacts a provider.
// Load the actual embedded overlay/module and apply it to a controlled account stub.
import assert from 'node:assert/strict'
import {readFileSync,existsSync,writeFileSync} from 'node:fs'
import {join} from 'node:path'
import {fileURLToPath} from 'node:url'
const [mode,patcharg,patch,...opts]=process.argv.slice(2)
assert.deepEqual([mode,patcharg,...opts],['web','--patch','--host','127.0.0.1','--port','0','--no-open'])
const home=process.env.HOME
assert.equal(process.env.ORBITRUN_FIXTURE_PASSWORD,undefined)
assert.equal(process.env.NODE_OPTIONS,undefined)
assert.equal(process.env.DSH_HOME,join(home,'.dsh'))
const [{insert:[entry]}]=JSON.parse(readFileSync(patch))
assert.equal(entry.id,'orbitrun-wallet')
assert.equal(fileURLToPath(entry.name),join(process.cwd(),'wallet.mjs'))
const {apply}=await import(entry.name)
const receipt=join(home,'fixture-receipt.json')
const prior=existsSync(receipt)?JSON.parse(readFileSync(receipt)):{launches:0}
writeFileSync(receipt,JSON.stringify({launches:prior.launches+1,dir:process.cwd(),pid:process.pid}))
apply({on(){},effect(run){run()},deepseekAccount:{async getBalance(meta){
 assert.equal(meta.version,process.env.ORBITRUN_DSH_VERSION)
 if(!existsSync(join(home,'fixture-signed-in')))return null
 return {status:'ready',value:[{currency:'CNY',balance:'0'}],bonusWallets:[{currency:'USD',balance:'4.25'}]}
}}})
