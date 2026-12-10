// SPDX-License-Identifier: AGPL-3.0-only
(() => {
  'use strict';
  const by = id => document.getElementById('relay142' + (id ? '-' + id : ''));
  const root = by('');
  if (!root) return;
  const keys = ('title description blocked optIn exactTitle sourceChoice destinationChoice choose rulesTitle rulesNote match all any shortThreshold weeklyThreshold ' +
    'milestone sourceStopped sourceFailed draft edit savedID status approvals approvalNote approveSource approveDestination permitAPI preview dryRun run cancel ' +
    'format fmtText render confirm yes no hypothetical actual matched notMatched unsaved invalid failed unavailable idle ready copied checkpoint returned next').split(' ');
  const EN = [
    'Automatic handoff · offline test', 'Evaluate typed conditions and carry a reviewed checkpoint between two simulated agents. Nothing is sent to a model.',
    'Real provider routes are unavailable here.', 'Enable the local synthetic exercise', 'Exact test targets', 'Source platform, account, model',
    'Destination platform, account, model', 'Select…', 'Trigger conditions',
    'Blank or unchecked conditions are off. Quota fires only when a matching fresh window crosses downward; unknown evidence blocks the handoff.',
    'Condition matching','Match all','Match any','Remaining short-window quota at or below (%)','Remaining weekly quota at or below (%)',
    'Verified milestone ID','Source stopped','Source failed','Save synthetic draft','Save rules and revoke old approvals','Saved task ID','Load local status',
    'Separate decisions','Each approval covers this exact saved plan. No permission to contact a provider is granted.',
    'Approve source','Approve destination','Allow automatic fixture API','Inspect saved evidence','Simulate the displayed conditions',
    'Advance or check receipt','Cancel and revoke','Report format','Plain text','Open reviewed report','Confirm this exact synthetic decision?',
    'Approved','Not approved','Hypothetical only; no state or score changed.','Only recorded evidence reviewed.','Matched','Not matched',
    'Unsaved rules. Save them before approving or running.','Check the rule fields and choose both exact targets.',
    'Operation stopped; check the task state. An uncertain run is never repeated.','The local endpoint is not available.',
    'No local task selected.','Synthetic plan selected. Check both labels and the rules.','Reviewed report is displayed below.',
    'Verified checkpoint','Returned result digest','Next step',
  ];
  const ZH = [
    '自动交接 · 离线演练','使用结构化条件组合，在两个模拟 Agent 之间递交已审核的检查点，不请求任何模型。',
    '此处没有配置真实服务商路线。','开启本地合成演练','指定确切的演练目标','来源平台、账号、模型','接收平台、账号、模型','请选择…',
    '触发条件','留空或不勾选即关闭。额度必须在同一新鲜周期向下跨线；遇到未知证据不会交接。',
    '触发方式','全部满足','任一满足','短周期剩余额度降至（%）','周周期剩余额度降至（%）','已验证里程碑 ID','来源已停止','来源已失败',
    '保存演练草稿','保存规则并撤销旧授权','已保存任务 ID','读取本地状态','分别确认','每项只授权当前保存过的精确草稿，不同意联系真实平台。',
    '确认来源','确认接收方','单独允许模拟 API 自动接力','检查已保存证据','假设出现页面上的触发条件','推进或核查回执','取消并撤销授权',
    '报告格式','纯文本','打开审核报告','确认这项针对精确演练目标的授权？','已确认','未确认','仅假设，未改变任务状态。','仅核对已保存证据。',
    '条件满足','条件未满足','规则尚未保存。保存后再授权或执行。','请检查规则填写并明确选择两个目标。',
    '操作停止，请查看状态；回执不确定时不会重播。','本地入口无法访问。','未选择本地任务。','已选演练计划。请核对两个标签和规则。',
    '下方列出已审核报告。','已核对检查点','返回结果摘要','下一步',
  ];
  const TW = [
    '自動交接 · 離線演練','使用結構化條件組合，在兩個模擬 Agent 之間交接已審閱的檢查點，不會呼叫任何模型。',
    '此處沒有真正的服務商路線。','開啟本機合成演練','指定確切的演練目標','來源平台、帳戶、模型','接收平台、帳戶、模型','請選擇…',
    '觸發條件','留白或不選取即關閉。配額僅在同一新鮮週期向下穿越門檻時觸發；不明證據會阻止交接。',
    '觸發方式','全部符合','任一符合','短週期剩餘配額降至（%）','週配額降至（%）','已驗證的里程碑 ID','來源已停止','來源已失敗',
    '儲存演練草稿','儲存規則並撤銷舊授權','已儲存的任務 ID','讀取本機狀態','分別確認','每項授權只涵蓋這份確切草稿，不會聯絡服務商。',
    '確認來源','確認接收端','單獨允許模擬 API 自動交接','檢查已儲存證據','假設畫面上的條件觸發','推進或核對回執','取消並撤銷授權',
    '報告格式','純文字','開啟審閱報告','確認這項指定演練目標的授權？','已確認','未確認','僅為假設，不會改變狀態。','只檢查已儲存證據。',
    '條件符合','條件不符','規則尚未儲存。先儲存再授權或執行。','請檢查規則並確切選擇兩個目標。',
    '操作已停止，請查看狀態。未知的回執不會重試。','無法使用本機入口。','未選擇本機任務。','已選演練計畫，請核對雙方標籤和規則。',
    '下方是已審閱報告。','已驗證的檢查點','回傳結果摘要','下一步',
  ];
  const JA = [
    '自動引き継ぎ · オフライン演習','設定した条件を評価し、確認済みチェックポイントを二つの模擬エージェント間で受け渡します。モデルには送信しません。',
    '実際のプロバイダー経路は利用できません。','ローカル模擬演習をオンにする','演習の正確な対象','送信元のサービス・アカウント・モデル','送信先のサービス・アカウント・モデル','選択…',
    '発動条件','空欄や未選択は無効です。新しい同じ期間の値が閾値を下回った時のみ発動します。不明な証拠は処理を止めます。',
    '条件の組み合わせ','すべて一致','いずれか一致','短期の残り利用枠（%）','週間の残り利用枠（%）','確認済みマイルストーン ID','送信元が停止','送信元が失敗',
    '模擬タスクを保存','変更を保存し旧承認を取り消す','保存済みタスク ID','ローカル状況を読み込む','個別の承認','承認はこの計画だけに適用されます。プロバイダーへの連絡は許可されません。',
    '送信元を承認','送信先を承認','模擬 API の自動利用を個別に許可','保存済み証拠を確認','表示中の条件を仮に成立させる','続行または受領確認','取消と承認の撤回',
    'レポート形式','テキスト','確認済みレポートを開く','この演習対象に対する承認でよいですか？','承認済み','未承認','仮定のみ。状態は変更されません。','記録済みの証拠のみ確認。',
    '条件に一致','条件に不一致','未保存のルールです。先に保存してください。','条件を確認し、両方の対象を選択してください。',
    '操作を停止しました。状態を確認してください。不明な処理を繰り返しません。','ローカル機能を使用できません。','ローカルタスクが選択されていません。',
    '演習計画を選びました。両ラベルと条件を確認してください。','確認済みレポートを下に表示します。','確認済みチェックポイント','結果のダイジェスト','次の操作',
  ];
  const KO = [
    '자동 인계 · 오프라인 연습','정해진 조건에 따라 확인된 체크포인트를 가상 에이전트 사이에서 옮깁니다. 모델에 보내지 않습니다.',
    '실제 제공업체 경로가 없습니다.','로컬 모의 연습 켜기','정확한 연습 대상','출발 플랫폼, 계정, 모델','도착 플랫폼, 계정, 모델','선택…',
    '실행 조건','비워 두거나 선택하지 않으면 꺼집니다. 최신 동일 기간의 잔여량이 임계치 아래로 내려갈 때 적용됩니다. 불확실하면 멈춥니다.',
    '조건 조합','모두 일치','하나 이상 일치','단기 잔여 한도 (%)','주간 잔여 한도 (%)','검증된 마일스톤 ID','출발 작업 중지','출발 작업 실패',
    '모의 초안 저장','조건 저장 및 이전 승인 취소','저장된 작업 ID','로컬 상태 열기','개별 결정','각 승인은 저장한 정확한 계획에만 적용되며 실제 제공업체에 연락하지 않습니다.',
    '출발 승인','도착 승인','모의 자동 API를 별도로 허용','저장된 증거 확인','표시한 조건을 가정해 모의 실행','계속 또는 영수증 확인','취소 및 승인 철회',
    '보고서 형식','텍스트','검토 보고서 열기','이 연습 대상에 대한 승인을 확인할까요?','승인됨','미승인','가정일 뿐이며 상태는 바뀌지 않습니다.','저장된 증거만 확인합니다.',
    '조건 충족','조건 불충족','저장하지 않은 조건입니다. 먼저 저장하세요.','조건을 확인하고 양쪽 대상을 선택하세요.',
    '작업을 중단했습니다. 상태를 확인하세요. 불확실한 요청은 재시도하지 않습니다.','로컬 기능을 사용할 수 없습니다.','선택한 로컬 작업이 없습니다.',
    '연습 계획을 선택했습니다. 두 레이블과 조건을 확인하세요.','아래에 검토 보고서가 있습니다.','검증된 체크포인트','결과 해시','다음 작업',
  ];
  const lang = () => (document.documentElement.lang || 'en').toLowerCase();
  const t = key => {
    const l = lang();
    const table = l.includes('zh-tw') || l.includes('zh-hant') ? TW : l.startsWith('zh') ? ZH : l.startsWith('ja') ? JA : l.startsWith('ko') ? KO : EN;
    return table[keys.indexOf(key)] || EN[keys.indexOf(key)] || key;
  };
  function historicalLabel() {
    const l=lang();
    if(l.includes('zh-tw')||l.includes('zh-hant'))return '這是當時已存的觸發判斷，不是目前配額或新的授權。';
    if(l.startsWith('zh'))return '这是当时保存的触发判断，不代表当前额度或新授权。';
    if(l.startsWith('ja'))return '記録時点での判定です。現在の利用枠や新たな承認ではありません。';
    if(l.startsWith('ko'))return '당시 저장된 조건 판단이며 현재 한도나 새로운 승인이 아닙니다.';
    return 'Recorded trigger decision at that time, not current quota and not new permission.';
  }
  const hints = {
    verified_exact_result: ['Exact synthetic result verified; no further action.','已核对精确的模拟结果，无需再次运行。'],
    cancelled_no_outstanding_run: ['Cancelled. No live reservation remains.','已取消，当前没有未结束的运行预约。'],
    cancel_requested_stop_requires_ack: ['Revoked; wait for the matching stop acknowledgment.','已撤销授权；仍须核对本次停止回执。'],
    rules_off: ['Add and save a trigger condition to allow a new approval.','请添加并保存触发条件，再分别确认授权。'],
    permission_expired: ['This approval has expired. Review a new plan.','授权已过期，请另外审核新的草稿。'],
    source_and_destination_automatic_permission_required: ['Approve the shown source and destination separately.','分别确认当前草稿的来源和接收方。'],
    automatic_api_permission_not_granted: ['Grant separate automatic fixture API permission if intended.','如确需自动演练，请单独确认模拟 API 授权。'],
    no_supported_provider_contract: ['No verified connector or enforceable cost cap; nothing sent.','无受支持的执行合同或硬预算限制；未发送。'],
    unconfirmed_do_not_replay: ['Check the recorded run only; never repeat an unconfirmed action.','只核查已有运行记录，不重发未确认请求。'],
    receipt_unconfirmed_read_only_reconcile_never_replay: ['Receipt unconfirmed. Reconcile the same ID without resending.','回执未确认。只能核查同一任务，不得重发。'],
    accepted_after_uncertainty_wait_for_matching_evidence: ['Earlier uncertainty remains. Wait for a confirmed source trigger.','先前仍有不确定性。等待可核实的来源触发证据。'],
    accepted_after_uncertainty_wait_for_terminal_evidence: ['Earlier uncertainty remains. Wait for a confirmed terminal receipt.','先前仍有不确定性。等待可核实的完成或失败回执。'],
    unknown_blocks_execution: ['Missing or stale trigger evidence; do not advance.','触发证据缺失或过期，暂不推进。'],
    source_accepted_no_matching_trigger: ['Source accepted; the saved triggers do not match its current evidence.','来源已接受任务；当前证据不足以满足已保存条件。'],
    destination_accepted_wait_for_result: ['Destination accepted. Check the same ID later for a result.','接收方已接受。稍后查看同一任务的结果。'],
    returned_no_task_verifier: ['A result returned, but this task has no expected digest; it is not verified complete.','已有返回结果，但未预设结果摘要，不能判定完成。'],
    state_changed: ['Reload this task and use its current state.','请重新读取同一任务的当前状态。'],
    checkpoint_or_stop_unconfirmed: ['An exact stop or checkpoint was not confirmed; no forwarding.','停止或检查点未获确认，不继续转交。'],
  };
  const receiptWords = {
    en:['Source receipt','Destination receipt','accepted','stop acknowledged','reserved, unconfirmed','running','stopped','failed','returned'],
    zh:['来源回执','接收方回执','接受任务','停止已确认','已保留、未确认','运行中','已停止','已失败','已返回'],
    tw:['來源回執','接收端回執','已接受任務','已確認停止','已保留、未確認','執行中','已停止','已失敗','已回傳'],
    ja:['送信元の受領票','送信先の受領票','受付済み','停止確認済み','予約済み・未確認','実行中','停止済み','失敗','返信あり'],
    ko:['출발 영수증','도착 영수증','수락','중지 확인','예약됨, 미확인','실행 중','중지됨','실패','반환됨'],
  };
  function receiptLine(receipt, from) {
    if (!receipt) return '';
    const l=lang(), w=receiptWords[l.includes('zh-tw')||l.includes('zh-hant')?'tw':l.slice(0,2)]||receiptWords.en;
    const states={reserved_unconfirmed:w[4],running:w[5],stopped:w[6],failed:w[7],returned:w[8]};
    return [w[from?0:1]+': '+(states[receipt.state]||receipt.state), receipt.model, receipt.run,
       w[2]+': '+t(receipt.accepted?'yes':'no'), w[3]+': '+t(receipt.stopAcknowledged?'yes':'no'),
       receipt.observedAt && !receipt.observedAt.startsWith('0001-') ? receipt.observedAt : ''].filter(Boolean).join(' · ');
  }
  function reasonHint(reason) {
    if (!reason) return '';
    const localized = hints[reason]?.[lang().startsWith('zh')?1:0];
    return t('next')+': '+(localized||t('failed'))+' ('+reason+')';
  }
  const base = (document.querySelector('meta[name=base-path]')?.content || '') + '/api/v1/relay142';
  let example = null, view = null, busy = false, dirty = false;
  let timer=null, watch=null, monitoringStopped=false;
  const watchCopy={
    en:['Keep watching this same running ID (max 15 minutes).','Stopping observation does not stop the running task.','Watching this ID…','Observation stopped.'],
    zh:['持续观察这一运行 ID（最多 15 分钟）。','停止观察不会停止已开始的任务。','正在观察同一任务…','已停止观察。'],
    tw:['持續查看這個執行 ID（最多 15 分鐘）。','停止觀察不會停止已開始的任務。','正在查看這個任務…','已停止觀察。'],
    ja:['この実行 ID を観察し続ける（最大 15 分間）。','観察を止めてもタスクは停止しません。','同じ ID を観察中…','観察を停止しました。'],
    ko:['같은 실행 ID를 계속 관찰 (최대 15분).','관찰을 멈춰도 작업은 멈추지 않습니다.','같은 ID를 관찰 중…','관찰을 중단했습니다.'],
  };
  function watchText(i){const l=lang();return (watchCopy[l.includes('zh-tw')||l.includes('zh-hant')?'tw':l.slice(0,2)]||watchCopy.en)[i];}
  function stopWatch(){if(watch)monitoringStopped=true;watch=null;clearTimeout(timer);timer=null;}
  function watchValid(w){return watch===w&&!dirty&&current()&&by('monitor').checked&&view?.id===w.id&&!view.cancelRequested&&Date.now()<w.until;}
  function nextWatch(w){
    const receipt=view?.destinationReceipt || view?.sourceReceipt;
    if(!watchValid(w)||view.phase!=='running'||!receipt?.accepted||receipt.state!=='running'){stopWatch();return;}
    timer=setTimeout(()=>{
      if(watch!==w)return;
      if(!watchValid(w)||busy){stopWatch();update();return;}
      call('run',{id:w.id},w);
    },Math.min(1500,Math.max(0,w.until-Date.now())));
  }
  const current = () => by('enable').checked;
  const targetLabel = x => x ? x.platform + ' / ' + x.account + ' / ' + x.model : '';
  const ruleIDs = ['match','short','weekly','milestone','stopped','failed'];
  const out = by('result');
  const text = (id,value) => { by(id).textContent = value; };
  function labels() {
    root.querySelectorAll('[data-r142]').forEach(el => { el.textContent = t(el.dataset.r142); });
    text('monitor-label',watchText(0));text('monitor-note',watchText(1));
    by('output').setAttribute('aria-label', t('format'));
  }
  function readRules() {
    const conditions = [];
    for (const [field,window] of [['short','short'],['weekly','weekly']]) {
      const el = by(field);
      if (!el.value) { if (el.validity.badInput) throw Error('rule'); continue; }
      if (!el.checkValidity()) throw Error('rule');
      conditions.push({kind:'quota-crossing',window,belowBps:Math.round(Number(el.value)*100)});
    }
    const name = by('milestone').value.trim();
    if (name) { if (!/^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$/.test(name)) throw Error('rule'); conditions.push({kind:'milestone',name}); }
    if (by('stopped').checked) conditions.push({kind:'source-stopped'});
    if (by('failed').checked) conditions.push({kind:'source-failed'});
    return {match:by('match').value,conditions};
  }
  function fillRules(r) {
    by('match').value = r?.match || 'all';
    for (const k of ['short','weekly','milestone']) by(k).value = '';
    by('stopped').checked = false; by('failed').checked = false;
    for (const c of r?.conditions || []) {
      if (c.kind==='quota-crossing' && ['short','weekly'].includes(c.window)) by(c.window).value = c.belowBps / 100;
      if (c.kind==='milestone') by('milestone').value = c.name;
      if (c.kind==='source-stopped') by('stopped').checked = true;
      if (c.kind==='source-failed') by('failed').checked = true;
    }
  }
  function update() {
    by('controls').hidden = !current();
    by('task').hidden = !view;
    by('state').textContent = view ? [
      view.id + ' · ' + view.phase,
      targetLabel(view.plan?.source) + ' → ' + targetLabel(view.plan?.destination),
      t('approveSource') + ': ' + t(view.sourceApproved?'yes':'no') + ' · ' + t('approveDestination') + ': ' + t(view.destinationApproved?'yes':'no') + ' · ' + t('permitAPI') + ': ' + t(view.apiAllowed?'yes':'no'),
      view.checkpointDigest && t('checkpoint')+': '+view.checkpointDigest,
      view.resultDigest && t('returned')+': '+view.resultDigest,
      receiptLine(view.sourceReceipt,true),receiptLine(view.destinationReceipt,false),reasonHint(view.reason),
    ].filter(Boolean).join('\n') : t('idle');
    by('state').style.whiteSpace = 'pre-wrap';
    by('enable').disabled = busy;
    text('monitor-status',watch?watchText(2):monitoringStopped?watchText(3):'');
    ['source','destination',...ruleIDs,'id','format','status'].forEach(id => { by(id).disabled = busy; });
    const fixed = !view || busy || !current();
    const started = !!view?.runId;
    const terminal = ['cancelled','completed','failed'].includes(view?.phase);
    by('draft').disabled = busy || !example || !by('source').value || !by('destination').value;
    by('edit').disabled = fixed || !dirty || started || terminal;
    by('approve-source').disabled = fixed || dirty || started || view?.sourceApproved || terminal;
    by('approve-destination').disabled = fixed || dirty || started || view?.destinationApproved || terminal;
    by('api').disabled = fixed || dirty || started || view?.apiAllowed || terminal;
    by('preview').disabled = fixed || dirty;
    by('dry-run').disabled = fixed || dirty;
    by('run').disabled = fixed || dirty || !!watch || terminal || !view?.sourceApproved || !view?.destinationApproved || !view?.apiAllowed;
    by('cancel').disabled = fixed || terminal;
    by('render').disabled = fixed || !view?.checkpointDigest;
  }
  function accept(next, resetEditor=false) {
    if (!next || next.mode!=='fixture' || !next.id) return;
    view = next; by('id').value = next.id;
    if (resetEditor) { fillRules(next.plan?.rules); dirty=false; }
  }
  async function call(action,payload,watched=null) {
    if (busy || !current()) return;
    if(['draft','status','edit-rules','cancel'].includes(action))stopWatch();
    let success=false;
    busy = true; update(); out.textContent = '';
    if (action!=='preview' && action!=='dry-run') { by('why').hidden=true; }
    if (action==='draft' || action==='status') { by('output').hidden=true; }
    try {
      const response = await fetch(base, {method:'POST', cache:'no-store', credentials:'same-origin',
        headers:{'Content-Type':'application/json','X-OrbitRun-Relay':'1','X-Requested-With':'OrbitRun-Relay'}, body:JSON.stringify({action,...payload})});
      const data = await response.json();
      if(data.view) accept(data.view,['draft','status','edit-rules'].includes(action) && response.ok);
      if(!response.ok || data.error) {out.textContent=t('failed')+(data.error?' ('+data.error+')':'');return;}
      if(data.preview) {
        const p=data.preview;
        text('why',[(p.hypothetical?t('hypothetical'):p.historical?historicalLabel():t('actual')),t(p.matched?'matched':'notMatched')+': '+p.reason,
          ...(p.conditions||[]).map(d=>[d.condition.kind,d.condition.window||d.condition.name,d.outcome,d.reason].filter(Boolean).join(' · '))].join('\n'));
        by('why').hidden=false;
      }
      success=!watched || (data.view?.id===watched.id && data.view?.mode==='fixture');
      if(typeof data.rendered==='string') { by('output').value=data.rendered; by('output').hidden=false;out.textContent=t('copied'); }
    } catch (_) { out.textContent=t('unavailable'); }
    finally { busy=false;if(watched&&watch===watched){if(success)nextWatch(watched);else stopWatch();}update(); }
  }
  by('enable').addEventListener('change',async () => {
    if (!current()) { stopWatch();by('monitor').checked=false;view=null; example=null; dirty=false; update(); return; }
    busy=true;update();
    try {
      const response=await fetch(base,{cache:'no-store',credentials:'same-origin'});
      if(!response.ok) throw Error('relay');
      const data=await response.json();
      if(data.fixtureExample?.mode!=='fixture')throw Error('relay');
      example=data.fixtureExample;
      for(const key of ['source','destination']) {
        const select=by(key);
        select.replaceChildren(new Option(t('choose'),''),
          new Option(targetLabel(example[key]),key));
      }
      fillRules(example.rules);
      text('plan', example.goal+' · '+example.workspace);
      out.textContent=t('ready');
    } catch (_) {out.textContent=t('unavailable');}
    finally {busy=false;update();}
  });
  for(const key of ruleIDs) by(key).addEventListener('input',() => { dirty=!!view; out.textContent=dirty?t('unsaved'):'';update(); });
  for(const key of ['source','destination']) by(key).addEventListener('change',update);
  by('draft').onclick=() => {
    if (!example || !by('source').value || !by('destination').value) return;
    try {call('draft',{spec:{...example,rules:readRules()}});} catch (_) {out.textContent=t('invalid');}
  };
  by('edit').onclick=() => { if(!view)return; try {call('edit-rules',{id:view.id,rules:readRules()});} catch (_) {out.textContent=t('invalid');} };
  by('id').addEventListener('input',() => {
    if(view && by('id').value.trim()!==view.id){stopWatch();view=null;dirty=false;by('why').hidden=true;by('output').hidden=true;update();}
  });
  by('status').onclick=() => {
    const id=by('id').value.trim();
    if(!/^[0-9a-f]{32}$/.test(id)){out.textContent=t('invalid');return;}
    view=null;update();call('status',{id});
  };
  for(const [id,action,field] of [['approve-source','source','sourceApproval'],['approve-destination','destination','destinationApproval'],['api','allow-auto-api','apiPermission']]) {
    by(id).onclick=() => {
      if(!view || dirty) return;
      const scope=targetLabel(view.plan?.source)+' → '+targetLabel(view.plan?.destination);
      if(!window.confirm(t('confirm')+'\n'+scope+'\n'+view[field]))return;
      call(action,{id:view.id,digest:view[field]});
    };
  }
  for(const id of ['preview','cancel']) by(id).onclick=() => {
    if(view && !by(id).disabled)call(id,{id:view.id});
  };
  by('monitor').addEventListener('change',()=>{if(!by('monitor').checked)stopWatch();update();});
  window.addEventListener('pagehide',()=>{stopWatch();by('monitor').checked=false;});
  by('run').onclick=()=>{
    if(!view||by('run').disabled)return;
    if(by('monitor').checked){
      stopWatch();monitoringStopped=false;
      watch={id:view.id,until:Math.min(Date.now()+900000,Date.parse(view.plan.expiresAt))};
    }
    call('run',{id:view.id},watch);
  };
  by('dry-run').onclick=() => {
    if(!view || dirty)return;
    const now=Date.now();
    const iso = n => new Date(n).toISOString();
    const rules=view.plan?.rules?.conditions||[];
    const event={
      source:view.plan.source, observedAt:iso(now-1000),
      state:rules.some(r=>r.kind==='source-stopped')?'stopped':rules.some(r=>r.kind==='source-failed')?'failed':'running',
      milestones:rules.filter(r=>r.kind==='milestone').map(r=>r.name),
      quota:rules.filter(r=>r.kind==='quota-crossing').map(r=>({window:r.window,previousBps:r.belowBps+1,currentBps:r.belowBps,
        previousAt:iso(now-3000),currentAt:iso(now-2000),previousReset:iso(now+600000),currentReset:iso(now+600000)})),
    };
    call('dry-run',{id:view.id,event});
  };
  by('render').onclick=() => { if(view)call('render',{id:view.id,format:by('format').value}); };
  window.addEventListener('orbitrun:language',()=>{ labels(); update(); });
  by('enable').checked=false;by('monitor').checked=false;
  labels();update();
  root.hidden=false;
})();
