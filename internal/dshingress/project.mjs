// SPDX-License-Identifier: AGPL-3.0-only
// Passive projection for already-decoded messages on the exclusive registered
// DSH wire. Never spread/stringify the native object. In particular, do not touch
// assistant content, reasoning, raw model streams, tool arguments, user files,
// credentials or other sessions. No SDK dependency, calls, I/O or persisted data.
const bad = () => { throw new Error('unsupported_dsh_receipt_shape') };
const textBlocks = blocks => {
  if (!Array.isArray(blocks) || blocks.length !== 1 || blocks[0]?.type !== 'text') return bad();
  const text = blocks[0].text;
  if (typeof text !== 'string' || !text.length || text.length > 32768 || Object.keys(blocks[0]).some(k => !['type','text'].includes(k))) return bad();
  return [{type:'text', text}];
};
function user(m) {
  if (m?.role !== 'user' || m.source?.kind !== 'user') return bad();
  return {id:m.id, role:m.role, source:{kind:'user'},content:textBlocks(m.content)};
}
// Every frame must be offered, even when it is unrecognized. An exception poisons
// the entire capture. Never drop a bad frame then continue only with matching ones.
export function projectDSH(outbound, frame, scope) {
  const {session, client} = scope;
  if (!frame || frame.jsonrpc !== '2.0' || 'error' in frame) return bad();
  const w = {jsonrpc:'2.0'};
  if ('id' in frame) w.id=frame.id;
  if ('method' in frame) w.method=frame.method;
  if (outbound) {
    if ('result' in frame) return bad();
    if (frame.method==='shutdown' && (!('params' in frame) || (frame.params && Object.keys(frame.params).length===0))) return w;
    if (!frame.params || frame.params.sessionId!==session) return bad();
    if (frame.method==='session/wait' && Object.keys(frame.params).length===1) return {...w,params:{sessionId:session}};
    if (frame.method==='session/prompt' && Object.keys(frame.params).length===2) return {...w,params:{sessionId:session,contentBlocks:textBlocks(frame.params.contentBlocks)}};
    return bad();
  }
  if ('id' in frame) {
    if ('method' in frame || 'params' in frame || !frame.result) return bad();
    if (frame.id===client && Object.keys(frame.result).length===1) return {...w,result:{messageId:frame.result.messageId}};
    if ([client+':wait',client+':close'].includes(frame.id) && Object.keys(frame.result).length===0) return {...w,result:{}};
    return bad();
  }
  if ('result' in frame || !frame.params || frame.params.sessionId!==session) return bad();
  if (w.method==='session.status') return {...w,params:{sessionId:session,status:frame.params.status}};
  if (w.method!=='session.event') return bad();
  const e=frame.params.event;
  let data={};
  switch (e.type) {
    case 'agent/inbox/spliced':
      if (!Array.isArray(e.data.inserted) || e.data.inserted.length>1 || e.data.outcome!==undefined || !['next-turn','next-step'].includes(e.data.target)) return bad();
      data={target:e.data.target,inserted:e.data.inserted.map(user)};
      break;
    case 'turn/start': data={turn:e.data.turn};break;
    case 'turn/end': data={turn:e.data.turn,reason:{kind:e.data.reason.kind}};break;
    case 'user/message': data=user(e.data);break;
    case 'assistant/message': {
      const s=e.data.message.source;
      data={turn:e.data.turn,message:{role:e.data.message.role,source:{kind:s.kind,provider:s.provider,model:s.model}}};break;
    }
    // Do not read e.data for these. Unknown event types are preserved; Go
    // rejects an unsupported addition, rather than silently omit an event.
  }
  return {...w,params:{sessionId:session,event:{seq:e.seq,type:e.type,data}}};
}
