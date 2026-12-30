import { expect, test } from '@playwright/test';
import { createHash, createSign, generateKeyPairSync, type KeyObject } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import type { Server as TcpServer } from 'node:net';
import { fakeProvider, sendMail, signInFirst, startProgram, type Program } from './program';

const PORT = 18095, SMTP = 18096, PROVIDER = 18097, SERVICE = 18098;
const BASE = `http://127.0.0.1:${PORT}`, ISSUER = `http://127.0.0.1:${SERVICE}`;
let program: Program, provider: TcpServer, service: Server;
const told: string[] = [], arrived: string[] = [];
let groups = ['staff'];

/** An identity service that signs in everybody at once, and takes notifications. */
function startService() {
  const { privateKey, publicKey } = generateKeyPairSync('rsa', { modulusLength: 2048 }) as { privateKey: KeyObject; publicKey: KeyObject };
  let nonce = '', challenge = '';
  const code = (x: unknown) => Buffer.from(JSON.stringify(x)).toString('base64url');
  return createServer((req, res) => {
    const url = new URL(req.url!, ISSUER), json = (x: unknown) => res.setHeader('Content-Type', 'application/json').end(JSON.stringify(x));
    let body = '';
    req.on('data', (b) => { body += b; });
    req.on('end', () => {
      if (url.pathname === '/told') { told.push(body); res.end(); }
      else if (url.pathname === '/.well-known/openid-configuration') json({ issuer: ISSUER, authorization_endpoint: `${ISSUER}/auth`, token_endpoint: `${ISSUER}/token`, jwks_uri: `${ISSUER}/keys`, id_token_signing_alg_values_supported: ['RS256'] });
      else if (url.pathname === '/keys') json({ keys: [{ ...publicKey.export({ format: 'jwk' }), kid: '1', alg: 'RS256', use: 'sig' }] });
      else if (url.pathname === '/auth') {
        nonce = url.searchParams.get('nonce')!; challenge = url.searchParams.get('code_challenge')!;
        res.writeHead(302, { Location: `${url.searchParams.get('redirect_uri')}?code=x&state=${url.searchParams.get('state')}` }).end();
      } else if (url.pathname === '/token') {
        const verifier = new URLSearchParams(body).get('code_verifier')!;
        if (createHash('sha256').update(verifier).digest('base64url') !== challenge) return void res.writeHead(400).end();
        const now = Math.floor(Date.now() / 1000);
        const text = `${code({ alg: 'RS256', kid: '1' })}.${code({ iss: ISSUER, aud: 'app', sub: '7', iat: now, exp: now + 600, nonce, email: 'vera@example.com', groups })}`;
        json({ access_token: 'x', token_type: 'Bearer', id_token: `${text}.${createSign('RSA-SHA256').update(text).sign(privateKey).toString('base64url')}` });
      } else res.writeHead(404).end();
    });
  }).listen(SERVICE, '127.0.0.1');
}

test.beforeAll(async () => { program = await startProgram(PORT, SMTP); provider = fakeProvider(PROVIDER, arrived); service = startService(); });
test.afterAll(async () => { provider?.close(); service?.close(); await program?.stop(); });

