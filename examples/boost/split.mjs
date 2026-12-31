// Browser check for the split view of Panel.BrowserTabs, against examples/boost.
//
//   TABS=1 go run ./examples/boost &     # or: PORT=8099 ...
//   node examples/boost/split.mjs        # see tabs.mjs; NOBOOST=1 for a panel without boost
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
const settle = async () => { await page.waitForTimeout(120); await page.waitForFunction(() => document.readyState === 'complete' && !document.querySelector('.gf-btab-busy')); };
const nav = async name => { await page.locator('#filament-sidebar .nav-link', { hasText: name }).click(); await settle(); };
const tab = async name => { await page.locator('.gf-btab a', { hasText: name }).first().click(); await settle(); };
const menu = async (name, item) => { await page.locator('.gf-btab a', { hasText: name }).first().click({ button: 'right' }); await page.getByRole('menuitem', { name: item, exact: true }).click(); await settle(); };
const split = async item => { await page.click('.gf-btab-split'); await page.getByRole('menuitem', { name: item, exact: true }).click(); await settle(); };
// the panes on screen from left to right: what they show and how wide they are
const panes = () => page.evaluate(() => [...document.querySelectorAll('.gf-pane')].filter(p => p.style.visibility === 'visible')
  .map(p => { const r = p.getBoundingClientRect(), d = p.tagName === 'IFRAME' ? p.contentDocument : p; return { x: r.left, w: Math.round(r.width), text: (d.querySelector('#body, #f, #saved') || { textContent: '' }).id + ':' + (d.querySelector('#body, #saved') || { textContent: '' }).textContent, on: p.classList.contains('gf-pane-active') }; })
  .sort((a, b) => a.x - b.x));
const shown = async () => (await panes()).map(p => p.text);
const pane = i => page.frameLocator('iframe.gf-pane-active').locator(i);

await page.goto(base + '/app/login');
await page.fill('input[name=email]', 'admin@example.com');
await page.fill('input[name=password]', 'secret');
await Promise.all([page.waitForURL(base + '/app'), page.click('button[type=submit]')]);

await nav('Page one');
await nav('Page two');
await split('Page one');
is(await shown(), ['body:Body two', 'body:Body one'], 'the split button puts another tab beside this one');
is([await names(), await active()], [['Dashboard', 'Page two', 'Page one'], 'Page one'], 'the two are next to each other in the row');
is(await page.locator('.gf-btab-first.gf-btab-beside, .gf-btab-second.gf-btab-active').count(), 2, 'and joined');
is(page.url(), base + '/app/one', 'the address is of the chosen side');
{ const [a, b] = await panes(); ok(a.w === b.w && !a.on && b.on, 'half each, the chosen one marked', [a, b]); }
ok(await page.evaluate(() => [...document.querySelectorAll('iframe.gf-pane')].every(f => !f.contentDocument.querySelector('.filament-topbar').offsetParent && !f.contentDocument.querySelector('.filament-sidebar').offsetParent)), 'a side has no menu or top bar of its own');

// links, the menu and the address in a side
await pane('#to-two').click(); await settle();
is([await shown(), page.url()], [['body:Body two', 'body:Body two'], base + '/app/two'], 'a link stays in its side');
await page.goBack(); await settle();
is([await shown(), page.url()], [['body:Body two', 'body:Body one'], base + '/app/one'], 'back within a side');
await page.locator('iframe.gf-pane:not(.gf-pane-active)').first().click(); await settle();
is([await active(), page.url()], ['Page two', base + '/app/two'], 'a click in the other side chooses it');
ok(/Page two/.test(await page.locator('#filament-sidebar .nav-link.active').innerText()), 'the menu marks its screen');
await nav('A form');
is([await shown(), await names()], [['f:', 'body:Body one'], ['Dashboard', 'A form', 'Page one']], 'the menu opens a screen in the chosen side');
await nav('Page one');
is([await active(), (await names()).length], ['Page one', 3], 'or goes to the side that has it');

