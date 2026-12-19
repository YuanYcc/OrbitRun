// SPDX-License-Identifier: AGPL-3.0-only
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

async function main() {
  const base = process.env.ORBITRUN_TEST_URL;
  assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_BIN,
    args: ['--disable-background-networking', '--disable-component-update',
      '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1'],
  });
  try {
    const context = await browser.newContext({
      locale: 'zh-CN', viewport: { width: 1140, height: 860 }, serviceWorkers: 'block',
    });
    const session = JSON.parse(fs.readFileSync(0, 'utf8'));
    await context.addCookies([{ ...session, url: base, httpOnly: true, sameSite: 'Strict' }]);
    let updates = 0, external = 0, leaked = false, loseResponse = false;
    const page = await context.newPage();
    const toggle = page.locator('#emimap-toggle');
    const panel = page.locator('#emimap-link');
    page.setDefaultTimeout(20000);
    await context.route('**/*', async route => {
      const request = route.request();
      const url = new URL(request.url());
      if (url.origin !== base || url.pathname.startsWith('/_orbitrun/emimap/')) {
        external++;
        return route.abort();
      }
      if (url.pathname === '/api/v1/ui-emimap' && request.method() === 'PUT') {
        updates++;
        if (loseResponse) {
          loseResponse = false;
          const response = await route.fetch();
          assert.equal(response.status(), 200);
          return route.abort('failed');
        }
      }
      return route.continue();
    });
    page.on('response', async response => {
      if (!response.url().endsWith('/api/v1/ui-emimap')) return;
      const body = await response.text().catch(() => '');
      if (/"key"|[0-9a-f]{64}/i.test(body)) leaked = true;
    });
    const state = async enabled => {
      await page.locator('#emimap-toggle:enabled[aria-checked="' + enabled + '"]').waitFor();
      const result = await page.request.get(base + '/api/v1/ui-emimap');
      assert.equal(result.status(), 200);
      assert.equal((await result.json()).enabled, enabled);
    };
    async function checkLayout(name) {
      assert.ok(await panel.isVisible());
      const bounds = await panel.boundingBox();
      assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= page.viewportSize().width + 1);
      assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1));
      if (process.env.ORBITRUN_SCREENSHOTS) {
        fs.mkdirSync(process.env.ORBITRUN_SCREENSHOTS, { recursive: true });
        await page.screenshot({ path: path.join(process.env.ORBITRUN_SCREENSHOTS, 'emimap-' + name + '.png') });
      }
    }
    await page.goto(base + '/', { waitUntil: 'domcontentloaded' });
    await state(false);
    assert.match(await panel.innerText(), /本机授权/);
    assert.match(await panel.innerText(), /手动预约/);
    await checkLayout('off');
    await toggle.focus();
    await page.keyboard.press('Space');
    await state(true);
    await page.reload();
    await state(true);
    await page.setViewportSize({ width: 360, height: 800 });
    await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' });
    await checkLayout('narrow');
    await page.evaluate(() => {
      document.documentElement.lang = 'en';
      window.dispatchEvent(new Event('orbitrun:language'));
    });
    assert.match(await panel.innerText(), /Local access/);
    await checkLayout('en');
    // Simulate a lost response after the server committed the permission.
    // Recovery must read the actual state and never replay the mutation.
    loseResponse = true;
    await toggle.click();
    await state(false);
    assert.equal(updates, 2);
    assert.equal(external, 0);
    assert.equal(leaked, false);
  } finally {
    await browser.close();
  }
}
main().catch(err => {
  console.error('EMIMAP browser assertion failed:', err.message);
  process.exitCode = 1;
});
