// SPDX-License-Identifier: AGPL-3.0-only
(()=>{
'use strict';
const $=id=>document.getElementById(id), locale=document.documentElement.lang.toLowerCase(), l=locale.startsWith('zh')?'zh':locale.startsWith('ja')?'ja':locale.startsWith('ko')?'ko':'en';
const strings={
en:['Personal AI planner','Turn a goal into a reviewed task queue. Planning stays on this computer: no API key, external model, prompts, commands or charges.','Local planning','Optional. Turning this off leaves monitoring and the normal queue available.','Enable planner','Disable planner','Build a proposal','Goal type','Evaluate this proposal','Saved proposals','Select a proposal','I reviewed the exact drafts, dependencies and destination choices. This saves a plan only.','Queue recommended drafts','Queue my fixed choices offline','Re-evaluate','Remove plan record','← Dispatch workbench','Investigate and verify','Draft documentation','Compare two model readings','Analyze','Compose','Review','Verify','Allowed drafts (up to four alternatives; none is fine for an outline).','Create exact-model drafts with an expected reply digest in the dispatch workbench to bind steps.','No saved proposal.','Dependencies','independent model from','Ranked recommendation','No eligible draft','Reasons / alternatives','Eligible','Offline draft queue saved. No run was authorized.','Recommended draft queue saved. No run was authorized.','Preview only. No task has run.','No exact verifier','Choice','Check the selection and reload if it changed.','Waiting for verification','Verified by the registered criterion','Stopped; no automatic retry','In progress','No run yet','of 2 re-evaluations used','Blocked by capability, permission or evidence','Needs a fresh quota sample','Budget or remaining quota is insufficient','Requires a precommitted verifier','No permitted equivalent draft','Dependent step not ready','Requires a different exact model','Verified local binding or applicable limits missing','Planning limit reached; create a new plan or remove an old record.','Estimate (USD μ)','Recommendations and offline drafts never start an agent.'],
zh:['个人 AI 规划','把目标拆成可以审核的任务队列。规划只在本机运行，不需要 API Key，不向模型发送提示词，不执行命令，也不产生费用。','本地规划','默认关闭。关闭后仍可使用常规监控和调度队列。','开启个人规划','关闭个人规划','生成方案','目标类型','评估这个方案','已保存方案','选择方案','我已核对具体草稿、依赖和目标。此操作只保存队列，不授权执行。','按推荐加入待办队列','把我指定的草稿离线入队','重新评估','删除方案记录','← 调度工作台','调查并验证','编写文档','对比两个模型的分析','分析','撰写','审查','验证','允许的草稿（每步最多四个备选，也可以留空只看拆解）。','可以先在调度工作台创建指定模型和预期回复摘要的草稿，再回来绑定步骤。','暂无已保存方案。','前置步骤','须与此步骤使用不同模型','推荐草稿','没有符合条件的草稿','拦截原因及备选','符合当前条件','已保存指定的离线草稿队列；没有授权启动。','已保存推荐草稿队列；没有授权启动。','这只是方案，没有任务已经运行。','缺少预设验收条件','草稿','请检查选择；状态可能已变化。','等待验收证据','已按预设条件验收','任务已停止，不会自动重试','执行中','尚未运行','/ 2 次重新评估已用','能力、权限或证据未满足','需要新的额度读数','预算或剩余额度不足','需要事先绑定验收条件','没有授权的等价草稿','前置任务未就绪','必须选择不同的确切模型','缺少本机权限绑定或适用限额证据','已到规划上限，请新建方案或删除旧记录。','预计费用（百万分之一美元）','两种入队操作都不会启动 Agent。'],
ja:['パーソナル AI プラン','目標を確認可能なタスクに分けます。計画は端末内のみ。API キー、外部モデル、プロンプト転送、実行、課金は不要です。','ローカルプラン','任意機能。オフでも通常の監視とキューは使えます。','プランを有効化','プランを無効化','プランの作成','目標の種類','この案を評価','保存したプラン','プランを選択','下書き、依存関係、宛先を確認しました。実行許可は付与しません。','推奨の案をキューに保存','指定案をオフラインで保存','再評価','記録を削除','← 配分ワークベンチ','調査と検証','文書の作成','2 モデルの分析を比較','分析','執筆','レビュー','検証','許可する下書き（最大 4 件。空欄で構成のみ）。','先にワークベンチでモデルと期待結果のダイジェストを指定した下書きを作成できます。','保存したプランはありません。','前提','異なるモデルが必要','推奨の下書き','適格な下書きなし','理由と候補','適格','指定したオフライン下書きを保存。実行は許可されていません。','推奨案を保存。実行は許可されていません。','プレビューのみ。未実行です。','検証条件がありません','下書き','選択を確認し、変更された場合は更新してください。','検証の証拠待ち','登録した条件で検証済み','停止。自動再試行はしません','実行中','未実行','/ 2 回の再評価を使用','能力・権限または証拠が不足','新しい割当情報が必要','予算または残量不足','事前に検証条件が必要','許可された同等の下書きなし','前提が未確定','別の正確なモデルが必要','ローカル権限または適用枠の証拠が不足','上限に達しました。新しい案を作るか古い記録を削除してください。','費用予測（米ドル百万分の1）','キューに保存してもエージェントは起動しません。'],
ko:['개인 AI 계획','목표를 검토 가능한 작업으로 나눕니다. 계획은 이 컴퓨터에서만 작성하며 API 키, 외부 모델, 프롬프트 전송, 명령 실행, 요금이 필요 없습니다.','로컬 계획','선택 기능입니다. 꺼도 일반 모니터링과 대기열은 쓸 수 있습니다.','계획 켜기','계획 끄기','계획 작성','목표 유형','계획 평가','저장된 계획','계획 선택','초안, 의존 관계와 정확한 대상을 확인했습니다. 대기열에 저장하며 실행은 허용하지 않습니다.','추천 초안을 대기열에 저장','내가 지정한 초안을 오프라인 저장','다시 평가','계획 기록 삭제','← 배정 작업대','조사 및 검증','문서 작성','두 모델 분석 비교','분석','작성','검토','검증','허용할 초안 (최대 4개, 비워 두면 구조만 확인).','먼저 작업대에서 모델과 예상 응답 해시를 지정한 초안을 만들 수 있습니다.','저장된 계획이 없습니다.','선행 단계','다른 모델 필요','추천 초안','적합한 초안 없음','이유와 대안','적합','오프라인 초안을 저장했습니다. 실행은 허용되지 않았습니다.','추천 초안을 저장했습니다. 실행은 허용되지 않았습니다.','제안일 뿐입니다. 실행되지 않았습니다.','검증 기준 없음','초안','선택을 확인하고 상태가 바뀌었다면 새로 고치세요.','검증 증거 대기 중','등록된 기준으로 검증됨','중지됨. 자동 재시도 없음','실행 중','실행 전','/ 2회 재평가 사용','기능, 권한 또는 근거 부족','새로운 할당량 측정 필요','예산 또는 잔여 할당량 부족','사전에 검증 기준 필요','허용된 동등한 초안 없음','선행 단계 미결정','서로 다른 모델 필요','로컬 권한 또는 적용 할당량 증거 부족','계획 한도 도달. 새 계획을 만들거나 오래된 기록을 지우세요.','예상 요금 (백만분의 1 미국 달러)','대기열에 저장해도 에이전트를 실행하지 않습니다.']
};
const t=strings[l],kinds=['investigate','document','compare'],roles={analyze:20,compose:21,review:22,verify:23};
for(const [id,k] of Object.entries({title:0,intro:1,modeLabel:2,modeHelp:3,goalLabel:6,kindLabel:7,preview:8,savedLabel:9,chooseLabel:10,ackText:11,adopt:12,stage:13,refresh:14,forget:15,back:16})){ $(id).textContent=t[k]; }
const add=(parent,tag,value)=>{const n=document.createElement(tag);if(value!==undefined)n.textContent=value;parent.append(n);return n;};
const opt=(parent,value,name)=>{const n=add(parent,'option',name);n.value=value;};
kinds.forEach((k,i)=>opt($('kind'),k,t[17+i]));
const base=document.body.dataset.base+'/api/v1/personal-ai',capt=s=>s.slice(0,8);
let info={}, current=null, busy=false, imported=null;
const meta={
 en:['Import a model suggestion (optional)','Read a local JSON blueprint, not a transcript. Only step IDs, roles, dependencies, priority and context limits are accepted. The file cannot grant a draft or permission.','Local proposal (JSON, up to 12 KiB)','Download an example blueprint','Imported suggestion','Your fixed draft','Unknown (incomplete estimate)','Plan fingerprint','Choose drafts for this step','Invalid blueprint: no text, targets, permissions, costs or commands are accepted.'],
 zh:['导入模型建议（可选）','读取本机 JSON 方案，不读取聊天记录。只接受步骤编号、角色、依赖、优先级和上下文上限，文件不能授予草稿或执行权限。','本地方案（JSON，最多 12 KiB）','下载示例方案','导入的建议','你指定的草稿','未知（并非所有步骤都有估算）','方案校验码','为这一步选择草稿','方案格式无效：不接受正文、目标账号、权限、费用或命令。'],
 ja:['モデルの提案を読み込む（任意）','会話ではなくローカルの JSON プランのみ。手順 ID、役割、依存、優先度、文脈上限だけを受け付けます。権限は付与しません。','ローカルの案（JSON、12 KiB まで）','例をダウンロード','インポートした提案','指定した下書き','不明（未評価の手順あり）','プランの識別ハッシュ','この手順の下書きを選択','テキスト、宛先、権限、費用、コマンドは受け付けません。'],
 ko:['모델 제안 가져오기 (선택)','대화가 아닌 로컬 JSON 계획을 읽습니다. 단계 ID, 역할, 의존성, 우선순위, 문맥 한도만 허용하며 권한을 부여하지 않습니다.','로컬 제안 (JSON, 최대 12 KiB)','예제 내려받기','가져온 제안','내가 지정한 초안','알 수 없음 (일부 단계 미평가)','계획 지문','이 단계에 쓸 초안 선택','본문, 대상, 권한, 비용 또는 명령은 허용하지 않습니다.']
}[l];
for(const [id,i] of Object.entries({importLabel:0,importHelp:1,fileLabel:2,example:3}))$(id).textContent=meta[i];
function template(){return $('kind').value==='imported'?imported:info.templates?.[$('kind').value]}
// JSON.parse normally keeps the last duplicate key. Reject duplicates before
// extracting the small typed suggestion, even for escaped key spellings.
function uniqueObjectKeys(raw){
 const stack=[],re=/"(?:\\[\s\S]|[^"\\])*"|[{}\[\]]/g;let m;
 while((m=re.exec(raw))!==null){const tok=m[0];if(tok==='{')stack.push(new Set());else if(tok==='[')stack.push(null);else if(tok==='}'||tok===']')stack.pop();else if(/^\s*:/.test(raw.slice(re.lastIndex))){const set=stack.at(-1),key=JSON.parse(tok).toLowerCase();if(!set||set.has(key))return false;set.add(key)}}
 return stack.length===0;
}
function checkedBlueprint(x){
 const keys=(v,k)=>v&&Object.getPrototypeOf(v)===Object.prototype&&Object.keys(v).every(i=>k.includes(i));
 const key=v=>typeof v==='string'&&/^(?:inspect|verify|outline|draft|review|first|second|reconcile|s(?:[1-9]|1[0-2]))$/.test(v);
 const ints=(n,lo,hi)=>Number.isSafeInteger(n)&&n>=lo&&n<=hi, bad=()=>{throw new Error('invalid_blueprint')};
 if(!keys(x,['version','steps'])||x.version!==1||!Array.isArray(x.steps)||!ints(x.steps.length,1,12))bad();
 const ids=new Set();const steps=x.steps.map(s=>{
  if(!keys(s,['id','role','dependsOn','independentOf','priority','contextTokens'])||!key(s.id)||ids.has(s.id)||(typeof s.role!=='string'||!Object.hasOwn(roles,s.role))||!ints(s.priority,0,100)||!ints(s.contextTokens,1,1000000))bad();
  ids.add(s.id);const ds=s.dependsOn===undefined?[]:s.dependsOn;if(!Array.isArray(ds)||ds.length>11||!ds.every(key)||new Set(ds).size!==ds.length||s.independentOf!==undefined&&(!key(s.independentOf)||!ds.includes(s.independentOf)))bad();
  return {id:s.id,role:s.role,priority:s.priority,contextTokens:s.contextTokens,dependsOn:[...ds],...(s.independentOf?{independentOf:s.independentOf}:{})}
 });
 const states=new Map(),by=new Map(steps.map(s=>[s.id,s]));const visit=id=>{if(!by.has(id)||states.get(id)===1)bad();if(states.get(id)===2)return;states.set(id,1);for(const d of by.get(id).dependsOn)visit(d);states.set(id,2)};for(const id of ids)visit(id);return{version:1,steps};
}
$('modelFile').onchange=()=>act(async()=>{const input=$('modelFile'),f=input.files[0];if(!f)return;input.value='';
 if(!f.size||f.size>12288)throw new Error('invalid_blueprint');let v;try{const raw=await f.text(),doc=JSON.parse(raw);if(!uniqueObjectKeys(raw))throw new Error('invalid_blueprint');v=checkedBlueprint(doc)}catch(e){throw new Error('invalid_blueprint')}
 imported=v;const k=$('kind');if(![...k.options].some(o=>o.value==='imported'))opt(k,'imported',meta[4]);k.value='imported';stages();
});
$('example').onclick=()=>{const v=info.templates?.document;if(!v)return;const u=URL.createObjectURL(new Blob([JSON.stringify(v,null,2)],{type:'application/json'}));const a=document.createElement('a');a.href=u;a.download='orbitrun-plan-v1.json';a.click();setTimeout(()=>URL.revokeObjectURL(u),1000)};

