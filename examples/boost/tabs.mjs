// Browser check for Panel.BrowserTabs against examples/boost.
//
//   TABS=1 go run ./examples/boost &     # or: PORT=8099 ...
//   npm i playwright-core                # once, anywhere NODE_PATH can see it
//   node examples/boost/tabs.mjs         # CHROME=/path/to/chrome to override
import { createRequire } from 'node:module';
const { chromium } = createRequire(import.meta.url)('playwright-core');

const base = `http://localhost:${process.env.PORT || 8099}`;
const boosted = !process.env.NOBOOST;
const browser = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', headless: true });
const ctx = await browser.newContext({ viewport: { width: 1280, height: 720 } });
ctx.setDefaultTimeout(6000);
const page = await ctx.newPage();
const errors = [];
page.on('pageerror', e => errors.push(String(e)));

let failed = 0;
const ok = (cond, name, got) => { console.log((cond ? 'PASS ' : 'FAIL ') + name + (cond || got === undefined ? '' : ' — got ' + JSON.stringify(got))); if (!cond) failed++; };
const is = (got, want, name) => ok(JSON.stringify(got) === JSON.stringify(want), name, got);
const names = () => page.locator('.gf-btab .gf-btab-name').allInnerTexts();
const active = () => page.locator('.gf-btab-active .gf-btab-name').innerText();
const settle = () => page.waitForFunction(() => document.readyState === 'complete' && !document.querySelector('.gf-btab-busy'));
const nav = async name => { await page.locator('#filament-sidebar .nav-link', { hasText: name }).click(); await page.waitForTimeout(100); await settle(); };
const tab = async name => { await page.locator('.gf-btab a', { hasText: name }).first().click(); await page.waitForTimeout(100); await settle(); };
const menu = async (name, item) => { await page.locator('.gf-btab a', { hasText: name }).first().click({ button: 'right' }); await page.getByRole('menuitem', { name: item, exact: true }).click(); await page.waitForTimeout(100); await settle(); };

const signIn = async p => {
  await p.goto(base + '/app/login');
  await p.fill('input[name=email]', 'admin@example.com');
  await p.fill('input[name=password]', 'secret');
  await Promise.all([p.waitForURL(base + '/app'), p.click('button[type=submit]')]);
};
await signIn(page);
is(await names(), ['Dashboard'], 'one tab after sign-in');
is(await page.locator('.gf-btab-close').count(), 0, 'the only tab, on the home page, has no close button');

await nav('Page one');
await nav('A form');
is(await names(), ['Dashboard', 'Page one', 'A form'], 'the menu opens a tab for each screen');
is(page.url(), base + '/app/form', 'the address follows the tab');
await nav('Page one');
is([await names(), await active()], [['Dashboard', 'Page one', 'A form'], 'Page one'], 'the menu goes to the tab that is open');

if (boosted) {
  await tab('A form');
  await page.locator('#title').pressSequentially('half typed');
  ok(await page.locator('.gf-btab-active.gf-btab-dirty').count() === 1, 'a form that is not saved has a dot');
  await nav('Page two');
  await page.evaluate(() => window.scrollTo(0, 700));
  await tab('A form');
  is(await page.inputValue('#title'), 'half typed', 'what was typed is there after coming back');
  await tab('Page two');
  is(await page.evaluate(() => window.scrollY), 700, 'the tab is as far down as it was');
  is(await page.evaluate(() => document.getElementById('body').dataset.ran), '1', 'its scripts did not run again');
  ok(/Page two/.test(await page.locator('#filament-sidebar .nav-link.active').innerText()), 'the menu marks the tab\'s screen');

  await page.goBack(); await settle();
  is([await active(), page.url()], ['A form', base + '/app/form'], 'back goes to the tab before');
  await page.goForward(); await settle();
  is(await active(), 'Page two', 'forward goes to the next one');

  await tab('A form');
  await page.click('#save');
  await page.waitForSelector('#saved');
  is(await page.locator('.gf-btab-dirty').count(), 0, 'saving takes the dot away');
  is(await page.locator('#saved').innerText(), 'Saved half typed', 'a form kept in a tab can still be sent');
  const [again] = await Promise.all([page.waitForRequest(base + '/app/one'), tab('Page one')]);
  ok(!!again, 'a tab refreshes after something was saved in another');
  await menu('A form', 'Close tab');

  await tab('Page one');
  await page.click('#to-two');
  await page.waitForURL(base + '/app/two');
  is(await names(), ['Dashboard', 'Page two', 'Page two'], 'a link in a page stays in its tab');
  await page.goBack(); await page.waitForFunction(() => /Body one/.test(document.body.innerText));
  is(await names(), ['Dashboard', 'Page one', 'Page two'], 'back within a tab');
  await page.click('#to-two', { modifiers: ['Control'] });
  is([await names(), await active()], [['Dashboard', 'Page one', 'Go to two', 'Page two'], 'Page one'], 'ctrl-click opens a tab behind, beside this one');
  await page.locator('.gf-btab', { hasText: 'Go to two' }).click({ button: 'middle' });
  is(await names(), ['Dashboard', 'Page one', 'Page two'], 'the middle button closes a tab');

  // a slow page, and another tab chosen meanwhile
  await page.route('**/app/form', async r => { await new Promise(f => setTimeout(f, 700)); await r.continue().catch(() => {}); });
  await page.locator('#filament-sidebar .nav-link', { hasText: 'A form' }).click();
  await page.locator('.gf-btab a', { hasText: 'Page two' }).click();
  await page.waitForTimeout(1000);
  is([await active(), await page.locator('#body').innerText()], ['Page two', 'Body two'], 'a page that comes too late does not take over');
  await page.unroute('**/app/form');
  await tab('A form');
  ok(await page.locator('#title').isVisible(), 'its tab loads it when it is opened');
} else {
  await nav('Page two');
}

