// SPDX-License-Identifier: AGPL-3.0-only
'use strict';
(()=>{
const keys='eyebrow title intro newTitle platform account model workspace input privacy create listTitle empty reviewLabel ackText run resume checkpoint cancel reconcile ready binding fresh created again pending planning assigned starting running paused resuming verifying needs-evidence cancelled failed completed'.split(' ');
const rows={
en:['LOCAL WORKSPACE','Supervised tasks','Prepare a task locally. Sending a turn requires a verified target, fresh quota and your separate approval.','Prepare a draft','Platform','Verified account ID (db:ID for local account readings)','Exact model ID','Authorized workspace ID','Text to review','Only a digest of the prompt is saved. Never include credentials.','Save draft without sending','Local tasks','No tasks yet.','Run: use the original text. Continue: review the new text and exact destination. A cross-agent handoff starts a new session.','I authorize one read-only turn with this exact text, workspace and target using subscription quota only.','Run once','Continue once','Save checkpoint','Cancel draft','Check receipt','Eligible for this turn','No verified binding for this account and workspace. Nothing was sent.','Quota, cost or adapter evidence is insufficient. Nothing was sent.','Draft saved. Nothing was sent.','Reload and check the task state. Do not retry an uncertain run.','Pending','Planning','Assigned','Starting','Running','Paused at checkpoint','Resuming','Turn ended; task not yet verified','Needs evidence; do not repeat','Cancelled','Failed','Completed'],
zh:['本地工作区','任务调度台','先准备本地任务。只有精确目标、额度和单次授权都通过，才会发送。','准备草稿','平台','已核验账号 ID（db:编号 可看本机账号快照）','精确模型 ID','已授权工作区 ID','待审核文本','只保存文本指纹，不保存原文。请勿输入凭据。','仅保存，不发送','本地任务','暂无任务。','首次执行需重填原文；接续前请审核新文本和目标。跨平台交接只新开会话，不搬运完整会话。','我授权使用订阅额度，向这个目标发送这一份文本，在指定工作区只读执行一次。','执行一次','接续一次','保存检查点','取消草稿','核对回执','本次可执行','账号与工作区还没有可信绑定，未发送。','额度、费用或适配器证据不足，未发送。','草稿已保存，未发送。','请重新读取任务；回执不确定时不要重跑。','待处理','规划中','已分配','正在启动','执行中','已暂停，有检查点','正在接续','该轮已结束，任务仍待验证','待核实，请勿重跑','已取消','失败','已完成'],
ja:['ローカル','タスク管理','対象、割当量、明示的な許可を確認したときだけ送信します。','下書き','プラットフォーム','確認済みアカウント ID','モデル ID','許可済み作業領域 ID','確認するテキスト','本文は保存せず、指紋のみ保持します。認証情報を含めないでください。','送信せず保存','ローカルタスク','タスクはありません。','初回は元の本文を入力。引継ぎは送信先と新しい本文を確認してください。','この本文・対象・作業領域でサブスク枠内の読み取り専用実行を１回許可します。','１回実行','１回再開','チェックポイント','取り消し','結果を照合','実行可能','アカウントと作業領域の関連付けが未確認です。未送信。','割当量・費用・実行環境が未確認です。未送信。','下書きを保存。未送信。','状態を再確認してください。不明な実行を繰り返さないでください。','待機','計画中','割当済み','開始中','実行中','一時停止','再開中','ターン終了・タスク未検証','追加確認が必要','取消済み','失敗','完了'],
ko:['로컬 작업 공간','작업 관리','대상, 사용 한도 및 개별 승인을 확인한 후에만 보냅니다.','초안 작성','플랫폼','확인된 계정 ID','정확한 모델 ID','승인된 작업 공간 ID','검토할 텍스트','원문이 아닌 지문만 저장합니다. 인증 정보를 넣지 마세요.','전송 없이 저장','로컬 작업','작업이 없습니다.','첫 실행에는 원문을 다시 입력하세요. 인계 전 새 텍스트와 대상을 확인하세요.','이 텍스트, 대상 및 작업 공간에서 구독 할당량으로 읽기 전용 실행 1회를 승인합니다.','1회 실행','1회 재개','체크포인트 저장','취소','영수증 확인','실행 가능','계정과 작업 공간의 연결이 확인되지 않았습니다. 전송하지 않았습니다.','할당량, 비용 또는 실행 증거가 부족합니다. 전송하지 않았습니다.','초안을 저장했습니다. 전송하지 않았습니다.','상태를 다시 확인하세요. 불확실한 실행은 반복하지 마세요.','대기','계획 중','할당됨','시작 중','실행 중','일시 정지','재개 중','턴 종료, 작업 미검증','증거 필요','취소됨','실패','완료']};
const language=(document.documentElement.lang||navigator.language||'en').slice(0,2),words=rows[language]||rows.en,tr=k=>words[keys.indexOf(k)]||k;
const $=id=>document.getElementById(id),base=document.body.dataset.base+'/api/v1/dispatch',form=$('draft'),list=$('tasks'),info=$('detail'),notice=$('notice');
const extra={zh:['可选：预期回复原文的 SHA-256，保存后不可变更','核对预期回复'],en:['Optional: SHA-256 of the expected verbatim reply (locked on save)','Verify expected reply'],ja:['任意：期待する返信の SHA-256（保存後変更不可）','返信を照合'],ko:['선택: 예상 응답의 SHA-256 (저장 후 변경 불가)','예상 응답 검증']}[language]||['Optional: expected reply SHA-256','Verify expected reply'];$('criterionLabel').textContent=extra[0];$('verify').textContent=extra[1];
const pc={zh:['核对本机 Codex 官方读数','仅当你点击下方按钮时，使用已固定的官方 CLI 与专用登录配置读取当前账号、模型目录和额度。可能联系 OpenAI；不发送任务、不启动模型。','允许读取一次','已读取；把这个账号 ID 复制到草稿中：','只确认读取时间范围，不知道服务端采样时间。未授权执行。','该精确模型、账号、工作区或文本与审核内容不符。模型 ID 需包含版本数字，不能用 auto / latest 等别名。'],en:['Check local Codex usage','Only this click uses the pinned CLI and dedicated profile to read the active account, model catalog and quota. May contact OpenAI; no prompt or model turn.','Allow one read','Observed. Copy this account ID for the draft:','Only the read interval is known, not the provider sample age. No execution allowed.','Check the reviewed input, account, workspace and exact model ID. A version number is required; auto/latest aliases are not supported.'],ja:['Codex を確認','明示的な操作でアカウント・モデル・利用枠を読みます。OpenAI に接続する場合があります。タスクは送信しません。','１回読み取る','確認したアカウント ID：','読み取った期間のみ確認済み。サーバー側サンプル時刻は不明、実行は未許可です。','入力・対象を確認してください。バージョン番号を含むモデル ID が必要です。'],ko:['Codex 사용량 확인','이 버튼을 눌러 계정, 모델, 한도를 읽습니다. OpenAI에 연결할 수 있지만 모델 실행은 요청하지 않습니다.','1회 조회 허용','확인한 계정 ID:','조회 구간만 알려져 있습니다. 실행을 승인하지 않습니다.','입력과 정확한 모델 ID를 확인하세요. 모델 ID에는 버전 숫자가 필요합니다.']}[language]||['Codex','Reads account, models and limits; may contact OpenAI, no model turn.','Allow one read','Observed account:','Source age unknown.','Check the exact model and reviewed input.'];$('probeCaption').textContent=pc[0];$('probeNote').textContent=pc[1];$('probe').textContent=pc[2];
const probeLabels={zh:['模型目录条目','额度读取次数','未标注具体模型','分','余量','重置','普通订阅调用：','允许','不允许','需要在桌面端配置已校验的官方 CLI 和专用登录目录。','采集尚未确认；没有发送模型任务。'],en:['catalog rows','quota reads','model unlabelled','min','remaining','resets','ordinary usage:','allowed','not allowed','Configure a verified native CLI and dedicated login directory in the desktop host.','No confirmed observation. No model turn was sent.'],ja:['カタログ項目','利用枠の読み取り回数','対象モデル不明','分','残量','リセット','通常利用：','可能','不可','専用ログイン構成と検証済みの公式 CLI の設定が必要です。','データ未確認。タスクは未送信です。'],ko:['모델 목록 항목','한도 조회 횟수','대상 모델 미표시','분','잔여','초기화','일반 사용:','허용','차단','검증된 공식 CLI와 전용 로그인 폴더 설정이 필요합니다.','조회되지 않았습니다. 모델 작업은 전송하지 않았습니다.']}[language]||['catalog rows','quota reads','model unlabelled','min','remaining','reset','ordinary usage:','allowed','denied','Configure a verified CLI and dedicated profile.','No observation. No model turn.'];
const aliasLabel={zh:'别名的显示模型（不代表该模型计费桶）',en:'quota-alias display model (not a metering assignment)',ja:'枠の表示モデル（課金モデル未確認）',ko:'사용량 별칭의 표시 모델(과금 연동 미확인)'}[language]||'display model (not metering)';
function probeText(v){const l=probeLabels;return [pc[3]+' '+v.account,v.model,v.horizonStarted+' / '+v.horizonFinished,l[0]+': '+v.catalogRows,l[1]+': '+v.quotaReads,l[6]+' '+l[v.ordinaryIncludedUsageAllowed?7:8],...(v.windows||[]).map(w=>(w.aliasDisplayModel?aliasLabel+': '+w.aliasDisplayModel:l[2])+' / '+w.scope+' / '+w.minutes+' '+l[3]+': '+l[4]+' '+w.remainingBps/100+'%, '+l[5]+' '+w.resetsAt),pc[4]].join(' · ')}
// Only the desktop's stored evidence is displayed here. The current API does
// not advertise a trusted capability for reading or interrupting the provider.
const codingWords={
 en:{title:'Codex native coding evidence',disabled:'This build does not start native coding turns. The standard run control is read-only.',readOnlyRun:'Run read-only once',session:'Native session',thread:'Native thread',turn:'Native turn',stage:'Recorded stage',terminal:'Native outcome',completed:'Turn ended; code and tests are not verified',interrupted:'This turn was interrupted; edits may remain',failed:'This turn failed; edits may remain',reserved:'Reserved locally; no turn confirmed',threadRequested:'Thread requested; no turn confirmed',threadKnown:'Thread recorded; no turn confirmed',turnRequested:'Submit boundary recorded; provider receipt unconfirmed',tracking:'Turn acknowledged; no terminal evidence yet',scopeConflict:'Scope mismatch; do not run again',notSubmitted:'No model turn was submitted',unknown:'Not confirmed',stop:'Stop requested; not confirmed stopped',stopRecorded:'A stop request is on record',source:'Terminal evidence source',notification:'Native turn-completed notification',recovery:'Read-only lookup of the original thread',receipt:'Terminal evidence SHA-256',observed:'Recorded at',refresh:'Refresh local evidence',actionsUnavailable:'This build can refresh local evidence only. It cannot query or interrupt the original turn from this screen.'},
 'zh-CN':{title:'Codex 原生编码记录',disabled:'此版本不提供发起原生编码轮次。普通执行入口仅限只读。',readOnlyRun:'只读执行一次',session:'原生会话',thread:'原生线程',turn:'原生轮次',stage:'已记录阶段',terminal:'原生轮次结果',completed:'原生轮次已结束，代码和测试尚未验收',interrupted:'该轮已中断，可能有残留改动',failed:'该轮失败，可能有残留改动',reserved:'已在本机预留，未确认模型轮次',threadRequested:'已请求创建线程，未确认模型轮次',threadKnown:'已记录线程，未确认模型轮次',turnRequested:'已记录提交边界，供应商回执未确认',tracking:'轮次已收到回执，终态尚未确认',scopeConflict:'运行范围不匹配，请勿重跑',notSubmitted:'未提交模型轮次',unknown:'尚未确认',stop:'已请求停止，尚未确认已停止',stopRecorded:'已记录停止请求',source:'终态证据来源',notification:'原生轮次结束通知',recovery:'原线程只读复核',receipt:'终态证据 SHA-256',observed:'记录时间',refresh:'刷新本机记录',actionsUnavailable:'只能刷新本机记录；此版本不提供从这里查询原轮或请求停止。'},
 'zh-TW':{title:'Codex 原生編碼記錄',disabled:'此版本不提供發起原生編碼輪次。一般執行入口僅限唯讀。',readOnlyRun:'唯讀執行一次',session:'原生工作階段',thread:'原生執行緒',turn:'原生輪次',stage:'已記錄階段',terminal:'原生輪次結果',completed:'原生輪次已結束，程式碼與測試尚未驗收',interrupted:'該輪已中斷，可能有殘留變更',failed:'該輪失敗，可能有殘留變更',reserved:'已在本機保留，未確認模型輪次',threadRequested:'已請求建立執行緒，未確認模型輪次',threadKnown:'已記錄執行緒，未確認模型輪次',turnRequested:'已記錄提交邊界，供應商回執未確認',tracking:'輪次已收到回執，最終狀態尚未確認',scopeConflict:'執行範圍不符，請勿重跑',notSubmitted:'未提交模型輪次',unknown:'尚未確認',stop:'已請求停止，尚未確認已停止',stopRecorded:'已記錄停止請求',source:'最終狀態證據來源',notification:'原生輪次結束通知',recovery:'原執行緒唯讀複核',receipt:'最終狀態證據 SHA-256',observed:'記錄時間',refresh:'重新整理本機記錄',actionsUnavailable:'只能重新整理本機記錄；此版本不提供從這裡查詢原輪次或請求停止。'},
 ja:{title:'Codex ネイティブコーディングの記録',disabled:'このビルドではネイティブコーディングを開始できません。通常実行は読み取り専用です。',readOnlyRun:'読み取り専用で１回実行',session:'ネイティブセッション',thread:'ネイティブスレッド',turn:'ネイティブターン',stage:'記録された段階',terminal:'ネイティブターンの結果',completed:'ターン終了。コードとテストは未検証',interrupted:'ターン中断。変更が残っている可能性があります',failed:'ターン失敗。変更が残っている可能性があります',reserved:'ローカルで予約済み。ターン未確認',threadRequested:'スレッド作成を要求済み。ターン未確認',threadKnown:'スレッドを記録済み。ターン未確認',turnRequested:'送信境界を記録済み。プロバイダーの応答は未確認',tracking:'ターン受付済み。終了は未確認',scopeConflict:'範囲不一致。再実行しないでください',notSubmitted:'モデルターンは未送信',unknown:'未確認',stop:'停止を要求済み。停止は未確認',stopRecorded:'停止要求の記録あり',source:'終了を確認した情報源',notification:'ネイティブターン終了通知',recovery:'元のスレッドを読み取り専用で照合',receipt:'終了証拠の SHA-256',observed:'記録時刻',refresh:'ローカル記録を更新',actionsUnavailable:'ローカル記録のみ更新できます。この画面から元のターンを照合・中断することはできません。'},
 ko:{title:'Codex 네이티브 코딩 기록',disabled:'이 빌드에서는 네이티브 코딩을 시작할 수 없습니다. 일반 실행은 읽기 전용입니다.',readOnlyRun:'읽기 전용으로 1회 실행',session:'네이티브 세션',thread:'네이티브 스레드',turn:'네이티브 턴',stage:'기록된 단계',terminal:'네이티브 턴 결과',completed:'턴 종료. 코드와 테스트는 검증되지 않음',interrupted:'턴이 중단되었습니다. 변경이 남아 있을 수 있습니다',failed:'턴이 실패했습니다. 변경이 남아 있을 수 있습니다',reserved:'로컬에서 예약됨. 턴 미확인',threadRequested:'스레드 생성을 요청함. 턴 미확인',threadKnown:'스레드를 기록함. 턴 미확인',turnRequested:'제출 경계를 기록함. 제공자 응답 미확인',tracking:'턴이 접수됨. 종료 미확인',scopeConflict:'실행 범위가 다릅니다. 다시 실행하지 마세요',notSubmitted:'모델 턴을 제출하지 않음',unknown:'미확인',stop:'중지를 요청했지만 중지되지 않았을 수 있음',stopRecorded:'중지 요청 기록 있음',source:'종료 증거 출처',notification:'네이티브 턴 종료 알림',recovery:'원래 스레드를 읽기 전용으로 확인',receipt:'종료 증거 SHA-256',observed:'기록 시간',refresh:'로컬 기록 새로고침',actionsUnavailable:'이 화면에서는 로컬 기록만 새로고칠 수 있습니다. 원래 턴을 조회하거나 중단할 수 없습니다.'}
};
const codingText=codingWords[document.documentElement.lang]||codingWords[language]||(language==='zh'?codingWords['zh-CN']:codingWords.en);
const recordedCodingStage=new Map([['reserved','reserved'],['thread-requested','threadRequested'],['thread-known','threadKnown'],['turn-requested','turnRequested'],['tracking','tracking'],['scope-conflict','scopeConflict'],['no-turn-submitted','notSubmitted']]);
const terminalCodingOutcome=new Set(['completed','interrupted','failed']);
const codingDetails={en:'Session and evidence details','zh-CN':'会话与证据详情','zh-TW':'工作階段與證據詳情',ja:'セッションと証拠の詳細',ko:'세션 및 증거 세부정보'};
const codingDetailLabel=codingDetails[document.documentElement.lang]||codingDetails[language]||(language==='zh'?codingDetails['zh-CN']:codingDetails.en);
const codingRecoveryWords={
 en:['Check original turn (read-only)','Original turn record checked','Recovery needs the original host; nothing was resubmitted.'],
 'zh-CN':['只读核对原轮次','已核对原轮次记录','当前无法通过原宿主核对；未重新提交任务。'],
 'zh-TW':['唯讀核對原輪次','已核對原輪次紀錄','目前無法透過原主機核對；未重新提交任務。'],
 ja:['元のターンを読み取り専用で確認','元のターンの記録を確認しました','元のホストで確認できません。再送信していません。'],
 ko:['원래 턴을 읽기 전용으로 확인','원래 턴의 기록을 확인했습니다','원래 호스트에서 확인할 수 없습니다. 다시 제출하지 않았습니다.']
};
const codingRecoveryText=codingRecoveryWords[document.documentElement.lang]||codingRecoveryWords[language]||(language==='zh'?codingRecoveryWords['zh-CN']:codingRecoveryWords.en);
const checkedCodingRuns=new Set();
function canCheckCoding(t){
 const c=t?.nativeCoding;
 return Boolean(c&&['turn-requested','tracking'].includes(c.stage)&&c.nativeThread&&c.nativeSession&&!c.nativeTerminal&&/^[a-f0-9]{32}$/.test(t.id)&&/^[a-f0-9]{32}$/.test(t.runID));
}
const codingSeparator=language==='zh'||language==='ja'?'：':': ';
// Only the read-side server attestation establishes terminal identity.
function trustedCodingTerminal(c){return c?.terminalIdentityVerified===true&&terminalCodingOutcome.has(c.nativeTerminal)}
function displayPhase(t){
 const c=t.nativeCoding;
 if(c&&(c.stage==='unknown'||(['verifying','completed','failed'].includes(t.phase)&&!trustedCodingTerminal(c))))return tr('needs-evidence');
 return tr(t.phase);
}
function renderCoding(t) {
 const c=t.nativeCoding;
 if(!c){if(t.choice.platform==='codex'){const note=document.createElement('p');note.id='nativeCodingUnavailable';note.textContent=codingText.disabled;info.appendChild(note)}return}
 const box=document.createElement('aside');box.id='nativeCodingEvidence';box.setAttribute('aria-labelledby','nativeCodingTitle');
 const title=document.createElement('h4');title.id='nativeCodingTitle';title.textContent=codingText.title;box.appendChild(title);
 const paragraph=(text,id,parent=box)=>{const el=document.createElement('p');if(id)el.id=id;el.textContent=text;parent.appendChild(el)};
 const field=(key,value,parent)=>{if(typeof value==='string'&&value)paragraph(codingText[key]+codingSeparator+value,'',parent)};
 const outcome=terminalCodingOutcome.has(c.nativeTerminal)?c.nativeTerminal:'';
 const sourced=c.terminalSource==='turn/completed'?'notification':c.terminalSource==='thread/read'?'recovery':'';
 const hasTerminal=trustedCodingTerminal(c);
 if(hasTerminal)field('terminal',codingText[outcome]);
 else field('stage',codingText[recordedCodingStage.get(c.stage)||'unknown']);
 if(c.stopRequested)paragraph(codingText[hasTerminal||c.stage==='no-turn-submitted'?'stopRecorded':'stop'],'nativeCodingStop');
 const details=document.createElement('details'),summary=document.createElement('summary');
 summary.textContent=codingDetailLabel;details.appendChild(summary);
 field('session',c.nativeSession,details);field('thread',c.nativeThread,details);field('turn',c.nativeTurn,details);
 if(hasTerminal){field('source',codingText[sourced],details);field('receipt',c.evidence,details)}
 if(Number.isSafeInteger(c.observedAtUnixMs)&&c.observedAtUnixMs>0){
  const observed=new Date(c.observedAtUnixMs);if(Number.isFinite(observed.getTime()))field('observed',new Intl.DateTimeFormat(document.documentElement.lang||'en',{dateStyle:'short',timeStyle:'medium'}).format(observed),details);
 }
 if(details.children.length>1)box.appendChild(details);
 if(canCheckCoding(t)){
  const check=document.createElement('button');check.id='checkOriginalNativeCoding';check.type='button';check.textContent=codingRecoveryText[0];
  check.disabled=checkedCodingRuns.has(t.runID)||busy;
  check.onclick=async()=>{
   if(busy||checkedCodingRuns.has(t.runID)||list.value!==t.id||selected?.task?.id!==t.id||selected.task.runID!==t.runID||!canCheckCoding(selected.task))return;
   checkedCodingRuns.add(t.runID);busy=true;check.disabled=true;setButtons();
   try{
    await call(base,{action:'codex-coding-read-owned',id:t.id,nativeRun:t.runID,reviewed:true});
    if(list.value===t.id&&selected?.task?.runID===t.runID){await detail();if(selected?.task?.id===t.id&&selected.task.runID===t.runID)notice.textContent=codingRecoveryText[1]}
   }catch(e){
    if(list.value===t.id&&selected?.task?.runID===t.runID){
     if(e.message==='verified_native_coding_authority_unavailable')notice.textContent=codingRecoveryText[2];
     else showErr(e);
    }
   }finally{busy=false;setButtons()}
  };
  box.appendChild(check);
 }else paragraph(codingText.actionsUnavailable);
 const refresh=document.createElement('button');refresh.id='refreshNativeCodingEvidence';refresh.type='button';refresh.textContent=codingText.refresh;
 refresh.onclick=()=>{if(!busy&&selected?.task?.id===t.id&&selected.task.runID===t.runID&&list.value===t.id){
  const wasOpen=details.open;
  detail().then(()=>{if(selected?.task?.id!==t.id||selected.task.runID!==t.runID)return;const next=$('nativeCodingEvidence');if(next?.querySelector('details'))next.querySelector('details').open=wasOpen;$('refreshNativeCodingEvidence')?.focus()}).catch(showErr)
 }};
 box.appendChild(refresh);info.appendChild(box);
}
let selected=null,busy=false,seq=0;
for(const k of keys){if($(k))$(k).textContent=tr(k)}document.querySelectorAll('[data-t]').forEach(v=>v.textContent=tr(v.dataset.t));
$('run').textContent=codingText.readOnlyRun;
if($('crossReviewWorkbench'))$('crossReviewWorkbench').textContent=language==='zh'?(document.documentElement.lang==='zh-TW'?'獨立交叉審查':'独立交叉审查'):language==='ja'?'独立クロスレビュー':language==='ko'?'독립 교차 검토':'Independent cross-review';
const choice=()=>Object.fromEntries(['platform','account','model','workspace'].map(k=>[k,form.elements[k].value.trim()]));
function setButtons(){
 const t=selected?.task,r=selected?.readiness,review=$('ack').checked,codingMode=Boolean(t?.nativeCoding);
 for(const row of [$('run').parentElement,$('ack').closest('label'),$('reviewLabel')])row.style.display=codingMode?'none':'';
 for(const [id,enabled] of Object.entries({run:t&&['pending','planning','assigned'].includes(t.phase)&&Object.entries(choice()).every(([k,v])=>t.choice[k]===v)&&r.eligible&&review,resume:t?.phase==='paused'&&review,verify:t?.phase==='verifying'&&t.hasVerifier,checkpoint:t?.phase==='verifying',cancel:t&&['pending','planning','assigned','paused'].includes(t.phase),reconcile:t&&['starting','running','resuming','needs-evidence'].includes(t.phase)}))$(id).disabled=busy||codingMode||!enabled;
 const check=$('checkOriginalNativeCoding');if(check)check.disabled=busy||!canCheckCoding(t)||checkedCodingRuns.has(t.runID);
 $('create').disabled=busy;
}
async function call(url,data){const r=await fetch(url,data?{method:'POST',headers:{'Content-Type':'application/json','X-Requested-With':'OrbitRun-Dispatch'},body:JSON.stringify(data)}:{cache:'no-store'});let b;try{b=await r.json()}catch{throw Error('unavailable')};if(!r.ok)throw Error(b.readiness?.reasons?.[0]?.code||b.error||'unavailable');return b}
function why(reason){if(reason?.code?.startsWith('queue_')&&window.orbitRunQueueMessage)return window.orbitRunQueueMessage(reason.code);if(!reason) return tr('ready');return (reason.code==='account_workspace_binding_unavailable'?tr('binding'):tr('fresh'))+' ['+reason.code+(reason.window?': '+reason.window:'')+']'}
async function detail(){const version=++seq;selected=null;document.dispatchEvent(new CustomEvent('or:queue-selection',{detail:null}));$('ack').checked=false;info.replaceChildren();setButtons();if(!list.value){info.textContent=tr('empty');return}
 const data=await call(base+'?id='+encodeURIComponent(list.value));if(version!==seq)return;selected=data;document.dispatchEvent(new CustomEvent('or:queue-selection',{detail:data.task}));
 const t=data.task,c=t.choice,add=(tag,text)=>{const el=document.createElement(tag);el.textContent=text;info.appendChild(el)};
 if(/^[a-f0-9]{32}$/.test(t.id)){
   const link=document.createElement('a'), lg=document.documentElement.lang;
   link.id='draftRelayForTask';
   link.href=document.body.dataset.base+'/?relay_source_task='+encodeURIComponent(t.id)+'#handoff';
   link.textContent=lg==='zh-TW'?'從此任務準備接力':language==='zh'?'用此任务准备接力':language==='ja'?'このタスクから引継ぎ案を作成':'Draft relay for this task';
   info.appendChild(link);
 }
 add('h3',c.platform+' / '+c.model);add('p',c.account+' · '+c.workspace);add('p',displayPhase(t)+' · r'+t.revision);if(t.runID)add('small','Run '+t.runID);if(!t.nativeCoding&&t.evidence){const e=t.evidence;add('p',e.target.platform+' / '+e.target.model+' · '+e.status);add('small','Session '+e.nativeSession)}
 if(data.observation){
 const labels={en:['CLI installed','CLI not detected','account snapshot, not exact-model quota','stale'],zh:['检测到 CLI','未检测到 CLI','账号快照，不是具体模型额度','已过期'],ja:['CLI あり','CLI 未検出','アカウントの測定値（モデル別ではありません）','期限切れ'],ko:['CLI 설치됨','CLI를 찾지 못함','계정 측정값(모델별 할당량 아님)','만료됨']}[language]||['CLI installed','CLI not detected','account snapshot','stale'];const o=data.observation;if(o.official)add('p',probeText(o.official));add('p',o.cliOnPath?labels[0]:labels[1]);for(const w of o.windows||[])add('p',labels[2]+' · '+w.id+': '+w.remainingPercent+'%'+(w.fresh?'':' ('+labels[3]+')'))
 }
 renderCoding(t);
 if(!t.nativeCoding){if(!data.readiness.eligible){for(const item of data.readiness.reasons)add('p',why(item))}else add('p',tr('ready'));}
 for(const k of ['account','platform','model','workspace'])form.elements[k].value=c[k];setButtons()}
async function listTasks(id){const items=await call(base);document.dispatchEvent(new CustomEvent('or:queue-list',{detail:items}));list.replaceChildren();for(const task of items){const opt=document.createElement('option');opt.value=task.id;opt.textContent=task.choice.model+' · '+displayPhase(task)+' · '+task.id.slice(0,6);list.appendChild(opt)}if(id&&/^[a-f0-9]{32}$/.test(id)){if(!items.some(t=>t.id===id)){const op=document.createElement('option');op.value=id;op.textContent=id.slice(0,8);list.appendChild(op)}list.value=id}await detail()}
function showErr(e){notice.textContent=(e.message==='check_reviewed_input'?pc[5]:tr('again'))+' ['+e.message+']'}
async function action(act){if(busy||(act!=='create'&&selected?.task?.nativeCoding))return;busy=true;setButtons();let id=selected?.task?.id;
 try{const result=await call(base,{action:act,id:id||'',revision:selected?.task.revision||0,choice:choice(),expectedReplyDigest:act==='create'?form.elements.digest.value.trim():'',text:['run','create','continue'].includes(act)?form.elements.text.value:'',reviewed:$('ack').checked});id=result.id||result.task?.id;notice.textContent=act==='create'?tr('created'):'';await listTasks(id)}catch(e){showErr(e);try{await listTasks(id)}catch(_){}}
 finally{busy=false;setButtons()}}
$('probe').onclick=async()=>{const q=choice();if(q.platform!=='codex'||!q.model){$('probeOutput').textContent=pc[5];return}const btn=$('probe');btn.disabled=true;try{const v=await call(base,{action:'observe-codex',choice:{platform:q.platform,model:q.model},reviewed:true});$('probeOutput').textContent=probeText(v)}catch(e){$('probeOutput').textContent=(e.message==='probe_requires_pinned_cli_and_dedicated_profile'?probeLabels[9]:e.message==='exact_openai_model_not_observed'?pc[5]:probeLabels[10])+' ['+e.message+']'}finally{btn.disabled=false}};
document.addEventListener('or:queue-refresh',e=>{if(list.value===e.detail)listTasks(e.detail).catch(showErr)});
form.onsubmit=e=>{e.preventDefault();action('create')};for(const b of document.querySelectorAll('[data-action]'))b.onclick=()=>action(b.dataset.action);
if($('dispatchNoticesLink'))$('dispatchNoticesLink').textContent=language==='zh'?(document.documentElement.lang==='zh-TW'?'本機通知中心':'本地通知中心'):language==='ja'?'ローカル通知センター':language==='ko'?'로컬 알림 센터':'Local notification center';
list.onchange=()=>detail().catch(showErr);$('ack').onchange=setButtons;form.oninput=()=>{$('ack').checked=false;setButtons()};setButtons();listTasks(new URLSearchParams(location.search).get('task')).catch(showErr);
})();