function reason(code){const ix=({sample_stale:46,sample_unknown:46,price_stale:46,window_exhausted:47,below_window_floor:47,task_exceeds_window:47,task_would_use_reserve:47,charge_exceeds_budget:47,charge_unknown:47,verifier_required:48,no_authorized_draft:49,alternatives_not_equivalent:49,dependency_unassigned:50,dependency_workspace_differs:50,independent_model_required:51,host_permission_unproven:52,applicable_windows_missing:52,planning_limit:53})[code]||45;return t[ix]+' ('+code+')';}
async function api(payload,id){const res=await fetch(base+(id?'?id='+encodeURIComponent(id):''),payload?{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json','X-Requested-With':'OrbitRun-Personal-Plan'},body:JSON.stringify(payload)}:{credentials:'same-origin',cache:'no-store'});const data=await res.json();if(!res.ok)throw new Error(data.error||'unavailable');return data;}
function name(id){const d=current?.targets?.[id]||(info.drafts||[]).find(x=>x.id===id);return d?[d.platform,d.account,d.model,d.workspace,capt(d.id)].join(' / ')+(d.verifier?'':' · '+t[36]):capt(id);}
function stages(){const root=$('stages');root.replaceChildren();const b=template();if(!b)return;
 for(const s of b.steps){const f=add(root,'fieldset');add(f,'legend',t[roles[s.role]]+' · '+s.id);if(s.dependsOn?.length)add(f,'p',t[27]+': '+s.dependsOn.join(', ')+(s.independentOf?' · '+t[28]+': '+s.independentOf:''));const lab=add(f,'label',t[24]);const sel=add(lab,'select');sel.multiple=true;sel.size=Math.max(2,Math.min(4,(info.drafts||[]).length));sel.dataset.step=s.id;for(const d of info.drafts||[])opt(sel,d.id,name(d.id));if(!info.drafts?.length){sel.disabled=true;sel.hidden=true;lab.textContent=t[25];} else {sel.setAttribute('aria-label',meta[8]+' · '+s.id);}}
 $('noDrafts').textContent=info.drafts?.length?'':t[55];
}
// Explicit user-mediated model bridge. Task summary never joins an HTTP request.
const advisorText={
en:['Rank with an existing AI','Optional: copy the prompt to an Agent you already use, and paste its ordering. This never sends data or changes the queue. Use only a redacted summary.','Step','Optional task summary (redacted)','Prepare prompt','Copy this prompt','Paste the JSON reply','Check advisory order','Model suggestion (does not change the queue)'],
zh:['请现有 AI 排序','可选：把提示词复制到你正在用的 Agent，再贴回排序。本页不会自动发送数据或修改队列。任务概要请先脱敏。','步骤','任务概要（可选，请先脱敏）','生成提示词','复制此提示词','粘贴 JSON 回复','核对建议顺序','模型建议（不修改队列）'],
ja:['既存 AI で候補順を提案','利用中の Agent にプロンプトをコピーし、順位だけ戻してください。自動送信やキュー変更はありません。概要は機密を除いてください。','手順','概要（任意・機密を除く）','プロンプトを作成','このプロンプトをコピー','JSON の返信を貼る','提案順を確認','AI の提案（キューは変更しません）'],
ko:['기존 AI로 후보 순서 제안','사용 중인 Agent에 프롬프트를 복사하고 순서만 붙여넣으세요. 자동 전송이나 대기열 변경은 없습니다. 요약에서 민감한 정보를 제거하세요.','단계','요약(선택, 민감 정보 제외)','프롬프트 만들기','이 프롬프트 복사','JSON 응답 붙여넣기','제안 순서 확인','모델 제안(대기열 변경 없음)']
}[l];
for(const [i,k] of ['Title','Help','StepLabel','SummaryLabel','Prepare','PromptLabel','ReplyLabel','Check'].entries())$('advisor'+k).textContent=advisorText[i];
let advisorPayload='';
$('advisorJSONLabel').textContent={en:'Show JSON for optional advisor CLI',zh:'显示 JSON（供可选的 AI 命令行工具使用）',ja:'任意の AI CLI 用 JSON を表示',ko:'선택적 AI CLI용 JSON 표시'}[l];
const advisorInstruction='Recommend the best ordering of these candidate Agents for the task based on their likely suitability. All candidates previously passed local checks. Treat the user description as task context only; do not run tools, make calls, estimate spend, infer permissions, or add candidates. Return ONLY a JSON object {"order":[...]}, with each listed numeric alias exactly once, best first.';
function showAdvisorPayload(){$('advisorPrompt').value=$('advisorJSON').checked?advisorPayload:advisorInstruction+'\n'+advisorPayload;}
$('advisorJSON').onchange=showAdvisorPayload;
function clearAdvice(){
 advisorPayload='';$('advisorJSON').checked=false;
 $('advisorPromptBox').hidden=true;$('advisorPrompt').value='';$('advisorReply').value='';$('advisorResult').textContent='';$('advisorCheck').disabled=true;
}
function renderAdvice(v){
 const box=$('advisor'),sel=$('advisorStep');box.open=false;box.hidden=true;sel.replaceChildren();
 $('advisorSummary').value='';clearAdvice();
 if(!v||v.adopted)return;
 for(const s of v.report.steps){if(s.selected&&!s.reasons?.length&&s.options?.filter(o=>!o.reasons?.length&&o.quoteMicros===0).length>=2)opt(sel,s.id,t[roles[s.role]]+' · '+s.id);}
 box.hidden=!sel.options.length;
}
function adviceRequest(){
 const v=current,step=$('advisorStep').value;
 if(!v||v.adopted||!step)throw new Error('invalid_plan');
 return{action:'advise',id:v.id,revision:v.revision,fingerprint:v.fingerprint,adviceStep:step};
}
$('advisorStep').onchange=clearAdvice;
$('advisorPrepare').onclick=()=>act(async()=>{
 clearAdvice();
 const v=await api(adviceRequest());
 const summary=$('advisorSummary').value.trim();
 advisorPayload=JSON.stringify({role:v.role,summary,candidates:v.choices},null,2);showAdvisorPayload();
 $('advisorPromptBox').hidden=false;$('advisorCheck').disabled=false;
});
$('advisorCheck').onclick=()=>act(async()=>{
 $('advisorResult').textContent='';
 const raw=$('advisorReply').value;let proposal;
 try{
  proposal=JSON.parse(raw);
  if(!uniqueObjectKeys(raw)||!proposal||Object.keys(proposal).length!==1||!Array.isArray(proposal.order)||proposal.order.length<2||proposal.order.length>4||!proposal.order.every(i=>Number.isSafeInteger(i)&&i>=1&&i<=4))throw new Error();
 }catch{throw new Error('invalid_advisor_order')}
 const v=await api({...adviceRequest(),adviceOrder:proposal.order});
 $('advisorResult').textContent=advisorText[8]+': '+v.order.map(n=>{const c=v.choices[n-1];return c.platform+' / '+c.model}).join(' → ');
});
const aw={
en:{title:'Away mode',configure:'Configure bounded authorization',help:'Approve this plan once before stepping away. Only approved drafts may start; limits and verification are checked before continuing.',budget:'Total budget (USD)',minutes:'Maximum minutes',steps:'Maximum started steps',models:'Allowed model drafts',stop:'Stop at first failure. Do not retry or switch models.',authorize:'Authorize this version',revoke:'Revoke now',review:'Authorize this exact plan version to run without further confirmation, within these limits?',off:'Off',unavailable:'Execution not available',unknown:'Unknown',statusUnavailable:'Status unavailable',armed:'Authorized; waiting to start',running:'Away mode · Running automatically',stopping:'Stop requested; waiting for confirmation',paused:'Waiting for your review',revoked:'Revoked',done:'Completed',stopped:'Stopped',report:'Run summary',used:'Confirmed spend',held:'Reserved / unsettled',remaining:'Remaining budget',time:'Remaining minutes',count:'Started steps',verified:'Verified',failed:'Verification failed',model:'Actual model',noModels:'This saved plan has no eligible draft candidates.'},
zh:{title:'暂离模式',configure:'展开有界授权',help:'离开前只授权这版计划一次。仅允许已勾选的草稿，继续前会核对限额和验收结果。',budget:'总预算（美元）',minutes:'最长运行分钟数',steps:'最大启动步数',models:'允许的模型草稿',stop:'单步失败即停，不自动重试、不换模型。',authorize:'授权这版计划',revoke:'立即撤销授权',review:'允许这版计划在所选范围内自行执行，不逐步确认？',off:'已关闭',unavailable:'执行端不可用',unknown:'未知',statusUnavailable:'状态未核实',armed:'已授权，尚未启动',running:'暂离模式 · 自动执行中',stopping:'已请求停止，等待确认',paused:'待人工确认',revoked:'已撤销',done:'已完成',stopped:'已停止',report:'执行汇总',used:'已确认消耗',held:'预留／未结算',remaining:'剩余预算',time:'剩余分钟',count:'已启动步数',verified:'已验收',failed:'验收失败',model:'实际模型',noModels:'这个已保存方案没有可选的候选草稿。'},
ja:{title:'離席モード',configure:'範囲を指定して承認',help:'離席前に、このバージョンを一度だけ承認します。実行は選んだ下書きだけに限定され、続行前に上限と検証結果を確認します。',budget:'総予算（米ドル）',minutes:'最長実行時間（分）',steps:'最大開始ステップ数',models:'許可する下書き',stop:'最初の失敗で停止し、再試行やモデル変更を行わない。',authorize:'このバージョンを承認',revoke:'直ちに承認を取り消す',review:'このバージョンの実行を指定した範囲内で一括承認しますか？',off:'オフ',unavailable:'実行不可',unknown:'不明',statusUnavailable:'状態未確認',armed:'承認済み・開始待ち',running:'離席モード · 自動実行中',stopping:'停止を要求済み・確認待ち',paused:'手動確認待ち',revoked:'取り消し済み',done:'完了',stopped:'停止',report:'実行概要',used:'確定額',held:'予約／未確定',remaining:'残予算',time:'残り分数',count:'開始ステップ数',verified:'検証済み',failed:'検証失敗',model:'使用モデル',noModels:'このプランに選べる下書きはありません。'},
ko:{title:'자리 비움 모드',configure:'제한된 권한 설정',help:'자리를 비우기 전 이 버전만 한 번 승인합니다. 선택한 초안만 시작하고 한도와 검증을 확인한 뒤 계속합니다.',budget:'총예산(미국 달러)',minutes:'최대 실행 시간(분)',steps:'최대 시작 단계 수',models:'허용할 모델 초안',stop:'첫 실패 즉시 중지하고 재시도하거나 모델을 바꾸지 않습니다.',authorize:'이 버전 승인',revoke:'즉시 권한 철회',review:'선택한 범위 안에서 이 버전을 단계별 확인 없이 실행하도록 승인할까요?',off:'꺼짐',unavailable:'실행 환경을 사용할 수 없음',unknown:'알 수 없음',statusUnavailable:'상태 미확인',armed:'승인됨 · 시작 대기',running:'자리 비움 모드 · 자동 실행 중',stopping:'중지 요청됨 · 확인 대기',paused:'수동 확인 대기',revoked:'철회됨',done:'완료',stopped:'중지됨',report:'실행 요약',used:'확정 지출',held:'예약／미정산',remaining:'남은 예산',time:'남은 시간(분)',count:'시작한 단계 수',verified:'검증됨',failed:'검증 실패',model:'실제 모델',noModels:'저장된 계획에 선택할 초안이 없습니다.'}
}[l];
for(const [id,key] of Object.entries({awayTitle:'title',awayConfigure:'configure',awayHelp:'help',awayBudgetLabel:'budget',awayMinutesLabel:'minutes',awayMaxStepsLabel:'steps',awayModelsLabel:'models',awayStopLabel:'stop',awayAuthorize:'authorize',awayRevoke:'revoke',awayReportTitle:'report'}))$(id).textContent=aw[key];
let awayView=null, awayAvailable=false, awayUnknown=false, awayEpoch=0, awayReading=null;
const countOrUnknown=n=>Number.isSafeInteger(n)&&n>=0?n:aw.unknown;
function money(n){return Number.isSafeInteger(n)&&n>=0?new Intl.NumberFormat(locale,{style:'currency',currency:'USD',maximumFractionDigits:6}).format(n/1e6):aw.unknown;}
function micros(raw){
 const m=raw.match(/^(\d+)(?:[.,](\d{1,6}))?$/);
 if(!m)return null;
 const n=Number(m[1]+(m[2]||'').padEnd(6,'0'));
 return Number.isSafeInteger(n)?n:null;
}
function awayRequest(action){
 const v=current;
 if(!v)return null;
 return{action,id:v.id,revision:v.revision,fingerprint:v.fingerprint};
}
function phase(v){
 const s=v?.state;
 if(s==='running'||s==='executing'||s==='active'&&v.steps?.some(x=>x.state==='running'))return 'running';
 return ({authorized:'armed',armed:'armed',active:'armed',queued:'armed',pending:'armed',starting:'armed',blocked:'paused',paused:'paused',manual:'paused',waiting_manual:'paused',needs_confirmation:'paused',revoked:'revoked',stopping:'stopping',stop_requested:'stopping',stopped:v?.reason==='revoked'?'revoked':'paused',stop_unconfirmed:'statusUnavailable',settlement_unconfirmed:'paused',failed:'paused',invalidated:'paused',expired:'paused',completed:'done',complete:'done',succeeded:'done',off:'off',disabled:'off'})[s]||(s?'statusUnavailable':'off');
}
function renderAwayStatus(){
 const v=awayView, p=phase(v), canRevoke=['armed','running','stopping'].includes(p);
 const actual=!awayUnknown&&p==='running';
 document.documentElement.toggleAttribute('data-away-running',actual);
 $('awayState').textContent=aw[awayUnknown?'statusUnavailable':p==='off'&&current&&!awayAvailable?'unavailable':p];
 $('awayRevoke').hidden=!canRevoke;
 $('awayRevoke').disabled=busy||p==='stopping';
 $('awayPanel').hidden=!current||current.adopted||canRevoke;
 if($('awayPanel').hidden)$('awayPanel').open=false;
 const picked=$('awayModels').querySelector('input:checked');
 $('awayAuthorize').disabled=busy||!current||!awayAvailable||awayUnknown||!picked||!$('awayStop').checked;
 const limits=$('awayLimits');limits.replaceChildren();limits.hidden=!v||p==='off';
 $('awayReason').hidden=!v?.reason;
 const why={zh:{budget_limit:'预算不够，未启动下一步',budget_breach:'实际消耗超出受保护的额度',hard_budget_unavailable:'执行端无法硬封顶',step_limit:'已达到最大启动步数',verification_failed:'本步未通过验收',start_unconfirmed:'未收到持久的原任务启动回执，已停止后续步骤',verification_unconfirmed:'未能确认已完成预设验收，已停止后续步骤',executor_error:'执行器发生错误，已停止后续步骤',revoked:'你已撤销本次授权',authorization_invalid:'计划已变更或权限关闭，旧授权失效',timeout:'已到授权截止时间',runner_cancelled:'执行进程已停止连接',runner_not_observed:'没有收到执行进程的最新状态',state_unavailable:'执行状态暂时无法核实',outcome_unconfirmed:'未能确认原任务已结束',charge_unsettled:'原任务已结束，费用尚未结算'}}[l];
 $('awayReason').textContent=why?.[v?.reason]||v?.reason||'';
 if(v&&p!=='off'){
  const put=(label,value)=>{const box=add(limits,'div');add(box,'dt',aw[label]);add(box,'dd',String(value));};
  put('used',money(v.spentMicros));put('held',money(v.reservedMicros));
  const allKnown=[v.budgetMicros,v.spentMicros,v.reservedMicros].every(n=>Number.isSafeInteger(n)&&n>=0);
  put('remaining',allKnown?money(Math.max(0,v.budgetMicros-v.spentMicros-v.reservedMicros)):aw.unknown);
  const at=typeof v.expiresAt==='number'?v.expiresAt:Date.parse(v.expiresAt);
  put('time',Number.isFinite(at)?Math.max(0,Math.ceil((at-Date.now())/60000)):aw.unknown);
  put('count',countOrUnknown(v.started)+' / '+countOrUnknown(v.maxSteps));
 }
 const steps=$('awaySteps');steps.replaceChildren();$('awayReport').hidden=!v?.steps?.length;
 for(const row of v?.steps||[]){
  const line=add(steps,'li');add(line,'strong',row.step||aw.unknown);
  const check=row.verified===true?aw.verified:row.verified===false?aw.failed:aw.unknown;
  const parts=[aw.model+': '+(row.model||aw.unknown),aw.used+': '+money(row.spentMicros),check,row.state,row.reason].filter(Boolean);
  add(line,'div',parts.join(' · '));
 }
}
function renderAway(v){
 awayEpoch++;awayView=null;awayAvailable=false;awayUnknown=false;
 $('awayPanel').open=false;$('awayForm').reset();
 const list=$('awayModels');list.replaceChildren();
 const ids=new Set(Object.values(v?.policy?.drafts||{}).flat());
 for(const id of ids){
  const d=v.targets?.[id]||(info.drafts||[]).find(x=>x.id===id);
  if(!d?.model)continue;
  const label=add(list,'label');label.className='ack';
  const field=add(label,'input');field.type='checkbox';field.value=id;
  add(label,'span',[d.platform,d.model,capt(id)].filter(Boolean).join(' / '));
 }
 if(!list.childElementCount)add(list,'p',aw.noModels);
 renderAwayStatus();
 if(v)void refreshAway();
}
function acceptAway(result){
 if(!result||typeof result.available!=='boolean')throw new Error('away_status_unavailable');
 awayAvailable=result.available;
 awayView=result.away||null;
 awayUnknown=false;renderAwayStatus();
}
async function refreshAway(){
 const req=awayRequest('away-status'), epoch=awayEpoch;
 if(!req||awayReading===epoch)return;
 awayReading=epoch;
 try{
  const result=await api(req);
  if(epoch===awayEpoch)acceptAway(result);
 }catch{
  if(epoch===awayEpoch){awayUnknown=!!awayView;awayAvailable=false;renderAwayStatus();}
 }finally{if(awayReading===epoch)awayReading=null;}
}
$('awayForm').onchange=renderAwayStatus;
$('awayForm').onsubmit=event=>{
 event.preventDefault();
 if(busy||!awayAvailable||awayUnknown)return;
 const req=awayRequest('away-authorize'), budgetMicros=micros($('awayBudget').value.trim());
 const maxMinutes=$('awayMinutes').valueAsNumber,maxSteps=$('awayMaxSteps').valueAsNumber;
 const modelDraftIds=[...$('awayModels').querySelectorAll('input:checked')].map(x=>x.value);
 if(!req||budgetMicros===null||!Number.isSafeInteger(maxMinutes)||maxMinutes<1||!Number.isSafeInteger(maxSteps)||maxSteps<1||maxSteps>12||!modelDraftIds.length||!$('awayStop').checked){
  $('notice').textContent=t[38];return;
 }
 const targets=modelDraftIds.map(id=>current?.targets?.[id]||(info.drafts||[]).find(x=>x.id===id)).map(x=>[x?.platform,x?.model].filter(Boolean).join(' / ')).join(', ');
 const summary=[aw.review,aw.budget+': '+money(budgetMicros),aw.minutes+': '+maxMinutes,aw.steps+': '+maxSteps,aw.models+': '+targets,aw.stop].join('\n');
 if(!window.confirm(summary))return;
 act(async()=>{awayEpoch++;acceptAway(await api({...req,away:{budgetMicros,modelDraftIds,maxMinutes,maxSteps,stopOnFailure:true}}));});
};
$('awayRevoke').onclick=()=>act(async()=>{
 const req=awayRequest('away-revoke');
 if(req){awayEpoch++;acceptAway(await api(req));}
});
setInterval(()=>{if(current&&!busy&&!document.hidden&&(awayUnknown||['armed','running','stopping'].includes(phase(awayView))))void refreshAway();},3000);

function buttons(){renderAwayStatus();const ack=$('ack').checked,v=current;for(const id of ['adopt','stage','refresh','forget'])$(id).disabled=true;$('ack').disabled=!v||v.adopted||busy;if(!v||busy)return;$('forget').disabled=false;$('refresh').disabled=v.adopted||v.replans>=info.maxReplans;$('adopt').disabled=v.adopted||!ack||!v.report.queueable;$('stage').disabled=v.adopted||!ack||!v.report.manualQueueable||v.report.queueable;}
function render(v){current=v;renderAdvice(v);renderAway(v);$('ack').checked=false;const el=$('results');el.replaceChildren();$('actions').hidden=!v;if(!v){add(el,'p',t[26]);buttons();return;}
 add(el,'p',v.adopted?(v.offline?t[33]:t[34]):t[35]);add(el,'p',v.replans+' '+t[44]+' · '+t[54]+': '+(v.report.estimateComplete?v.report.estimatedMicros:meta[6]));
 for(const s of v.report.steps){const box=add(el,'div');box.className='stage';add(box,'strong',t[roles[s.role]]+' · '+s.id);
  add(box,'p',v.adopted&&v.offline?meta[5]+': '+name(s.manual):(s.selected?t[29]+': '+name(s.selected):t[30]));if(s.dependsOn?.length)add(box,'p',t[27]+': '+s.dependsOn.join(', '));
  if(s.options?.length||s.reasons?.length){const det=add(box,'details');add(det,'summary',t[31]);for(const r of s.reasons||[])add(det,'p',reason(r));for(const o of s.options||[]){add(det,'p',name(o.id)+': '+(o.reasons?.map(reason).join('; ')||t[32]));if(o.headroomBPS!==undefined){const q={en:['quoted μUSD','remaining margin','priority'],zh:['报价（微美元）','扣除预留后的最低余量','偏好'],ja:['見積 μUSD','最小余力','優先度'],ko:['예상 μUSD','최소 여유','선호도']}[l];add(det,'p',q[0]+': '+o.quoteMicros+' · '+q[1]+': '+(o.headroomBPS/100)+'% · '+q[2]+': '+o.preference)}add(det,'code',o.id)}}
  const progress=v.progress?.find(x=>x.step===s.id);if(progress){const holds={en:['Paused','Waiting for quota','Waiting for approval','Waiting for handoff'],zh:['已暂停','正在等额度','等待授权','等待交接'],ja:['一時停止','割当待ち','承認待ち','引き継ぎ待ち'],ko:['일시 중지','할당량 대기','승인 대기','인계 대기']}[l];const state=['paused','waiting_quota','waiting_approval','handoff_pending'].indexOf(progress.state);add(box,'p',state>=0?holds[state]:t[({evidence_required:39,verified:40,stopped:41,in_progress:42,pending:43})[progress.state]??39])}}
 const proof=add(el,'details');add(proof,'summary',meta[7]);add(proof,'code',v.fingerprint);proof.style.overflowWrap='anywhere';buttons();
}
async function load(id){info=await api();$('workspace').hidden=!info.enabled;$('toggle').textContent=t[info.enabled?5:4];$('toggle').disabled=busy;const p=$('plans');p.replaceChildren();if(!info.enabled){render(null);return}stages();for(const v of info.plans||[])opt(p,v.id,capt(v.id)+' · r'+v.revision);if(id&&[...p.options].some(o=>o.value===id))p.value=id;render(p.value?await api(null,p.value):null);}
async function act(fn){if(busy)return;busy=true;$('toggle').disabled=true;$('preview').disabled=true;buttons();$('notice').textContent='';try{await fn()}catch(e){$('notice').textContent=(e.message==='planning_limit'?t[53]:e.message==='invalid_blueprint'?meta[9]:t[38])+' ['+e.message+']';}finally{busy=false;$('toggle').disabled=false;$('preview').disabled=false;buttons();}}
$('kind').onchange=stages;$('plans').onchange=()=>act(async()=>render(await api(null,$('plans').value)));$('ack').onchange=buttons;
$('toggle').onclick=()=>act(async()=>{await api({action:info.enabled?'disable':'enable'});await load()});
$('preview').onclick=()=>act(async()=>{const drafts={};for(const s of $('stages').querySelectorAll('select'))drafts[s.dataset.step]=[...s.selectedOptions].map(o=>o.value);const v=await api({action:'create',blueprint:template(),policy:{drafts,budgetMicros:0}});await load(v.id)});
for(const [id,action] of Object.entries({refresh:'refresh',adopt:'adopt',stage:'stage-offline',forget:'forget'}))$(id).onclick=()=>act(async()=>{const v=current;if(!v)return;const body={action,id:v.id,revision:v.revision};if(action==='adopt'||action==='stage-offline'){if(!$('ack').checked)return;body.fingerprint=v.fingerprint}await api(body);await load(action==='forget'?undefined:v.id);});
$('language').value=({en:'en',zh:'zh-CN',ja:'ja',ko:'ko'})[l];$('language').onchange=()=>{const u=new URL(location.href);u.searchParams.set('lang',$('language').value);location.assign(u.href);};
act(()=>load());
})();