test('notifications, statistics, tokens, a backup and single sign-on', async ({ page, browser }) => {
  test.setTimeout(90_000);
  const problems: string[] = [];
  page.on('console', (m) => { if (m.type() === 'error' && !/ 401 | 422 /.test(m.text())) problems.push(m.text()); });
  page.on('pageerror', (e) => problems.push(e.message));
  await signInFirst(page, BASE, program);
  const go = (name: string) => page.getByRole('navigation').getByRole('button', { name, exact: true }).click();
  const win = page.getByRole('dialog').last();
  const field = (name: string) => win.getByRole('textbox', { name, exact: true });

  await go('Notifications');
  await page.getByRole('button', { name: 'New channel' }).first().click();
  await field('Name').fill('Hook');
  await win.getByRole('combobox', { name: 'Kind' }).click();
  await page.getByRole('option', { name: 'Webhook' }).click();
  await field('Address').fill('nonsense');
  await win.getByRole('button', { name: 'Save' }).click();
  await expect(win.getByText('Enter an address that starts with https://')).toBeVisible();
  await field('Address').fill(`${ISSUER}/told`);
  await win.getByRole('button', { name: 'Save' }).click();
  await expect(win).toBeHidden();
  await page.getByRole('row', { name: /Hook/ }).click();
  await expect(field('Address')).toHaveValue('');
  await win.getByRole('button', { name: 'Send test notification' }).click();
  await expect(win.getByText('The notification was sent.')).toBeVisible();
  expect(told[0]).toContain('CMDsmtp');
  await page.keyboard.press('Escape');

  // Somebody new is told about, and after that counted.
  await page.request.post(`${BASE}/api/providers`, { data: { name: 'Up', enabled: true, default: true, host: '127.0.0.1', port: PROVIDER, tlsMode: 'none', maxConnections: 1 } });
  expect(await sendMail(SMTP, 'a@example.com', 'One')).toMatch(/^451/);
  await expect.poll(() => told.length).toBe(2);
  expect(told[1]).toContain('client_waiting');
  await go('Dashboard');
  await page.getByRole('button', { name: 'Approve' }).click();
  await expect(page.getByText('Waiting for your answer')).toBeHidden();
  expect(await sendMail(SMTP, 'a@example.com,b@example.com', 'Two')).toMatch(/^250/);
  await expect.poll(() => arrived.length).toBe(1);

  await go('Statistics');
  await expect(page.getByRole('img', { name: '2 of 2' })).toBeVisible();
  await page.getByRole('combobox', { name: 'Period' }).click();
  await page.getByRole('option', { name: 'Last 24 hours' }).click();
  await expect(page.getByRole('columnheader', { name: 'Hour' })).toBeVisible();
  await page.getByRole('tab', { name: 'Providers' }).click();
  await expect(page.getByRole('img', { name: '1 of 1' })).toBeVisible();
  await page.getByRole('tab', { name: 'Rules' }).click();
  await expect(page.getByText('No rule matched in this time.').first()).toBeVisible();

  await go('Settings');
  await page.getByRole('tab', { name: 'API tokens' }).click();
  await page.getByRole('button', { name: 'New API token' }).first().click();
  await field('Name').fill('Script');
  await win.getByRole('checkbox', { name: 'See numbers and the list of mail' }).check();
  await win.getByRole('button', { name: 'Make token' }).click();
  const token = await field('Token').inputValue();
  await page.keyboard.press('Escape');
  await expect(win).toBeHidden();
  const ask = (path: string) => fetch(BASE + path, { headers: { Authorization: `Bearer ${token}` } }).then((r) => r.status);
  expect(await ask('/api/mail')).toBe(200);
  expect(await ask('/api/settings')).toBe(403);
  await expect(page.getByRole('row', { name: /Script/ })).toBeVisible();

  await page.getByRole('tab', { name: 'Backups' }).click();
  await page.getByRole('checkbox', { name: 'Include the master key' }).check();
  await page.getByRole('textbox', { name: 'Your password' }).fill('correct horse battery');
  await page.getByRole('button', { name: 'Download backup' }).click();
  await expect(page.getByText('only included with a passphrase').first()).toBeVisible();
  await page.getByRole('textbox', { name: 'Passphrase' }).fill('a long passphrase');
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Download backup' }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/^cmdsmtp-.*\.zip\.age$/);
  expect(readFileSync(await file.path()).toString('latin1')).toMatch(/^age-encryption\.org/);

  await page.getByRole('tab', { name: 'Single sign-on' }).click();
  await page.getByRole('switch', { name: 'Let people sign in through a service' }).check();
  const enter = (name: string, text: string) => page.getByRole('textbox', { name, exact: true }).fill(text);
  await enter('Name on the button', 'Office');
  await enter('Issuer', ISSUER);
  await enter('Client ID', 'app');
  await page.getByRole('combobox', { name: 'Viewers' }).fill('staff');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('button', { name: 'Save' })).toBeDisabled();

  const other = await browser.newContext(), guest = await other.newPage();
  await guest.goto(BASE);
  await guest.getByRole('link', { name: 'Sign in with Office' }).click();
  const nav = guest.getByRole('navigation');
  await expect(nav.getByRole('button', { name: 'Statistics' })).toBeVisible();
  expect(await nav.getByRole('button').allInnerTexts()).toEqual(['Dashboard', 'Mail', 'Settings', 'Statistics', 'Help']);
  await expect(guest.getByText('Recent activity')).toBeHidden();
  await nav.getByRole('button', { name: 'Mail' }).click();
  await guest.getByRole('row', { name: /Two/ }).click();
  await expect(guest.getByRole('dialog').getByRole('tab')).toHaveText(['Summary', 'Attempts']);
  await guest.goto(`${BASE}/settings`);
  await expect(guest.getByRole('tab')).toHaveText(['Personal']);
  await expect(guest.getByLabel('Current password')).toBeHidden();
  await guest.goto(`${BASE}/providers`);
  await expect(guest.getByText('Page not found')).toBeVisible();
  await guest.getByRole('button', { name: 'Account' }).click();
  await expect(guest.getByText('vera@example.com · Viewer')).toBeVisible();
  await guest.getByRole('menuitem', { name: 'Sign out' }).click();
  groups = ['nobody'];
  await guest.getByRole('link', { name: 'Sign in with Office' }).click();
  await expect(guest.getByText('Your account has no role here')).toBeVisible();

  const off = page.getByRole('switch', { name: 'Turn off signing in with the password' });
  await expect(off).toBeDisabled();
  await page.getByRole('combobox', { name: 'Admins' }).fill('boss');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('button', { name: 'Save' })).toBeDisabled();
  groups = ['boss'];
  await guest.getByRole('link', { name: 'Sign in with Office' }).click();
  await expect(guest.getByRole('navigation').getByRole('button', { name: 'Providers' })).toBeVisible();
  await page.reload();
  await off.check();
  await expect(page.getByText('cmdsmtp reset-password')).toBeVisible();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('button', { name: 'Save' })).toBeDisabled();
  await guest.getByRole('button', { name: 'Account' }).click();
  await guest.getByRole('menuitem', { name: 'Sign out' }).click();
  await expect(guest.getByRole('link', { name: 'Sign in with Office' })).toBeVisible();
  await expect(guest.getByText('Password sign-in is turned off')).toBeVisible();
  await expect(guest.getByRole('button', { name: 'Sign in', exact: true })).toBeHidden();
  await other.close();
  expect(problems).toEqual([]);
});