await page.reload(); await settle();
is(await names(), ['Dashboard', 'Page one', ...(boosted ? ['Page two', 'A form'] : ['A form', 'Page two'])], 'a reload keeps the tabs');
const next = await ctx.newPage();
await next.goto(base + '/app/one');
is([await next.locator('.gf-btab').count(), await next.locator('.gf-btab-active').innerText()], [4, 'Page one'], 'a new window has them too');
await next.close();

await menu('Page one', 'Pin tab');
is(await names(), ['Page one', 'Dashboard', ...(boosted ? ['Page two', 'A form'] : ['A form', 'Page two'])], 'a pinned tab goes first');
await tab('A form');
await menu('A form', 'Close other tabs');
is(await names(), ['Page one', 'A form'], 'close other tabs leaves pinned ones');
await menu('A form', 'Duplicate tab');
is(await names(), ['Page one', 'A form', 'A form'], 'duplicate');
await menu('A form', 'Close tab');
await menu('A form', 'Reopen closed tab');
is((await names()).length, 3, 'reopen');
await menu('Page one', 'Unpin tab');

// the + button, whose tab takes the next screen
await page.locator('.filament-tabs > .gf-btab-new').click(); await page.waitForTimeout(100); await settle();
is([await active(), page.url()], ['Dashboard', base + '/app'], 'a new tab opens on the home page');
await nav('Page two');
is([(await names()).length, await active()], [4, 'Page two'], 'the next screen opens in the new tab');

// keyboard
await page.locator('.gf-btab-active a').focus();
await page.keyboard.press('Home');
ok(await page.evaluate(() => document.activeElement.closest('.gf-btab') === document.querySelector('.gf-btab')), 'Home moves to the first tab');
await page.keyboard.press('Delete');
is((await names()).length, 3, 'Delete closes it');
ok(await page.evaluate(() => !!document.activeElement.closest('.gf-btab')), 'and the focus stays on the tabs');

// dragging
const boxes = await page.locator('.gf-btab').evaluateAll(all => all.map(x => { const r = x.getBoundingClientRect(); return [r.left + 40, r.right - 20, r.top + 15]; }));
const order = await names();
await page.mouse.move(boxes[2][0], boxes[2][2]); await page.mouse.down();
await page.mouse.move(boxes[0][0], boxes[0][2], { steps: 12 }); await page.mouse.up(); await page.waitForTimeout(50);
is(await names(), [order[2], order[0], order[1]], 'dragging moves a tab');

// the limit of six
for (let i = 0; i < 7; i++) { await page.locator('.filament-tabs > .gf-btab-new').click(); await page.waitForTimeout(80); await settle(); }
is((await names()).length, 6, 'the limit closes the tab used longest ago');

// phones
await page.setViewportSize({ width: 390, height: 780 });
ok(!(await page.locator('#filament-tabs').isVisible()), 'phones have no row of tabs');
is(await page.locator('.filament-tabs-count').innerText(), '6', 'but a count');
await page.click('.filament-tabs-count');
is(await page.locator('.gf-btab-card').count(), 6, 'the count opens the tabs as cards');
await page.locator('.gf-btab-card .gf-btab-close').first().click(); await page.waitForTimeout(150);
is(await page.locator('.gf-btab-card').count(), 5, 'a card closes');
await page.locator('.gf-btab-card a').nth(1).click(); await page.waitForTimeout(150); await settle();
ok(!(await page.locator('#filament-tabs-overview').isVisible().catch(() => false)), 'choosing a card shows its page');
ok(await page.evaluate(() => document.querySelectorAll('.gf-btab')[1].classList.contains('gf-btab-active')), 'and makes it the active tab');

// signing out leaves nothing behind
await page.setViewportSize({ width: 1280, height: 720 });
await page.locator('.filament-user-menu .filament-avatar').click();
await page.locator('.gf-hub-out').click();
await Promise.all([page.waitForURL(/login/), page.locator('.filament-user-menu a[href$="/logout"]').click()]);
is(await page.evaluate(() => [...Object.keys(localStorage), ...Object.keys(sessionStorage)].filter(k => k.startsWith('filament_tabs'))), [], 'signing out forgets the tabs');
is(errors, [], 'no script errors');

await browser.close();
process.exit(failed ? 1 : 0);
