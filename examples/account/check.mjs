// Browser check for the account area against examples/account (start it anew
// for each run).
//
//   go run ./examples/account &
//   npm i playwright-core                  # once, anywhere NODE_PATH can see it
//   node examples/account/check.mjs [folder for pictures]   # CHROME=/path/to/chrome to override
import { createHmac } from 'node:crypto';
import { chromium } from 'playwright-core';

const base = `http://localhost:${process.env.PORT || 8098}`, dir = process.argv[2];
const browser = await chromium.launch({ executablePath: process.env.CHROME || '/usr/bin/google-chrome', headless: true });
const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 }, deviceScaleFactor: dir ? 2 : 1, colorScheme: 'light' });
const page = await ctx.newPage();
page.setDefaultTimeout(8000);
const errors = [];
page.on('pageerror', e => errors.push(String(e)));

let failed = 0;
const ok = (cond, name) => { console.log((cond ? 'PASS ' : 'FAIL ') + name); if (!cond) failed++; };
const shot = async name => { if (dir) { await page.waitForTimeout(350); await page.screenshot({ path: `${dir}/${name}.png` }); } };
const dark = () => page.evaluate(() => document.documentElement.classList.contains('dark'));
const open = id => page.evaluate(i => !!document.getElementById(i)?.open, id);
const hub = page.locator('#gf-account');
const code = key => { // the authenticator app
  let bits = '';
  for (const c of key) bits += 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0');
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const h = createHmac('sha1', Buffer.from(bits.match(/.{8}/g).map(b => parseInt(b, 2)))).update(msg).digest();
  return String((h.readUInt32BE(h[19] & 15) & 0x7fffffff) % 1e6).padStart(6, '0');
};

await page.goto(base + '/app/login');
await page.fill('input[name=email]', 'ann@example.com');
await page.fill('input[name=password]', 'secret-pass');
await Promise.all([page.waitForURL(base + '/app'), page.click('button[type=submit]')]);
await page.evaluate(() => { window.__same = true; });
const same = () => page.evaluate(() => window.__same === true); // no full page load

// the menu behind the avatar
await page.click('.filament-avatar');
ok(await open('gf-account'), 'the avatar opens the account menu');
ok(/Ann Lee[\s\S]*ann@example.com[\s\S]*Store manager/.test(await hub.innerText()), 'it says who is signed in');
ok(await hub.locator('a[href="/app/signature"]').count() === 1 && await hub.locator('a[href="/app/profile"]').count() === 1, 'account pages and own items');
await shot('menu');
ok(await hub.locator('input[value=system]').isChecked(), 'without a choice the look follows the device');
await page.emulateMedia({ colorScheme: 'dark' });
await page.waitForFunction(() => document.documentElement.classList.contains('dark'));
ok(await dark(), 'and changes with it');
await page.emulateMedia({ colorScheme: 'light' });
await hub.locator('input[value=dark]').check();
ok(await dark(), 'dark is chosen in the menu');
await shot('menu-dark');
await page.mouse.click(5, 400);
ok(!(await open('gf-account')), 'a click beside it closes it');
await page.click('.filament-avatar');
await page.keyboard.press('Escape');
ok(!(await open('gf-account')), 'so does Escape');

// Your account, in the layout
await page.click('.filament-avatar');
await hub.locator('a[href="/app/profile"]').click();
await page.waitForURL(base + '/app/profile');
await page.waitForSelector('.gf-account');
ok(await same() && await page.locator('#filament-sidebar').isVisible() && await page.locator('.filament-topbar').isVisible(), 'Your account opens beside the menu');
ok(!(await open('gf-account')), 'and the account menu is closed');
await shot('account-dark');
await page.click('.filament-topbar button[onclick*="theme.toggle"]');
ok(!(await dark()), 'the top bar button still switches');
await shot('account');
await page.fill('#account-profile-name', 'Ann Perera');
await page.click('text=Save profile');
await page.waitForSelector('.filament-alert-success');
ok((await page.locator('.gf-hub-name').textContent()) === 'Ann Perera', 'a new name is in the menu at once');