// saving refreshes the other side
await tab('A form');
await pane('#title').pressSequentially('both');
ok(await page.locator('.gf-btab-active.gf-btab-dirty').count() === 1, 'a form in a side has a dot');
await nav('Dashboard');
is([await active(), (await names()).length, (await panes()).length], ['Dashboard', 3, 0], 'a screen does not take the place of a form that is not saved');
await tab('A form');
if (boosted) is(await pane('#title').inputValue(), 'both', 'which is as it was');
else await pane('#title').pressSequentially('both');
const [again] = await Promise.all([page.waitForRequest(r => r.url() === base + '/app/one' && r.frame() !== page.mainFrame()), pane('#save').click()]);
ok(!!again, 'saving refreshes the other side'); await settle();
is([await shown(), await page.locator('.gf-btab-dirty').count()], [['saved:Saved both', 'body:Body one'], 0], 'and shows what was saved');

// the divider
await nav('Page two');
const bar = await page.locator('.gf-split-bar').boundingBox();
await page.mouse.move(bar.x + 5, 300); await page.mouse.down(); await page.mouse.move(bar.x - 95, 320, { steps: 6 }); await page.mouse.up();
{ const [a, b] = await panes(); ok(Math.abs(b.w - a.w - 200) <= 2, 'the line between them is dragged', [a.w, b.w]); }
await page.locator('.gf-split-bar').focus();
const was = (await panes())[0].w;
await page.keyboard.press('ArrowRight');
ok((await panes())[0].w > was, 'and moves with the arrow keys');
const width = (await panes())[0].w;
await page.reload(); await settle();
{ const p = await panes(); is([p.map(x => x.text), p[0]?.w], [['body:Body two', 'body:Body one'], width], 'a reload keeps the split and its widths'); }
await page.locator('.gf-split-bar').dblclick();
{ const [a, b] = await panes(); is(a.w, b.w, 'a double click makes them equal'); }

// swapping, separating, closing
const before = await shown();
await split('Swap sides');
is(await shown(), [...before].reverse(), 'the sides change places');
await tab('Dashboard');
is((await panes()).length, 0, 'another tab has the window to itself');
await tab('Page one');
is((await panes()).length, 2, 'and the pair comes back whole');
await menu('Page one', 'Separate split view');
is([(await panes()).length, await active(), await page.locator('.gf-btab-first').count()], [0, 'Page one', 0], 'separating leaves the chosen page');
is(await page.locator('#body').innerText(), 'Body one', 'in the window');
await menu('Dashboard', 'Open in split view');
is([(await panes()).length, await active()], [2, 'Dashboard'], 'the menu of a tab opens it beside');
await split('Close the right page');
is([(await panes()).length, await active()], [0, 'Page one'], 'closing a side leaves the other');

// a form that is being typed in when the split begins
await nav('A form');
await page.locator('#title').pressSequentially('kept');
await split('Page one');
is(await page.locator('#title').inputValue(), 'kept', 'what was being typed is still there in its side');
is((await panes()).map(p => p.text), ['f:', 'body:Body one'], 'with the other page beside it');
await page.locator('#title').click();
is(await active(), 'A form', 'a click there chooses it');
await page.click('#save'); await page.waitForSelector('#saved'); await settle();
is((await shown())[0], 'saved:Saved kept', 'and it can be saved');
await nav('A form'); // the address of the answer has no page of its own
await split('Separate split view');

// links with the keyboard, dragging a tab
await nav('Page one');
await page.click('#to-two', { modifiers: ['Control', 'Shift'] }); await settle();
is([await shown(), await active()], [['body:Body one', 'body:Body two'], 'Page one'], 'ctrl+shift+click opens a link beside');
await split('Separate split view');
await menu('Page two', 'Close tab');
await tab('Page one');
const from = await page.locator('.gf-btab', { hasText: 'A form' }).first().boundingBox();
await page.mouse.move(from.x + 40, from.y + 15); await page.mouse.down();
await page.mouse.move(420, 350, { steps: 10 });
ok(await page.locator('.gf-split-drop').isVisible(), 'a tab over the page shows where it would go');
await page.mouse.up(); await settle();
is([(await panes()).map(p => p.on), await active()], [[true, false], 'A form'], 'and opens on that side');

// no room for two
await page.setViewportSize({ width: 700, height: 700 }); await settle();
is([(await panes()).length, await page.locator('.gf-btab-split').count()], [1, 0], 'a narrow window shows the chosen page alone');
await page.setViewportSize({ width: 1280, height: 720 }); await settle();
is((await panes()).length, 2, 'and both when it is wide again');

is(errors, [], 'no script errors');
await browser.close();
process.exit(failed ? 1 : 0);
