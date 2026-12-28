import { expect, test, type Locator, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { connect, createServer, type Server } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

/** The whole way of a mail: a device sends it, somebody approves the device, the provider gets it. */
const PORT = 18026, SMTP = 18525, UPSTREAM = 18625;
const base = `http://127.0.0.1:${PORT}`;
let dir: string, relay: ChildProcess, upstream: Server;
const arrived: string[] = [];

/** Takes every mail. "busy" in the recipient gets a temporary refusal. */
const provider = () => createServer((c) => {
  let data = false, text = '';
  c.on('error', () => {});
  c.write('220 test\r\n');
  c.on('data', (b) => {
    text += b;
    for (;;) {
      if (data) {
        const end = text.indexOf('\r\n.\r\n');
        if (end < 0) return;
        arrived.push(text.slice(0, end));
        text = text.slice(end + 5); data = false; c.write('250 2.0.0 Taken\r\n');
        continue;
      }
      const end = text.indexOf('\r\n');
      if (end < 0) return;
      const line = text.slice(0, end).toUpperCase();
      text = text.slice(end + 2);
      if (line === 'DATA') { data = true; c.write('354 go\r\n'); } else if (line === 'QUIT') c.end('221 bye\r\n'); else c.write(line.includes('BUSY') ? '450 4.2.0 Mailbox busy\r\n' : '250 ok\r\n');
    }
  });
}).listen(UPSTREAM, '127.0.0.1');

/** Sends a mail and returns the last answer. */
const send = (to: string, subject: string) => new Promise<string>((done, fail) => {
  const say = ['EHLO printer', 'MAIL FROM:<printer@example.com>', `RCPT TO:<${to}>`, 'DATA', `From: Printer <printer@example.com>\r\nTo: ${to}\r\nSubject: ${subject}\r\n\r\nPaper is low.\r\n.`];
  const c = connect(SMTP, '127.0.0.1');
  let text = '';
  c.on('error', fail);
  c.on('data', (b) => {
    text += b;
    const last = text.trimEnd().split('\r\n').at(-1)!;
    if (!/^\d{3} /.test(last) || !text.endsWith('\r\n')) return;
    text = '';
    if (/^[45]/.test(last) || !say.length) { c.end(); done(last); } else c.write(`${say.shift()}\r\n`);
  });
});

test.beforeAll(async () => {
  upstream = provider();
  dir = mkdtempSync(join(tmpdir(), 'cmdsmtp-'));
  relay = spawn(process.env.CMDSMTP ?? '../cmdsmtp', ['--data-dir', dir, '--ui-bind', `127.0.0.1:${PORT}`, '--smtp-bind', `127.0.0.1:${SMTP}`], { stdio: 'ignore' });
  await expect.poll(() => fetch(`${base}/healthz`).then((r) => r.status, () => 0), { timeout: 15_000 }).toBe(200);
});
test.afterAll(async () => {
  const ended = new Promise((r) => relay.once('exit', r));
  relay.kill();
  await ended;
  upstream.close();
  rmSync(dir, { recursive: true, force: true });
});

const shot = async (page: Page, name: string) => { await page.waitForTimeout(400); await page.screenshot({ scale: 'device', path: `test-results/shots/${name}.png`, style: '.mantine-Notifications-root { display: none }' }); };
const field = (win: Locator, name: string) => win.getByRole('textbox', { name, exact: true });
const open = (page: Page, name: string) => page.getByRole('navigation').getByRole('button', { name, exact: true }).click();

test('from an empty relay to a delivered mail', async ({ page }) => {
  test.setTimeout(90_000);
  const problems: string[] = [];
  page.on('console', (m) => { if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text()); });
  page.on('pageerror', (e) => problems.push(String(e)));
  const first = readFileSync(join(dir, 'initial-password.txt'), 'utf8').trim();
  await page.goto(base);
  await page.getByLabel('Name').fill('admin');
  await page.getByRole('textbox', { name: 'Password' }).fill(first);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.getByLabel('Current password').fill(first);
  await page.getByLabel('New password', { exact: true }).fill('correct horse battery');
  await page.getByLabel('New password again').fill('correct horse battery');
  await page.getByRole('button', { name: 'Change password' }).click();
  await expect(page.getByText('First steps')).toBeVisible();

  await test.step('provider', async () => {
    await open(page, 'Providers');
    await page.getByRole('button', { name: 'New provider' }).click();
    const win = page.getByRole('dialog');
    await field(win, 'Name').fill('Mail service');
    await win.getByText('None', { exact: true }).click();
    await expect(field(win, 'Port')).toHaveValue('25');
    await field(win, 'Port').fill(String(UPSTREAM));
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win.getByText('Enter a server name such as smtp.example.com.')).toBeVisible();
    await field(win, 'Server name').fill('127.0.0.1');
    await win.getByRole('button', { name: 'Test connection' }).click();
    await expect(win.getByText('The connection works.')).toBeVisible();
    await shot(page, 'provider');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win).toBeHidden();
    await expect(page.getByRole('cell', { name: /Mail service/ })).toBeVisible();

    await page.getByRole('button', { name: 'More actions' }).click();
    await page.getByRole('menuitem', { name: 'Send test email' }).click();
    await field(win, 'From').fill('me@example.com');
    await field(win, 'To').fill('you@example.com');
    await win.getByRole('button', { name: 'Send' }).click();
    await expect(win.getByText('2.0.0 Taken')).toBeVisible();
    expect(arrived[0]).toContain('Subject: Test email from CMDsmtp');
    await shot(page, 'test-mail');
    await page.keyboard.press('Escape');
    await expect(win).toBeHidden();
  });

  await test.step('approval', async () => {
    expect(await send('you@example.com', 'Paper')).toMatch(/^451 4.7.1/);
    await open(page, 'Dashboard');
    await expect(page.getByText('Waiting for your answer')).toBeVisible();
    await shot(page, 'dashboard-waiting');
    await page.getByRole('button', { name: 'Approve' }).click();
    await expect(page.getByText('Waiting for your answer')).toBeHidden();
    expect(await send('you@example.com', 'Paper is low')).toMatch(/^250/);
    expect(await send('busy@example.com', 'Nobody listens')).toMatch(/^250/);
  });

  await test.step('mail', async () => {
    await open(page, 'Mail');
    await expect(page.getByRole('row', { name: /Paper is low/ })).toContainText('Sent');
    await expect(page.getByRole('row', { name: /Nobody listens/ })).toContainText('Trying again');
    await shot(page, 'mail');
    await page.getByRole('tab', { name: 'Queue' }).click();
    await expect(page.getByRole('row', { name: /Paper is low/ })).toBeHidden();
    await page.getByRole('row', { name: /Nobody listens/ }).click();
    const win = page.getByRole('dialog').first();
    await expect(win.getByText('450 4.2.0 Mailbox busy').first()).toBeVisible();
    await shot(page, 'mail-window');
    await win.getByRole('button', { name: 'Stop sending' }).click();
    await page.getByRole('dialog', { name: 'Stop sending this mail?' }).getByRole('button', { name: 'Stop sending' }).click();
    await expect(win.getByText('Stopped by hand.').first()).toBeVisible();
    await win.getByRole('button', { name: 'Close' }).last().click();
    await expect(page.getByText('Nothing here yet.')).toBeVisible();
  });

  await test.step('client password', async () => {
    await open(page, 'Clients');
    await page.getByRole('row', { name: /127\.0\.0\.1/ }).click();
    const win = page.getByRole('dialog').first();
    await field(win, 'User name').fill('printer');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win).toBeHidden();
    await page.getByRole('row', { name: /127\.0\.0\.1/ }).click();
    await field(win, 'What is it for?').fill('Printer upstairs');
    await win.getByRole('button', { name: 'Make password' }).click();
    await expect(win.getByText('Copy this password now.')).toBeVisible();
    await expect(win.getByText('Printer upstairs')).toBeVisible();
    await shot(page, 'client');
    await page.keyboard.press('Escape');
    await expect(win).toBeHidden();
  });

  await test.step('listeners and settings', async () => {
    await open(page, 'Listeners');
    await expect(page.getByRole('row', { name: /Main/ })).toContainText('Listening');
    await page.getByRole('button', { name: 'New listener' }).click();
    const win = page.getByRole('dialog').first();
    await field(win, 'Name').fill('Same port');
    await field(win, 'Address and port').fill(`127.0.0.1:${SMTP}`);
    await shot(page, 'listener');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('row', { name: /Same port/ })).toContainText('Not working');
    await shot(page, 'listeners');
    await page.getByRole('tab', { name: 'Certificates' }).click();
    await expect(page.getByRole('cell', { name: 'Self-signed' })).toBeVisible();
    await open(page, 'Settings');
    await page.getByRole('textbox', { name: 'Content', exact: true }).fill('400');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Keep the log at least as long as the content.').first()).toBeVisible();
    await shot(page, 'settings');
    await open(page, 'Dashboard');
    await expect(page.getByText("The listener Same port doesn't work")).toBeVisible();
    await shot(page, 'dashboard-full');
    await page.setViewportSize({ width: 390, height: 800 });
    await page.goto(`${base}/mail`);
    await expect(page.getByText('Paper is low')).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await shot(page, 'mail-phone');
  });
  expect(problems).toEqual([]);
});
