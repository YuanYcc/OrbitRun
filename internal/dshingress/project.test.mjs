import {strict as assert} from 'node:assert';
import {readFileSync} from 'node:fs';
import {test} from 'node:test';
import {projectDSH} from './project.mjs';
const s={session:'synthetic-owned-session',client:'298c6844f1044d65881e0cbf3f0643d5'};
const fx=readFileSync(new URL('./testdata/strict-one.jsonl',import.meta.url),'utf8').trim().split('\n').map(JSON.parse);
test('strict synthetic sample is unchanged by selective projection',()=>{for(const f of fx){assert.deepEqual(projectDSH(f.outbound,f.frame,s),f.frame)}});
test('never reads assistant text, reasoning, raw streams, tool arguments, unrelated sessions or foreign user content',()=>{
 const assistant=structuredClone(fx[8].frame);const e=assistant.params.event;
 const deny=()=>{throw new Error('PRIVATE FIELD TOUCHED')};
 Object.defineProperty(e.data,'stream',{get:deny});Object.defineProperty(e.data.message,'content',{get:deny});Object.defineProperty(e.data.message.source,'state',{get:deny});
 assert.deepEqual(projectDSH(false,assistant,s),fx[8].frame);
 const skip=structuredClone(fx[6].frame);Object.defineProperty(skip.params.event,'data',{get:deny});assert.deepEqual(projectDSH(false,skip,s),fx[6].frame);
 const unrelated={jsonrpc:'2.0',method:'session.event',params:{sessionId:'other',get event(){return deny()}}};
 assert.throws(()=>projectDSH(false,unrelated,s),/unsupported_dsh_receipt_shape/);
 const u=structuredClone(fx[7].frame);u.params.event.data.source={kind:'plugin'};Object.defineProperty(u.params.event.data,'content',{get:deny});
 assert.throws(()=>projectDSH(false,u,s),/unsupported_dsh_receipt_shape/);
 const c=structuredClone(fx[0].frame);c.params.contentBlocks=[{type:'image',get data(){return deny()}}];assert.throws(()=>projectDSH(true,c,s),/unsupported_dsh_receipt_shape/);
});