await page.fill('#account-password-current_password', 'wrong');
await page.fill('#account-password-password', 'new-secret-1');
await page.fill('#account-password-password_confirmation', 'new-secret-1');
await page.click('button:text-is("Change password")');
await page.waitForSelector('.filament-alert-danger');
ok(await page.locator('#filament-sidebar').isVisible() && await same(), 'a wrong password is said on the page');
await page.reload();
await page.waitForSelector('.gf-account');
ok(new URL(page.url()).pathname === '/app/profile', 'loading the answer again shows the page');
await page.fill('#account-password-current_password', 'secret-pass');
await page.fill('#account-password-password', 'new-secret-1');
await page.fill('#account-password-password_confirmation', 'new-secret-1');
await page.click('button:text-is("Change password")');
await page.waitForSelector('.filament-alert-success');
ok(/password was changed/.test(await page.locator('.filament-alert').innerText()), 'the password is changed');

// two-factor
await page.click('[data-dialog=account-two-factor-on]');
await shot('ask-password');
await page.fill('#account-two-factor-on-current_password', 'new-secret-1');
await page.keyboard.press('Enter');
const key = await page.locator('[data-otpauth]').innerText();
await shot('two-factor-setup');
await page.fill('#account-two-factor-code', code(key));
await page.click('text=Turn on');
await page.waitForSelector('[data-recovery-codes]');
ok(await page.locator('[data-recovery-codes] li').count() === 8, 'recovery codes are shown');
await page.evaluate(() => { delete Navigator.prototype.clipboard; }); // as on http
await page.click('text=Copy codes');
ok(/Copied/.test(await page.locator('#filament-notifications').innerText()), 'and can be copied without https');
await page.locator('.gf-account section').last().scrollIntoViewIfNeeded();
await shot('two-factor-on');
await page.click('[data-dialog=account-two-factor-off]');
await page.fill('#account-two-factor-off-current_password', 'new-secret-1');
await page.click('#account-two-factor-off button[type=submit]');
await page.waitForSelector('[data-dialog=account-two-factor-on]');
ok(true, 'two-factor is turned off');

// Settings
await page.click('.filament-avatar');
await hub.locator('a[href="/app/profile/settings"]').click();
await page.waitForSelector('[data-choose=sidebar]');
ok(await page.locator('[data-choose=sidebar] input[value=expanded]').isChecked(), 'Settings shows the present sidebar');
await shot('settings');
await page.locator('[data-choose=sidebar] input[value=icons]').check();
ok(await page.evaluate(() => document.documentElement.getAttribute('data-sidebar')) === 'icons', 'and changes it');
await page.click('.filament-mobile-menu-btn');
ok(await page.locator('[data-choose=sidebar] input[value=hidden]').isChecked(), 'the menu button and the page agree');
await page.locator('[data-choose=sidebar] input[value=expanded]').check();

// Arabic, and a phone
await page.click('.gf-account-list a[href*="lang=ar"]');
await page.waitForFunction(() => document.documentElement.dir === 'rtl' && document.querySelector('.gf-account'));
await shot('settings-arabic');
await page.click('.filament-avatar');
await shot('menu-arabic');
ok(!/[A-Za-z]{4,}/.test((await hub.innerText()).replace(/Ann Perera|ann@example.com|Store manager|My signature|English/g, '')), 'the menu is in Arabic');
await hub.locator('summary').click();
await hub.locator('a[href*="lang=en"]').click();
await page.waitForFunction(() => document.documentElement.dir === 'ltr');
await page.setViewportSize({ width: 390, height: 844 });
await page.click('.filament-avatar');
ok(await hub.evaluate(d => d.getBoundingClientRect().width === innerWidth && d.getBoundingClientRect().height === innerHeight), 'on a phone the menu is a whole page');
await shot('menu-phone');
await hub.locator('a[href="/app/profile"]').click();
await page.waitForSelector('#account-profile-name');
ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'the account page fits a phone');
await shot('account-phone');

// signing out asks first
await page.setViewportSize({ width: 1280, height: 860 });
await page.click('.filament-avatar');
await page.click('.gf-hub-out');
await shot('sign-out');
await page.click('#gf-sign-out [data-dialog-close]');
ok(await open('gf-account') && !(await open('gf-sign-out')), 'Cancel goes back to the menu');
await page.click('.gf-hub-out');
await page.click('#gf-sign-out a');
await page.waitForURL(/\/login/);
ok(true, 'signed out');

ok(errors.length === 0, 'no script errors ' + errors.join(' | '));
await browser.close();
process.exit(failed ? 1 : 0);
