// SPDX-License-Identifier: AGPL-3.0-only
// A disposable loopback dashboard, with only the quota response replaced.
// Never reads a real account. Pass the test login password on standard input.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const base = process.env.ORBITRUN_TEST_URL;
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
assert.equal(process.env.ORBITRUN_DISPOSABLE_TEST, '1');

const stamp = minutes => new Date(Date.now() + minutes * 60000).toISOString();
const reading = (remaining, minutes, recent = true) => ({
  state: 'known', remaining_percent: remaining, fresh: recent,
  observed_at: stamp(recent ? -2 : -60), resets_at: stamp(minutes),
});
const na = {state: 'not_applicable'};
const rows = [
  {id: 'claude-code', provider: 'anthropic', name: 'Claude Code', windows: {
    five_hour: reading(84, 42), seven_day: reading(61, 800),
  }},
  {id: 'codex', provider: 'codex', name: 'Codex CLI', windows: {
    five_hour: reading(9, 120), seven_day: reading(25, 2600),
  }},
  {id: 'gemini', provider: 'gemini', name: 'Gemini CLI', windows: {
    five_hour: reading(48, 180), seven_day: reading(90, 6100),
  }},
  {id: 'antigravity', provider: 'antigravity', name: 'Antigravity', windows: {
    five_hour: reading(0, 230), seven_day: reading(12, 5200),
  }},
  {id: 'kimi', provider: 'kimi', name: 'Kimi Code', status: 'history', windows: {
    five_hour: reading(96, 1, false),
  }},
  {id: 'cursor', provider: 'cursor', name: 'Cursor', status: 'unavailable',
    windows: {five_hour: reading(100, 2)}},
  {id: 'copilot', provider: 'copilot', name: 'GitHub Copilot', status: 'not_detected'},
  {id: 'grok', provider: 'grok', name: 'Grok CLI', status: 'not_detected'},
  {id: 'minimax', provider: 'minimax', name: 'MiniMax', status: 'not_detected'},
  {id: 'deepseek-harness', provider: 'deepseek-harness', name: 'DeepSeek Harness',
    status: 'no_sample', windows: {five_hour: na, seven_day: na}},
].map(row => ({status: 'live', age_seconds: 120, seconds_remaining: 2500, ...row}));

