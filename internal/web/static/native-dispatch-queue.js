// SPDX-License-Identifier: AGPL-3.0-only
// Local planning only. No provider request can be created through this panel.
'use strict';
(()=>{
const $=id=>document.getElementById(id),tag=(document.documentElement.lang||'en').toLowerCase(),lang=/^zh-(tw|hk|mo|hant)/.test(tag)?'tw':tag.split(/[-_]/)[0];
const rows={
en:['Plan a local queue','Save dependencies in this app, even offline. Planning or binding a checkout never starts an agent.','Priority (0–100, higher first)','Wait for these queued tasks to pass verification','Save local plan','Bind verified workspace','Select a saved draft first.','This task has no queue plan.','Plan saved here. No turn was sent.','Waiting for the host to verify a Git workspace.','Verified workspace bound. Nothing was sent.','Dependencies','none','Waiting for verified prerequisites.','Workspace in use.','Worker limit reached.','Workspace reserved.','No other queue blocker.','A separate single-task run and a queued run cannot overlap yet.','The workspace binding changed. Review it again.','A lease still needs trusted stop evidence.','This plan or workspace binding already exists.','These dependencies form a cycle.','Unable to update the plan.','A terminal or running task cannot be added.','Use a prepared task from this list; do not enter a path.'],
zh:['本地任务队列','离线也能规划先后顺序。保存计划或绑定工作区都不会启动 Agent。','优先级（0–100，越大越靠前）','等待这些已规划任务通过验收','保存本地计划','绑定已核验工作区','先选一个已保存的草稿。','这个任务还没有加入队列。','计划已保存在本机，没有发起模型调用。','等待宿主核验 Git 工作区。','已绑定经过核验的工作区，没有发起调用。','依赖','无','等待依赖任务通过验收。','工作区被其他任务占用。','并发名额已满。','已保留该工作区。','队列没有其他阻塞项。','普通任务与编组任务暂不能混跑。','工作区绑定已变更，请重新核验。','仍缺可信停止证据，工作区不会释放。','计划或绑定已存在。','依赖关系形成了循环。','无法更新计划。','只有待处理草稿能加入队列。','请从列表选择已规划的任务，不要填写路径。'],
tw:['本機任務佇列','離線也能規劃先後順序。儲存計畫或綁定工作區都不會啟動 Agent。','優先順序（0–100，數字越大越優先）','等待這些已規劃的任務通過驗證','儲存本機計畫','綁定已驗證的工作區','請先選一份已儲存的草稿。','這個任務尚未加入佇列。','計畫已儲存在本機，沒有呼叫模型。','等待主程式驗證 Git 工作區。','已綁定通過驗證的工作區，沒有呼叫模型。','相依任務','無','等待先決任務通過驗證。','其他任務正在使用此工作區。','已達同時執行上限。','已保留這個工作區。','佇列沒有其他阻礙。','一般任務與佇列任務暫時無法同時執行。','工作區綁定已變更，請重新驗證。','尚無可信的停止證據，工作區不會釋放。','計畫或綁定已經存在。','相依關係形成循環。','無法更新計畫。','只有待處理的草稿能加入佇列。','請從清單選擇已規劃的任務，不要輸入路徑。'],
ja:['ローカルのタスク計画','オフラインで依存関係を保存できます。計画や作業領域の登録だけではエージェントは起動しません。','優先度（0–100、大きいほど先）','検証完了を待つ先行タスク','計画を保存','検証済み作業領域を登録','保存した下書きを選択してください。','キューにはまだ登録されていません。','端末に保存しました。送信していません。','Git 作業領域の検証待ちです。','作業領域を登録しました。送信していません。','依存先','なし','先行タスクの検証待ちです。','作業領域が使用中です。','同時実行数が上限です。','作業領域を予約中です。','他にキューの制約はありません。','単独タスクとキューのタスクは同時実行できません。','作業領域が変わりました。再確認してください。','予約解除には停止確認が必要です。','すでに登録されています。','依存関係が循環しています。','計画を更新できません。','待機中の下書きだけ登録できます。','登録済みタスクを選択してください。パスは不要です。'],
ko:['로컬 작업 계획','오프라인에서도 선행 작업을 저장할 수 있습니다. 계획 저장이나 작업 공간 연결만으로 에이전트가 실행되지 않습니다.','우선순위(0~100, 높은 숫자부터)','검증 완료를 기다릴 선행 작업','로컬 계획 저장','검증된 작업 공간 연결','저장된 초안을 선택하세요.','아직 대기열에 등록하지 않은 작업입니다.','이 기기에 저장했습니다. 모델을 호출하지 않았습니다.','호스트가 Git 작업 공간을 검증해야 합니다.','검증된 작업 공간을 연결했습니다. 전송하지 않았습니다.','선행 작업','없음','선행 작업의 검증을 기다리고 있습니다.','다른 작업이 사용 중인 공간입니다.','동시 실행 한도에 도달했습니다.','작업 공간을 확보했습니다.','다른 대기열 제한은 없습니다.','단독 작업과 대기열 작업을 동시에 실행할 수 없습니다.','작업 공간이 바뀌었습니다. 다시 확인하세요.','공간을 해제하려면 중지 증거가 필요합니다.','이미 등록된 계획 또는 공간입니다.','선행 작업이 순환합니다.','계획을 갱신할 수 없습니다.','대기 중인 초안만 등록할 수 있습니다.','등록한 작업을 선택하세요. 경로를 입력하지 마세요.']
},l=rows[lang]||rows.en, codes={queue_legacy_run_active:18,queue_workspace_binding_changed:19,queue_workspace_not_bound:9,queue_dependency_not_verified:13,queue_workspace_in_use:14,queue_capacity_in_use:15,queue_lease_needs_evidence:20,queue_already_planned_or_bound:21,queue_dependency_cycle:22};
window.orbitRunQueueMessage=c=>(l[codes[c]??23])+' ['+c+']';
for(const [i,k] of ['queueHeading','queueHelp','priorityLabel','depsLabel','queueSave','queueBind'].entries())$(k).textContent=l[i];
let tasks=[],current=null,busy=false,lastID='',message='';
const node=$('queueDeps'),priority=$('queuePriority'),notice=$('queueNotice');
function label(id){const t=tasks.find(x=>x.id===id);return (t?t.choice.model+' · ':'')+id.slice(0,8)}
function render(){
 const t=current,q=t?.queue;
 const draft=t?.phase==='pending',priorities=new Set([...node.selectedOptions].map(x=>x.value));
 const keep=q?new Set(q.dependsOn||[]):new Set(t?.id===lastID?priorities:[]);node.replaceChildren();
 for(const item of tasks.filter(x=>x.id!==t?.id&&x.queue)){
  const o=document.createElement('option');o.value=item.id;o.textContent=label(item.id);o.selected=keep.has(item.id);node.appendChild(o)
 }
 if(t?.id!==lastID||q)priority.value=q?.priority??50;
 if(t)lastID=t.id;const s=!t?[l[6]]:!q?[l[draft?7:24]]:[l[11]+': '+((q.dependsOn||[]).map(label).join(', ')||l[12]),q.workspaceBound?l[10]:l[9],...[q.dependencyBlocked?13:0,q.workspaceBlocked?14:0,q.capacityBlocked?15:0,q.leaseHeld?16:0].filter(Boolean).map(i=>l[i])];
 $('queueState').textContent=s.join(' ');notice.textContent=message;
 priority.disabled=node.disabled=$('queueSave').disabled=busy||!draft||!!q;$('queueBind').disabled=busy||!draft||!q||q.workspaceBound;
}
document.addEventListener('or:queue-list',e=>{tasks=e.detail||[];render()});
document.addEventListener('or:queue-selection',e=>{if(e.detail&&lastID!==e.detail.id)message='';current=e.detail;render()});
async function send(bind){
 if(busy||!current||current.phase!=='pending'||(bind?(!current.queue||current.queue.workspaceBound):!!current.queue))return;
 const id=current.id,body={action:bind?'queue-bind':'queue-plan',id,revision:current.revision};
 if(bind)body.reviewed=true;else {const v=Number(priority.value);if(!priority.value||!Number.isInteger(v)||v<0||v>100){priority.reportValidity();return}body.priority=v;body.dependsOn=[...node.selectedOptions].map(x=>x.value)}
 busy=true;render();
 try{const r=await fetch((document.body.dataset.base||'')+'/api/v1/dispatch',{method:'POST',headers:{'Content-Type':'application/json','X-Requested-With':'OrbitRun-Dispatch'},body:JSON.stringify(body)});const v=await r.json();if(!r.ok)throw Error(v.error||'storage_or_profile_unavailable');if(current?.id===id){message=l[bind?10:8];document.dispatchEvent(new CustomEvent('or:queue-refresh',{detail:id}))}}
 catch(e){if(current?.id===id)message=window.orbitRunQueueMessage(e.message)}
 finally{busy=false;render()}
}
$('queueSave').onclick=()=>send(false);$('queueBind').onclick=()=>send(true);render();
})();
