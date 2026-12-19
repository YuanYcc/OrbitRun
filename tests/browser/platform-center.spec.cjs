// SPDX-License-Identifier: AGPL-3.0-only
// Use a fresh, disposable server. Changes platform preferences.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const fs = require('node:fs'),
  assert = require('node:assert/strict');
const base = process.env.ORBITRUN_TEST_URL,
  dir = process.env.ORBITRUN_SCREENSHOTS;
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
assert.equal(process.env.ORBITRUN_DISPOSABLE_TEST, '1');
(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_BIN,
    args: ['--disable-background-networking', '--disable-component-update'],
  });
  const page = await browser.newPage({
    viewport: { width: 1240, height: 860 },
    locale: 'zh-CN',
  });
  try {
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    page.setDefaultTimeout(12000);
    await page.route('**/*', (route) =>
      new URL(route.request().url()).origin === base
        ? route.continue()
        : route.abort(),
    );
    await page.goto(base);
    await page.fill('#username', process.env.ORBITRUN_TEST_USER || 'runner');
    await page.fill('#password', fs.readFileSync(0, 'utf8').trim());
    await page.click('button[type=submit]');
    const menu = (k) =>
        page.locator('[data-platform-menu="' + k + '"]').first(),
      dialog = page.locator('#platform-dialog');
    await menu('codex').waitFor();
    console.log('initial', await page.locator('#platform-center').innerText());
    const btn = (k) =>
      dialog.getByRole('button', { name: k, exact: true }).click();
    const open = async (k) => {
      await menu(k).click();
      await dialog.waitFor();
    };
    const action = async (k, a) => {
      await open(k);
      await btn(a);
      await dialog.waitFor({ state: 'hidden' });
    };
    await page.locator('.platform-toolbar button').first().click();
    await dialog.waitFor();
    await dialog.locator('.platform-options input').evaluateAll((nodes) =>
      nodes.forEach((n) => {
        if (n.checked !== ['codex', 'anthropic', 'gemini'].includes(n.value))
          n.click();
      }),
    );
    if (dir) await page.screenshot({ path: dir + '/select.png' });
    await dialog.locator('.platform-primary').click();
    await dialog.waitFor({ state: 'hidden' });
    assert.equal(await page.locator('.agent-row').count(), 3);
    await action('codex', '置顶');
    await action('codex', '最小化');
    await action('gemini', '暂停采集');
    await page.reload();
    await menu('codex').waitFor();
    assert.equal(
      await page
        .locator('#agent-list [data-agent-id]')
        .first()
        .getAttribute('data-agent-id'),
      'codex',
    );
    assert.equal(await page.locator('.platform-compact').count(), 1);
    if (dir) await page.screenshot({ path: dir + '/main.png' });
    await action('anthropic', '隐藏');
    assert.equal(await page.locator('.agent-row').count(), 2);
    await open('gemini');
    await btn('移入回收站');
    await btn('移入回收站');
    await dialog.waitFor({ state: 'hidden' });
    assert.equal(await page.locator('.agent-row').count(), 1);
    await page.reload();
    await menu('codex').waitFor();
    await page.setViewportSize({ width: 390, height: 800 });
    await page.locator('.platform-toolbar button').last().click();
    await dialog.waitFor();
    if (dir) await page.screenshot({ path: dir + '/bin.png' });
    await dialog.locator('[aria-label="恢复 Gemini CLI"]').click();
    await dialog
      .locator('[aria-label="恢复 Gemini CLI"]')
      .waitFor({ state: 'hidden' });
    await page.keyboard.press('Escape');
    await menu('gemini').waitFor();
    await page.getByText('采集已暂停', { exact: true }).first().waitFor();
    await page.getByRole('button', { name: '平台管理', exact: true }).click();
    await dialog.locator('.platform-tabs button').nth(1).click();
    await dialog.locator('input[type=search]').fill('Claude');
    await dialog.locator('[aria-label="管理 Claude Code"]').click();
    await btn('重新显示');
    await dialog.locator('.platform-tabs').waitFor();
    await page.keyboard.press('Escape');
    await menu('anthropic').waitFor();
    await page.setViewportSize({ width: 360, height: 740 });
    if (dir) await page.screenshot({ path: dir + '/mobile.png' });
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    await action('codex', '展开');
    await action('codex', '取消置顶');
    await action('gemini', '允许采集');
    for (const key of ['anthropic', 'codex', 'gemini'])
      await action(key, '隐藏');
    await page
      .getByText('没有显示中的工具。', { exact: false })
      .first()
      .waitFor();
    await page.locator('.platform-toolbar button').first().click();
    await btn('全选');
    await dialog.locator('.platform-primary').click();
    await dialog.waitFor({ state: 'hidden' });
    assert.equal(await page.locator('.agent-row').count(), 10);
    assert.deepEqual(errors, []);
    console.log('PASS real dashboard');
  } finally {
    if (dir) await page.screenshot({ path: dir + '/end.png' }).catch(() => {});
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