(async () => {
  const browser = await chromium.launch({executablePath: process.env.CHROMIUM_BIN});
  const page = await browser.newPage({
    viewport: {width: 1360, height: 930}, locale: 'zh-CN', timezoneId: 'Asia/Shanghai',
    colorScheme: 'light', serviceWorkers: 'block',
  });
  const errors = [];
  const el = selector => page.locator(selector);
  const bucket = key => el('[data-bucket="' + key + '"]');
  const visible = () => el('.agent-row:visible [data-agent-id]').evaluateAll(
    identities => identities.map(identity => identity.dataset.agentId));
  const scheduled = el('#reset-events button');
  const shots = process.env.ORBITRUN_SCREENSHOTS;
  const shot = async name => {
    if (shots) await page.screenshot({path: shots + '/' + name + '.png', animations: 'disabled'});
  };
  page.on('pageerror', error => errors.push(error.message));
  page.setDefaultTimeout(12000);
  let fail = false;
  try {
    await page.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.origin !== base) return route.abort();
      if (url.pathname === '/api/v1/agents') {
        return fail ? route.fulfill({status: 503, json: {}})
          : route.fulfill({json: {agents: rows}});
      }
      return route.continue();
    });
    await page.goto(base);
    await page.fill('#username', process.env.ORBITRUN_TEST_USER || 'runner');
    await page.fill('#password', fs.readFileSync(0, 'utf8').trim());
    await page.click('button[type=submit]');
    await scheduled.first().waitFor();
    assert.equal(await el('#planner-heading').innerText(), '按额度筛选');
    assert.deepEqual(await el('.planner-statuses b').allTextContents(), ['2','2','5','1']);
    assert.equal(await scheduled.count(), 5);
    assert.equal(await scheduled.first().getAttribute('data-event'), 'claude-code/five_hour');
    assert.match(await el('#reset-count').innerText(), /Asia\/Shanghai/);
    assert.equal(await el('.agent-meter').count(), 8);
    await shot('reset-planner');

    const compare = el('#quota-compare');
    const opener = el('#quota-compare-open');
    const pickers = compare.locator('select');
    const checks = compare.locator('input[type=checkbox]');
    const exportSelection = el('#quota-compare-export');
    const ids = () => pickers.evaluateAll(list => list.map(item => item.value));
    await opener.focus();
    await page.keyboard.press('Enter');
    assert(await compare.isVisible());
    assert.deepEqual(await ids(), ['claude-code', 'codex']);
    assert.equal(await compare.locator('select:focus').count(), 1);
    assert.equal(await checks.count(), 4);
    assert(await exportSelection.isDisabled());
    await el('#quota-compare-count').click();
    assert.deepEqual(await ids(), ['claude-code', 'codex', 'gemini']);
    assert.equal(await compare.locator('[data-status=below]').count(), 1);
    await checks.nth(1).check();
    await checks.nth(2).check();
    await shot('quota-comparison');
    const subsetDownload = page.waitForEvent('download');
    await exportSelection.click();
    const subset = fs.readFileSync(await (await subsetDownload).path(), 'utf8');
    assert.equal(subset.match(/BEGIN:VEVENT/g).length, 2);
    assert.match(subset, /Claude Code/);
    assert.match(subset, /Codex CLI/);
    assert.doesNotMatch(subset, /%|Gemini|Antigravity|Kimi|Cursor/);
    await pickers.first().selectOption('kimi');
    assert.equal(await compare.locator('[data-status=stale]').count(), 1);
    assert.equal(await compare.locator('[data-status=missing]').count(), 1);
    assert.equal(await compare.locator('input:checked').count(), 1);
    await pickers.nth(1).selectOption('cursor');
    assert(await exportSelection.isDisabled());
    assert.equal(await compare.locator('[data-status=unavailable]').count(), 2);
    await pickers.nth(2).selectOption('deepseek-harness');
    assert.equal(await compare.locator('[data-status=na]').count(), 2);
    assert.equal(await checks.count(), 0);
    await page.keyboard.press('Escape');
    assert(await compare.isHidden());
    assert.equal(await el('#quota-compare-open:focus').count(), 1);
    assert.equal(await el('#reset-events button:visible').count(), 3);
    await el('#reset-expand').click();
    assert.equal(await el('#reset-events button:visible').count(), 5);
    await el('#reset-expand').click();
    await scheduled.nth(1).click();
    assert.equal(await el('.agent-row:focus [data-agent-id]').getAttribute('data-agent-id'), 'codex');

    await bucket('enough').click();
    await el('#agent-search').fill('anthropic');
    await el('[data-agent-continue="claude-code"]').click();
    await el('#handoff-target').waitFor();
    assert.equal(await el('#handoff-target').inputValue(), 'Claude Code');
    await el('[data-orbit-page="agents"]').click();
    assert.deepEqual(await visible(), ['claude-code']);
    await bucket('all').click();
    await bucket('below').click();
    assert.deepEqual(await visible(), ['codex', 'antigravity']);
    assert.equal(await el('[data-agent-move]:visible').count(), 0);
    await opener.click();
    assert.deepEqual(await ids(), ['codex', 'antigravity']);
    assert.equal(await compare.locator('[data-status=empty]').count(), 1);
    await el('#quota-compare-close').click();
    await el('#agent-search').fill('CODEX');
    assert.deepEqual(await visible(), ['codex']);
    await el('#reset-horizon').selectOption('168');
    assert.equal(await scheduled.count(), 2);
    const downloaded = page.waitForEvent('download');
    await el('#reset-download').click();
    const calendar = await downloaded;
    assert.equal(calendar.suggestedFilename(), 'OrbitRun-resets.ics');
    const content = fs.readFileSync(await calendar.path(), 'utf8');
    assert.equal(content.match(/BEGIN:VEVENT/g).length, 2);
    assert.match(content, /Codex CLI/);
    assert.doesNotMatch(content, /%|Claude|Gemini|Antigravity|Kimi|Cursor/);

    await el('#agent-min-remaining').fill('5');
    assert.deepEqual(await visible(), []);
    assert(await el('#reset-download').isDisabled());
    assert(await el('#reset-empty').isVisible());
    await el('#agent-results button').click();
    assert.deepEqual(await visible(), rows.map(row => row.id));
    assert(await el('[data-agent-move]').first().isVisible());
    await el('#agent-min-remaining').fill('101');
    assert(await el('#agent-compare-summary').isVisible());
    await opener.click();
    assert.equal(await compare.locator('[data-status=unchecked]').count(), 4);
    await el('#quota-compare-close').click();
    await el('#agent-min-remaining').fill('20');
    await bucket('unknown').click();
    assert.deepEqual(await visible(), ['kimi', 'cursor', 'copilot', 'grok', 'minimax']);
    assert.equal(await scheduled.count(), 0);
    await bucket('all').click();
    await el('#reset-horizon').selectOption('6');
    assert.equal(await scheduled.count(), 4);

    for (const lang of ['zh-CN', 'zh-TW', 'ja', 'en']) {
      await el('.app-header .lang-switch').selectOption(lang);
      await page.waitForFunction(lang => document.documentElement.lang === lang, lang);
      const labels = require('../../internal/web/static/i18n/' + lang + '.json');
      assert.equal(await el('#reset-heading').innerText(), labels['planner.title']);
      assert.doesNotMatch(await el('#agent-monitor').innerText(), /planner\./);
      assert.doesNotMatch(await el('#agent-search').getAttribute('placeholder'), /planner\./);
      await opener.click();
      assert.equal(await el('#quota-compare-title').innerText(), labels['planner.compare']);
      assert.doesNotMatch(await compare.innerText(), /planner\.|\{\w+\}/);
      await el('#quota-compare-count').click();
      await el('#quota-compare-all').click();
      assert.equal(await compare.locator('input:checked').count(), 6);
      for (const width of [320, 390, 768, 810, 1145, 1280]) {
        await page.setViewportSize({width, height: 900});
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1),
          'Page overflow ' + lang + ' at ' + width);
        assert(await compare.evaluate(dialog => [dialog, ...dialog.querySelectorAll(
          '.comparison-body, .comparison-row, .comparison-window, .comparison-actions'
        )].every(node => node.scrollWidth <= node.clientWidth + 1)),
          'Comparison overflow ' + lang + ' at ' + width);
        if (width === 390 && lang === 'zh-CN') await shot('quota-comparison-mobile');
      }
      await page.keyboard.press('Escape');
      if (lang === 'zh-CN') {
        await page.setViewportSize({width: 390, height: 900});
        await shot('reset-planner-mobile');
        await page.setViewportSize({width: 1280, height: 900});
      }
    }
    await el('#theme-toggle').click();
    await shot('reset-planner-dark');
    await opener.click();
    await shot('quota-comparison-dark');
    await page.keyboard.press('Escape');
    fail = true;
    await page.reload();
    await el('#agent-compare-summary').filter({hasText: /service failed/i}).waitFor();
    assert(await el('#reset-planner').isHidden());
    assert.equal(await scheduled.count(), 0);
    assert.deepEqual(errors, []);
    console.log('PASS agent status, thresholds, search, row focus, local ICS, four locales, widths and failed reads');
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
