// Browser check for boosted navigation against examples/boost.
//
//   go run ./examples/boost &            # or: PORT=8099 ...
//   npm i playwright-core                # once, anywhere NODE_PATH can see it
//   node examples/boost/check.mjs        # CHROME=/path/to/chrome to override
import { chromium } from 'playwright-core';

const base = `http://localhost:${process.env.PORT || 8099}`;
const browser = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', headless: true });
const ctx = await browser.newContext({ acceptDownloads: true });
const page = await ctx.newPage();
const errors = [];
page.on('pageerror', e => errors.push(String(e)));
page.on('console', m => m.type() === 'error' && errors.push(m.text()));

let failed = 0;
const ok = (cond, name) => { console.log((cond ? 'PASS ' : 'FAIL ') + name); if (!cond) failed++; };
const mark = () => page.evaluate(() => (window.__m = window.__m || Math.random()));
const same = async m => (await page.evaluate(() => window.__m)) === m; // same document, no reload
const body = () => page.locator('#body').innerText();

// sign in (a normal page load)
await page.goto(base + '/app/login');
await page.fill('input[name=email]', 'admin@example.com');
await page.fill('input[name=password]', 'secret');
await Promise.all([page.waitForURL(base + '/app'), page.click('button[type=submit]')]);
ok(await page.evaluate(() => Filament.boost.enabled), 'boost is on after sign-in');

await page.goto(base + '/app/one');
let m = await mark();
await page.evaluate(() => { document.getElementById('draft').value = 'x'; window.scrollTo(0, 0); });

// link click swaps the page without a reload
await page.click('#to-two');
await page.waitForURL(base + '/app/two');
ok(await same(m), 'link click keeps the document');
ok((await body()) === 'Body two', 'content swapped');
ok((await page.title()).startsWith('Page two'), 'title updated');
ok(await page.evaluate(() => document.getElementById('body').dataset.ran) === '1', 'inline script ran');

// scroll resets on a new page; back restores it; scripts re-run without redeclare errors
await page.evaluate(() => window.scrollTo(0, 500));
await page.goBack();
await page.waitForURL(base + '/app/one');
ok(await same(m) && (await body()) === 'Body one', 'back swaps without a reload');
await page.click('#to-two');
await page.waitForURL(base + '/app/two');
ok(await page.evaluate(() => document.getElementById('body').dataset.ran) === '2', 'inline script re-ran on a second visit');
ok(await page.evaluate(() => window.scrollY) === 0, 'scroll reset on a new page');
await page.goBack();
await page.goForward();
await page.waitForURL(base + '/app/two');
await page.waitForFunction(() => document.getElementById('body')?.textContent === 'Body two'); // the address changes first
ok(await same(m), 'forward swaps without a reload');

// sidebar active state follows the page
const active = () => page.evaluate(() => (document.querySelector('#filament-sidebar a.active, #filament-sidebar a[aria-current]') || {}).textContent || '');
ok(/Page two/.test(await active()), 'sidebar marks the current page');

// hash link scrolls to the anchor
await page.goto(base + '/app/one'); m = await mark();
await page.click('#to-two-hash');
await page.waitForURL(base + '/app/two#later');
ok(await same(m) && (await page.evaluate(() => window.scrollY)) > 500, 'hash link swaps and scrolls to the anchor');

// things that must stay normal navigations
await page.goto(base + '/app/one'); m = await mark();
const [popup] = await Promise.all([ctx.waitForEvent('page'), page.click('#blank')]);
ok(await same(m), 'target=_blank opens a tab and leaves this page alone'); await popup.close();
const [dl] = await Promise.all([page.waitForEvent('download'), page.click('#download')]);
ok(dl.suggestedFilename() === 'report.csv' && await same(m), 'download link downloads, page untouched');
await page.keyboard.down('Control'); const [pop2] = await Promise.all([ctx.waitForEvent('page'), page.click('#to-two')]); await page.keyboard.up('Control');
ok(await same(m), 'ctrl-click opens a new tab'); await pop2.close();
await Promise.all([page.waitForURL(base + '/app/two'), page.click('#optout')]);
ok(!(await same(m)), 'data-no-boost does a full load');
await page.goto(base + '/app/one'); m = await mark();
await Promise.all([page.waitForURL(/export=csv/), page.click('#export')]);
ok(!(await same(m)), '?export= does a full load');
await page.goto(base + '/app/one'); m = await mark();
await Promise.all([page.waitForURL(base + '/hello'), page.click('#standalone')]);
ok(!(await same(m)) && (await page.title()) === 'Standalone', 'standalone page outside the panel is a normal load');

// forms
await page.goto(base + '/app/form'); m = await mark();
await page.fill('#title', 'hello');
await page.click('#save');
await page.waitForSelector('#saved');
ok(await same(m) && (await page.innerText('#saved')) === 'Saved hello', 'POST form swaps the response (CSRF token accepted)');
ok(page.url() === base + '/app/form/save', 'URL follows the POST response');
await page.goto(base + '/app/form'); m = await mark();
await page.fill('#title', 'bye');
const [dl2] = await Promise.all([page.waitForEvent('download'), page.click('#export-btn')]);
ok(dl2.suggestedFilename() === 'x.csv', 'export submit button downloads normally');
await page.goto(base + '/app/form'); m = await mark();
await page.click('#go');
await page.waitForURL(base + '/app/two?q=x');
ok(await same(m) && (await body()) === 'Body two', 'GET form swaps and puts the query in the URL');

// an auto-submitting filter (form.submit() from onchange) is boosted too
await page.goto(base + '/app/form'); m = await mark();
await page.selectOption('#auto', '1');
await page.waitForURL(base + '/app/two?auto=1');
ok(await same(m), 'form.submit() from onchange swaps without a reload');

// a server error falls back to a normal load
await page.goto(base + '/app/one'); m = await mark();
await page.evaluate(() => { const a = document.createElement('a'); a.id = 'nf'; a.href = '/app/nope'; a.textContent = 'x'; document.body.appendChild(a); });
await Promise.all([page.waitForURL(base + '/app/nope'), page.click('#nf')]);
ok(!(await same(m)), 'a 404 that is not a panel page falls back to a normal load');

// sign out is a full load
await page.goto(base + '/app/one'); m = await mark();
await Promise.all([page.waitForURL(/\/app\/login/), page.click('#signout')]);
ok(!(await same(m)), 'sign-out is a full page load');
ok(errors.filter(e => !/404|Failed to load resource/.test(e)).length === 0, 'no console errors ' + JSON.stringify(errors));

await browser.close();
process.exit(failed ? 1 : 0);
