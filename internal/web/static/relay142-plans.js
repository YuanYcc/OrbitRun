// SPDX-License-Identifier: AGPL-3.0-only
(() => {
  'use strict';
  const root = document.getElementById('relay142-provider-plans');
  if (!root) return;
  const el = id => document.getElementById('r142p-' + id);
  const base = document.querySelector('meta[name=base-path]').content + '/api/v1/relay142';
  const originText={'zh-CN':'来源任务 ID（可选，仅本地关联）','zh-TW':'來源任務 ID（選填，僅本機關聯）',ja:'元タスク ID（任意・ローカルのみ）',en:'Source task ID (optional, local only)'};
  const labels = {
    en: {
      title:'Provider handoff plans', scopeNotice:'Plan only. There is no supported live provider adapter; saving never authorizes or starts a handoff.',
      offlineNotice:'Use account labels, never passwords, tokens, API keys, URLs or file paths. Until a supported adapter is available, use reviewed manual handoff.',
      scope:'1. Review the exact plan', sourceProvider:'Source platform ID', destinationProvider:'Destination platform ID',
      sourceAccount:'Source account label', destinationAccount:'Destination account label', sourceModel:'Source exact versioned model ID', destinationModel:'Destination exact versioned model ID',
      sourceCap:'Source cap (USD; 0 means no extra charge)', destinationCap:'Destination cap (USD; 0 means no extra charge)',
      workspace:'Opaque workspace ID (not a path)', expiry:'Expiry (local time, within 24 hours)', goal:'Reviewed goal', steps:'Named steps, one per line: step-id | instruction',
      rules:'2. Set typed rules', rulesHint:'Leave all rules blank to keep them off. Quota rules require a crossing from above the remaining percentage, not merely already being below it.',
      match:'Match', all:'All selected rules', any:'Any selected rule', milestone:'Verified milestone ID', short:'Short window threshold (%)', weekly:'Weekly window threshold (%)',
      stopped:'Source stopped', failed:'Source failed', running:'Running', returned:'Returned',
      draft:'Save a new local plan', edit:'Save rule edits to this plan', savedID:'Saved plan ID', status:'Load status', saved:'3. Saved scope and limits', preview:'Check available evidence',
      dryTitle:'Try hypothetical evidence', dryHint:'These values are simulated, not provider readings. A hypothetical crossing uses two fresh values in the same reset window and cannot start anything.',
      dryState:'Hypothetical source state', dryMilestone:'Hypothetical verified milestone ID', beforeShort:'Short: previous remaining (%)', afterShort:'Short: current remaining (%)',
      beforeWeekly:'Weekly: previous remaining (%)', afterWeekly:'Weekly: current remaining (%)', dry:'Evaluate hypothetical rules',
      savedDone:'Plan saved on this device. No permission granted, nothing sent.', edited:'Rules saved. Any prior permissions are invalidated.',
      loaded:'Saved provider plan loaded.', bad:'Check required IDs, named steps, amounts, and expiry. Do not include credentials.',
      noPlan:'Load a valid provider plan ID first. Fixture plans cannot be opened here.', error:'Local request could not be completed.',
      actual:'Observed evidence only', hypothetical:'Hypothetical only; not permission', matched:'Rules would match', notMatched:'Rules do not match or evidence is unknown',
      blocked:'Execution blocked: no supported live provider adapter', phase:'Phase'
    },
    zh: {
      title:'真实服务商接力计划', scopeNotice:'仅编辑计划。目前没有受支持的真实服务商适配器；保存不会授权或启动接力。',
      offlineNotice:'账号填标签，不要填写密码、令牌、API 密钥、网址或文件路径。在支持执行前，请使用已审核的手动交接。',
      scope:'1. 核对精确计划', sourceProvider:'来源平台 ID', destinationProvider:'目标平台 ID',
      sourceAccount:'来源账号标签', destinationAccount:'目标账号标签', sourceModel:'来源精确版本模型 ID', destinationModel:'目标精确版本模型 ID',
      sourceCap:'来源费用上限（美元，0 表示不接受额外扣费）', destinationCap:'目标费用上限（美元，0 表示不接受额外扣费）',
      workspace:'工作区 ID（不填路径）', expiry:'失效时间（本地时间，24 小时内）', goal:'已审核目标', steps:'命名步骤，每行填写：步骤ID | 指令',
      rules:'2. 设置触发规则', rulesHint:'全部留空则规则关闭。额度须从阈值上方跌破或触及阈值，而非一开始就在下方。',
      match:'匹配', all:'已选规则全部满足', any:'任一已选规则满足', milestone:'已验证里程碑 ID', short:'短窗额度阈值（%）', weekly:'周窗额度阈值（%）',
      stopped:'来源已停止', failed:'来源已失败', running:'运行中', returned:'已返回',
      draft:'保存新的本地计划', edit:'保存此计划的规则改动', savedID:'已保存计划 ID', status:'读取状态', saved:'3. 已保存的范围与上限', preview:'查看可用证据',
      dryTitle:'试算假设证据', dryHint:'以下是模拟值，不是服务商额度读数。试算按同一重置窗口的两个新鲜值计算，不能启动任何模型。',
      dryState:'假设的来源状态', dryMilestone:'假设已验证的里程碑 ID', beforeShort:'短窗：前次剩余（%）', afterShort:'短窗：当前剩余（%）',
      beforeWeekly:'周窗：前次剩余（%）', afterWeekly:'周窗：当前剩余（%）', dry:'验证假设规则',
      savedDone:'计划已保存在此设备；没有授权，没有发送。', edited:'规则已保存，旧授权全部作废。',
      loaded:'已读取服务商计划。', bad:'请检查必填 ID、命名步骤、上限与失效时间。不要填写凭据。',
      noPlan:'请先读取有效的服务商计划 ID；本区不读取演示计划。', error:'本地操作未完成。',
      actual:'仅实际可用证据', hypothetical:'仅假设，不是授权', matched:'规则在此假设下满足', notMatched:'规则未满足或证据未知',
      blocked:'执行已阻止：没有受支持的真实服务商适配器', phase:'状态'
    },
    ja: {
      "title": "プロバイダー引き継ぎ計画",
      "scopeNotice": "計画のみ。実行に対応するプロバイダーはまだありません。保存しても許可・実行されません。",
      "offlineNotice": "認証情報・URL・パスは入力せず、確認済みの手動引き継ぎを使ってください。",
      "scope": "1. 計画の範囲を確認",
      "sourceProvider": "元のプラットフォーム ID",
      "destinationProvider": "宛先プラットフォーム ID",
      "sourceAccount": "元のアカウントラベル",
      "destinationAccount": "宛先アカウントラベル",
      "sourceModel": "元のモデル・バージョン ID",
      "destinationModel": "宛先モデル・バージョン ID",
      "sourceCap": "元の上限（USD、0 は追加課金なし）",
      "destinationCap": "宛先上限（USD、0 は追加課金なし）",
      "workspace": "作業領域 ID（パスではありません）",
      "expiry": "期限（現地時刻、24 時間以内）",
      "goal": "確認済みの目標",
      "steps": "1 行に 1 件：手順 ID | 指示",
      "rules": "2. 条件を設定",
      "rulesHint": "すべて空欄なら無効。残量がしきい値を上回る状態からその値以下に下がったときに一致します。",
      "match": "判定",
      "all": "選択した条件すべて",
      "any": "条件のいずれか",
      "milestone": "確認済みマイルストーン ID",
      "short": "短期枠のしきい値（%）",
      "weekly": "週枠のしきい値（%）",
      "stopped": "元が停止",
      "failed": "元が失敗",
      "running": "実行中",
      "returned": "応答済み",
      "draft": "新しい計画を端末に保存",
      "edit": "この計画の条件を保存",
      "savedID": "保存済み計画 ID",
      "status": "状態を読み込む",
      "saved": "3. 保存済みの範囲と上限",
      "preview": "観測済みの証拠を確認",
      "dryTitle": "仮の値で試す",
      "dryHint": "入力値は実測ではありません。同じリセット期間と仮定します。モデルは実行しません。",
      "dryState": "仮の元の状態",
      "dryMilestone": "仮の確認済みマイルストーン ID",
      "beforeShort": "短期：前回の残量（%）",
      "afterShort": "短期：現在の残量（%）",
      "beforeWeekly": "週：前回の残量（%）",
      "afterWeekly": "週：現在の残量（%）",
      "dry": "仮の条件を判定",
      "savedDone": "端末に保存しました。許可も送信もしていません。",
      "edited": "条件を保存しました。以前の許可は無効です。",
      "loaded": "保存済みの計画を読み込みました。",
      "bad": "ID、手順、金額、期限を確認してください。認証情報は入力しないでください。",
      "noPlan": "有効な計画 ID が必要です。デモ計画はここでは開けません。",
      "error": "操作を完了できませんでした。",
      "actual": "観測された証拠のみ",
      "hypothetical": "仮の判定で、実行許可ではありません",
      "matched": "仮の値では条件を満たします",
      "notMatched": "条件を満たさないか証拠が不明です",
      "blocked": "実行不可：対応するプロバイダーがありません",
      "phase": "状態"
    },
    ko: {
      "title": "공급자 인계 계획",
      "scopeNotice": "계획만 작성합니다. 실행을 지원하는 공급자가 없으며, 저장은 승인이나 실행이 아닙니다.",
      "offlineNotice": "인증 정보, URL, 경로는 입력하지 마세요. 그전에는 검토한 내용을 수동으로 인계하세요.",
      "scope": "1. 계획 범위 확인",
      "sourceProvider": "출발 플랫폼 ID",
      "destinationProvider": "대상 플랫폼 ID",
      "sourceAccount": "출발 계정 표기",
      "destinationAccount": "대상 계정 표기",
      "sourceModel": "출발 모델 버전 ID",
      "destinationModel": "대상 모델 버전 ID",
      "sourceCap": "출발 상한(USD, 0은 추가 비용 없음)",
      "destinationCap": "대상 상한(USD, 0은 추가 비용 없음)",
      "workspace": "작업 공간 ID(경로 아님)",
      "expiry": "만료(현지 시각, 24시간 이내)",
      "goal": "검토한 목표",
      "steps": "한 줄에 하나씩: 단계 ID | 지시",
      "rules": "2. 조건 설정",
      "rulesHint": "모두 비어 있으면 꺼집니다. 잔량이 임계값 위에서 그 값 이하로 떨어지면 조건이 충족됩니다.",
      "match": "조건 조합",
      "all": "선택한 조건 모두",
      "any": "조건 중 하나 이상",
      "milestone": "확인된 마일스톤 ID",
      "short": "단기 잔량 임계값(%)",
      "weekly": "주간 잔량 임계값(%)",
      "stopped": "출발 작업 중지",
      "failed": "출발 작업 실패",
      "running": "실행 중",
      "returned": "응답 완료",
      "draft": "새 계획을 기기에 저장",
      "edit": "이 계획의 조건 변경 저장",
      "savedID": "저장된 계획 ID",
      "status": "상태 불러오기",
      "saved": "3. 저장된 범위와 상한",
      "preview": "관측된 근거 확인",
      "dryTitle": "가상의 값으로 시험",
      "dryHint": "입력값은 실제 읽은 데이터가 아닙니다. 같은 초기화 구간으로 가정하며 모델을 실행하지 않습니다.",
      "dryState": "가상의 출발 상태",
      "dryMilestone": "가상으로 확인된 마일스톤 ID",
      "beforeShort": "단기: 이전 잔량(%)",
      "afterShort": "단기: 현재 잔량(%)",
      "beforeWeekly": "주간: 이전 잔량(%)",
      "afterWeekly": "주간: 현재 잔량(%)",
      "dry": "가상 조건 평가",
      "savedDone": "기기에 저장했습니다. 승인하거나 전송하지 않았습니다.",
      "edited": "조건을 저장했습니다. 이전 승인은 무효입니다.",
      "loaded": "저장된 계획을 불러왔습니다.",
      "bad": "ID, 단계, 금액, 만료를 확인하세요. 인증 정보는 입력하지 마세요.",
      "noPlan": "유효한 계획 ID가 필요합니다. 데모 계획은 여기에서 열 수 없습니다.",
      "error": "작업을 완료하지 못했습니다.",
      "actual": "실제로 관측된 근거만 표시",
      "hypothetical": "가상 결과이며 실행 승인 아님",
      "matched": "가상 조건이 충족됩니다",
      "notMatched": "조건을 충족하지 않거나 근거가 불명확합니다",
      "blocked": "실행 차단: 지원되는 공급자가 없습니다",
      "phase": "상태"
    }
  };
  const whyZH = {
    rules_off:'所有规则关闭',not_observed:'未观察到该条件',exact_source_not_observed:'未观察到该来源账号和模型',
    stale_or_missing_observation:'当前没有新鲜的来源读数',unrecognized_source_state:'无法确认来源状态',
    verified_milestone:'已验证里程碑',verified_source_state:'已验证来源状态',missing_or_ambiguous_window:'窗口缺失或结果不唯一',
    stale_or_different_window:'读数已过期或不在同一重置窗口',crossed_from_above:'额度从阈值上方降至阈值或以下',
    no_threshold_crossing:'额度未从阈值上方降至阈值',unknown_blocks_execution:'证据未知，不能执行',
    trigger_matched_not_permission:'规则匹配，但匹配不代表授权',conditions_not_matched:'规则未匹配',
    yes:'满足',no:'不满足',unknown:'未知',pending:'待处理','quota-crossing':'额度跨阈值',
    milestone:'里程碑','source-stopped':'来源已停止','source-failed':'来源已失败'
  };
  const whyJA = {
  "rules_off": "条件無効",
  "not_observed": "未観測",
  "exact_source_not_observed": "指定のアカウント・モデルが未確認",
  "stale_or_missing_observation": "観測結果がないか古い",
  "unrecognized_source_state": "元の状態が不明",
  "verified_milestone": "確認済みマイルストーン",
  "verified_source_state": "確認済みの元の状態",
  "missing_or_ambiguous_window": "期間データがないか不明確",
  "stale_or_different_window": "値が古いかリセット期間が異なる",
  "crossed_from_above": "残量がしきい値を上から通過",
  "no_threshold_crossing": "しきい値を通過していない",
  "unknown_blocks_execution": "証拠不明のため実行不可",
  "trigger_matched_not_permission": "条件一致、実行許可ではない",
  "conditions_not_matched": "条件を満たしていない",
  "yes": "成立",
  "no": "不成立",
  "unknown": "不明",
  "pending": "未処理",
  "quota-crossing": "残量のしきい値",
  "milestone": "マイルストーン",
  "source-stopped": "元が停止",
  "source-failed": "元が失敗"
};
  const whyKO = {
  "rules_off": "조건 꺼짐",
  "not_observed": "관측되지 않음",
  "exact_source_not_observed": "계정과 모델 미확인",
  "stale_or_missing_observation": "관측값이 없거나 오래됨",
  "unrecognized_source_state": "출발 상태를 확인할 수 없음",
  "verified_milestone": "확인된 마일스톤",
  "verified_source_state": "확인된 출발 상태",
  "missing_or_ambiguous_window": "할당 구간이 없거나 불명확함",
  "stale_or_different_window": "값이 오래되었거나 초기화 구간이 다름",
  "crossed_from_above": "잔량이 임계값 위에서 이하로 내려감",
  "no_threshold_crossing": "잔량이 임계값을 지나지 않음",
  "unknown_blocks_execution": "근거 불명으로 실행 차단",
  "trigger_matched_not_permission": "조건 충족, 실행 승인 아님",
  "conditions_not_matched": "조건 미충족",
  "yes": "충족",
  "no": "미충족",
  "unknown": "알 수 없음",
  "pending": "대기",
  "quota-crossing": "잔량 임계값",
  "milestone": "마일스톤",
  "source-stopped": "출발 작업 중지",
  "source-failed": "출발 작업 실패"
};
  const language = () => (document.documentElement.lang || 'en').slice(0,2);
  const reason = code => {
    const local = {zh:whyZH,ja:whyJA,ko:whyKO}[language()]?.[code];
    return local ? local+' ['+code+']' : code;
  };
  const words = () => labels[language()] || labels.en;
  const t = key => words()[key] || labels.en[key];
  const receiptLabels = {
    en: ['Check original DSH receipt', 'One original acceptance verified', 'No original DSH acceptance verified', 'DSH package', 'Installed', 'Not found', 'Unverified', 'Unavailable'],
    zh: ['核对 DSH 原始回执', '已核对到一次原始接收', '未核对到有效的 DSH 原始接收', 'DSH 安装包', '已检测到', '未找到', '未核实', '无法检测'],
    ja: ['元の DSH 受領を確認', '元の受領を一件確認', '元の DSH 受領は未確認', 'DSH パッケージ', 'インストール済み', '未検出', '未検証', '確認不可'],
    ko: ['원래 DSH 수락 확인', '원래 수락 1건 확인', '원래 DSH 수락 미확인', 'DSH 패키지', '설치 확인', '찾을 수 없음', '미검증', '확인 불가'],
  };
  function receiptText(n){return (receiptLabels[language()]||receiptLabels.en)[n];}
  let saved = null, actual = null, hypothetical = null, bReceipt = null, busy = false, notice = [], statusStamp = 0;
  const slug = /^[a-z0-9][a-z0-9_.:-]{0,63}$/i;
  const shaId = /^[a-f0-9]{32}$/;
  const secret = /(?:-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-[\w-]{16,}|gh[pousr]_[\w]{16,}|github_pat_[\w]{16,})|(?:authorization|bearer|api[_ -]?key|(?:access|refresh)[_ -]?token|password|cookie)\s*(?:[:=]\s*|\s+)[\w+/=-]{12,})/i;
  const val = id => el(id).value.trim();
  function reject() { throw new Error('bad'); }
  function idText(s) { if (!slug.test(s) || secret.test(s)) reject(); return s; }
  function exact(s) {
    const value = idText(s);
    if (!/[0-9]/.test(value) || /(^|[-_.:])(auto|automatic|latest|default|any|inherit)([-_.:]|$)/i.test(value)) reject();
    return value;
  }
  function decimal(id, places, max, min=0) {
    const s=val(id);
    if (!s || !new RegExp('^\\d+(?:\\.\\d{1,'+places+'})?$').test(s)) reject();
    const [whole,fraction='']=s.split('.');
    const n=Number(whole)*10**places+Number(fraction.padEnd(places,'0'));
    if (!Number.isSafeInteger(n) || n<min || n>max) reject();
    return n;
  }
  function typedRules() {
    const conditions=[];
    for (const name of ['short','weekly']) {
      if (val(name)) conditions.push({kind:'quota-crossing',window:name,belowBps:decimal(name,2,9999)});
    }
    if (val('milestone')) conditions.push({kind:'milestone',name:idText(val('milestone'))});
    if (el('stopped').checked) conditions.push({kind:'source-stopped'});
    if (el('failed').checked) conditions.push({kind:'source-failed'});
    return {match:val('match'),conditions};
  }
  function spec() {
    const target=role=>({platform:idText(val(role+'-platform')),account:idText(val(role+'-account')),model:exact(val(role+'-model'))});
    const source=target('from'),destination=target('to'),expires=new Date(val('expiry')),now=Date.now(),goal=val('goal');
    if (source.platform.toLowerCase()===destination.platform.toLowerCase()||!goal||secret.test(goal)||!(expires.getTime()>now)||expires.getTime()-now>86400000)reject();
    const steps=val('steps').split(/\r?\n/).map(line=>line.trim()).filter(Boolean).map(line=>{
      const idx=line.indexOf('|');if(idx<1)reject();
      const text=line.slice(idx+1).trim();
      if(!text||text.length>512||secret.test(text))reject();
      return {id:idText(line.slice(0,idx).trim()),text};
    });
    if(!steps.length||steps.length>32||new Set(steps.map(s=>s.id)).size!==steps.length)reject();
    const sourceTaskId=val('origin-task');if(sourceTaskId&&!shaId.test(sourceTaskId))reject();
    return {mode:'provider',source,destination,goal,steps,...(sourceTaskId?{sourceTaskId}:{}),workspace:idText(val('workspace')),rules:typedRules(),
      sourceLimitMicros:decimal('from-cap',6,100000000),destinationLimitMicros:decimal('to-cap',6,100000000),expiresAt:expires.toISOString()};
  }
  function dryFacts() {
    const end=Date.now()-2000, prior=end-1000, iso=n=>new Date(n).toISOString();
    const data={source:saved.plan.source,observedAt:iso(end),state:val('dry-state'),milestones:[],quota:[]};
    if(val('dry-milestone'))data.milestones.push(idText(val('dry-milestone')));
    for (const window of ['short','weekly']) {
      if(!val(window+'-prev')&&!val(window+'-now'))continue;
      const reset=iso(end+(window==='short'?3600000:86400000));
      data.quota.push({window,previousBps:decimal(window+'-prev',2,10000),currentBps:decimal(window+'-now',2,10000),
        previousAt:iso(prior),currentAt:iso(end),previousReset:reset,currentReset:reset});
    }
    return data;
  }
  function planView(v) {
    if (!v || v.mode!=='provider' || v.plan?.mode!=='provider') throw new Error('noPlan');
    return v;
  }
  function reload(v) {
    saved=planView(v);actual=hypothetical=bReceipt=null;
    const s=v.plan;
    for(const [role,target] of [['from',s.source],['to',s.destination]]) {
      for(const k of ['platform','account','model'])el(role+'-'+k).value=target[k];
      el(role+'-cap').value=s[role==='from'?'sourceLimitMicros':'destinationLimitMicros']/1000000;
    }
    const expires=new Date(s.expiresAt);expires.setMinutes(expires.getMinutes()-expires.getTimezoneOffset());
    el('expiry').value=expires.toISOString().slice(0,16);
    el('id').value=v.id;el('origin-task').value=s.sourceTaskId||'';el('workspace').value=s.workspace;el('goal').value=s.goal;
    el('steps').value=s.steps.map(x=>x.id+' | '+x.text).join('\n');
    el('match').value=s.rules.match||'all';
    for (const k of ['short','weekly','milestone']) el(k).value='';
    el('stopped').checked=el('failed').checked=false;
    for (const r of s.rules.conditions||[]) {
      if(r.kind==='quota-crossing')el(r.window).value=(r.belowBps??0)/100;
      if(r.kind==='milestone')el('milestone').value=r.name;
      if(r.kind==='source-stopped')el('stopped').checked=true;
      if(r.kind==='source-failed')el('failed').checked=true;
    }
  }
  function statusMessage(k,detail=''){notice=[k,detail];render();}
  function printPreview(target,result,mode) {
    target.hidden=!result;
    if (!result){target.textContent='';return;}
    const rows=(result.conditions||[]).map(x=>{const c=x.condition;return [reason(c.kind),c.window,c.name,c.kind==='quota-crossing'?(c.belowBps??0)/100+'%':''].filter(Boolean).join(' / ')+': '+reason(x.outcome)+' · '+reason(x.reason);});
    target.textContent=[t(mode),t(result.matched?'matched':'notMatched'),reason(result.reason),...rows].join('\n');
  }
  function render() {
    root.querySelectorAll('[data-r142p]').forEach(n=>{n.textContent=n.dataset.r142p==='originTask'?(originText[document.documentElement.lang]||originText.en):t(n.dataset.r142p);});
    const canSee=saved?.id===val('id');
    const canCheck=canSee&&saved?.plan?.source?.platform==='codex'&&saved?.plan?.destination?.platform==='deepseek-harness';
    el('b3').hidden=!canCheck;
    el('b3-check').textContent=receiptText(0);
    el('b3-check').disabled=busy||!canCheck;
    const rs=el('b3-result');
    rs.hidden=!canCheck||!bReceipt;
    if (rs.hidden) rs.textContent='';
    else {
      const {receipt,install}=bReceipt;
      const code=/^[a-z0-9_]{1,96}$/.test(receipt.reason)?receipt.reason:'';
      const state=({detected:4,absent:5,unverified:6,unavailable:7})[install?.state]||7;
      const ver=state===4&&/^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9a-zA-Z.+-]{1,40})?$/.test(install?.version)?' '+install.version:'';
      rs.textContent=[receiptText(receipt.oneNativeAcceptance?1:2)+(code?' ['+code+']':''),receiptText(3)+': '+receiptText(state)+ver].join('\n');
    }
    for(const k of ['edit','preview','dry'])el(k).disabled=busy||!canSee;
    el('status').disabled=busy;el('draft').disabled=busy;
    el('saved').hidden=!canSee;
    el('message').textContent=notice.length?t(notice[0])+(notice[1]?' · '+notice[1]:''):'';
    if(!canSee){el('view').textContent='';printPreview(el('actual'),null,'actual');printPreview(el('hypothetical'),null,'hypothetical');return;}
    const p=saved.plan, label=x=>x.platform+' / '+x.account+' / '+x.model;
    el('view').textContent=[label(p.source)+' → '+label(p.destination),
      (p.sourceTaskId? (originText[document.documentElement.lang]||originText.en)+': '+p.sourceTaskId : ''),t('workspace')+': '+p.workspace,t('phase')+': '+reason(saved.phase),
      t('sourceCap')+': $'+p.sourceLimitMicros/1000000,t('destinationCap')+': $'+p.destinationLimitMicros/1000000,
      t('expiry')+': '+new Date(p.expiresAt).toLocaleString(),t('blocked')].join('\n');
    printPreview(el('actual'),actual,'actual');printPreview(el('hypothetical'),hypothetical,'hypothetical');
  }
  async function api(payload) {
    const r=await fetch(base,{method:'POST',credentials:'same-origin',cache:'no-store',
      headers:{'Content-Type':'application/json','X-Requested-With':'soundingline','X-OrbitRun-Relay':'1'},body:JSON.stringify(payload)});
    const data=await r.json();
    if(payload.action==='b-receipt-check'&&(r.ok||r.status===409)&&
       data.bReceipt?.maySend===false&&data.bReceipt?.taskPassed===false&&
       typeof data.bReceipt.oneNativeAcceptance==='boolean'&&(!data.bReceipt.oneNativeAcceptance||r.ok))return data;
    if(!r.ok)throw Object.assign(new Error('error'),{detail:typeof data.error==='string'?data.error:''});
    return data;
  }
  async function action(kind) {
    if(busy)return;
    const id=val('id'),stamp=++statusStamp;
    busy=true;notice=[];render();
    try{
      let payload={action:kind};
      if(kind==='draft')payload.spec=spec();
      else{
        if(!shaId.test(id)||(kind!=='status'&&saved?.id!==id))throw new Error('noPlan');
        payload.id=id;
        if(kind==='edit-rules')payload.rules=typedRules();
        if(kind==='dry-run')payload.event=dryFacts();
      }
      const result=await api(payload);
      if(stamp!==statusStamp)return;
      if(kind==='b-receipt-check'){
        if(result.bReceipt?.maySend!==false||result.bReceipt?.taskPassed!==false||
           typeof result.bReceipt.oneNativeAcceptance!=='boolean')throw new Error('error');
        bReceipt={receipt:result.bReceipt,install:result.dshInstall};
      }else if(kind==='preview'||kind==='dry-run'){
        if(!result.preview || Boolean(result.preview.hypothetical)!==(kind==='dry-run'))throw new Error('error');
        if(kind==='preview')actual=result.preview;else hypothetical=result.preview;
      }else {reload(result.view);statusMessage({draft:'savedDone',status:'loaded','edit-rules':'edited'}[kind]);}
    }catch(e){if(stamp===statusStamp)statusMessage(['bad','noPlan','error'].includes(e.message)?e.message:'error',e.detail);}
    finally{busy=false;render();}
  }
  for(const [k,actionName] of [['draft','draft'],['edit','edit-rules'],['status','status'],['preview','preview'],['dry','dry-run'],['b3-check','b-receipt-check']])el(k).onclick=()=>action(actionName);
  el('id').addEventListener('input',()=>{statusStamp++;notice=[];bReceipt=null;render();});
  const sourceTaskID=new URLSearchParams(location.search).get('relay_source_task');
  if(sourceTaskID&&shaId.test(sourceTaskID)){
    el('origin-task').value=sourceTaskID;
    root.querySelector('details').open=true;
    const endpoint=document.querySelector('meta[name=base-path]').content+'/api/v1/dispatch?id='+encodeURIComponent(sourceTaskID);
    fetch(endpoint,{method:'GET',credentials:'same-origin',cache:'no-store'}).then(r=>r.ok?r.json():null).then(result=>{
      if(!result?.task?.choice||saved||el('origin-task').value!==sourceTaskID)return;
      const c=result.task.choice;
      for(const k of ['platform','account','model'])if(!el('from-'+k).value)el('from-'+k).value=c[k];
      if(!el('workspace').value)el('workspace').value=c.workspace;
    }).catch(()=>{});
  }
  window.addEventListener('orbitrun:language',render);
  render();
})();
