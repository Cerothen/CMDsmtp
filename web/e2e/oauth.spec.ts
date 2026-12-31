import { expect, test } from '@playwright/test';
import { createServer, type Server } from 'node:http';
import { signInFirst, startProgram, type Program } from './program';

/** Connects a provider at a simulated sign-in service, and sends an alert. */
const PORT = 18027, SMTP = 18527, SERVICE = 18627;
let program: Program, service: Server, allow = true;
const alerts: string[] = [];

test.beforeAll(async () => {
  service = createServer((req, res) => {
    const u = new URL(req.url!, `http://127.0.0.1:${SERVICE}`);
    let body = '';
    req.on('data', (b) => { body += b; });
    req.on('end', () => {
      if (u.pathname === '/auth') {
        const back = new URL(u.searchParams.get('redirect_uri')!);
        back.searchParams.set('state', u.searchParams.get('state')!);
        if (allow) back.searchParams.set('code', 'good'); else back.searchParams.set('error', 'access_denied');
        res.writeHead(302, { Location: back.href }).end();
      } else if (u.pathname === '/token') {
        const claims = Buffer.from(JSON.stringify({ email: 'me@example.com' })).toString('base64url');
        res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify({ access_token: 'a', refresh_token: 'r', expires_in: 3600, token_type: 'Bearer', id_token: `x.${claims}.x` }));
      } else { alerts.push(body); res.end(); }
    });
  }).listen(SERVICE, '127.0.0.1');
  program = await startProgram(PORT, SMTP);
});
test.afterAll(async () => { await program.stop(); service.close(); });


test('connect a provider with OAuth', async ({ page }) => {
  const problems: string[] = [];
  page.on('pageerror', (e) => problems.push(String(e)));
  await signInFirst(page, `http://localhost:${PORT}`, program);
  await expect(page.getByText('First steps')).toBeVisible();
  await page.goto(`http://localhost:${PORT}/providers`);
  await page.getByRole('button', { name: 'New provider' }).click();
  const win = page.getByRole('dialog');
  const field = (name: string) => win.getByRole('textbox', { name, exact: true });
  const choose = async (name: string) => { await win.getByRole('combobox', { name: 'Service' }).click(); await page.getByRole('option', { name }).click(); };

  await choose('Microsoft 365');
  await expect(field('Server name')).toHaveValue('smtp.office365.com');
  await win.getByText('OAuth as an app').click();
  await expect(win.getByText('SMTP.SendAsApp')).toBeVisible();
  await win.getByText('Password', { exact: true }).first().click();
  await expect(win.getByText('Microsoft turns off passwords')).toBeVisible();
  // A connector has a server of its own, and no sign-in.
  await win.getByText('Connector', { exact: true }).click();
  await expect(win.getByText('add a connector from')).toBeVisible();
  await expect(field('Server name')).toHaveValue('');
  await expect(field('Port')).toHaveValue('25');
  await field('Server name').fill('example-com.mail.protection.outlook.com');
  await win.getByRole('button', { name: 'Save' }).click();
  await expect(win).toBeHidden();
  await page.getByText('example-com.mail.protection.outlook.com:25').first().click();
  await expect(field('Server name')).toHaveValue('example-com.mail.protection.outlook.com');
  await win.getByText('OAuth', { exact: true }).click();
  await expect(field('Server name')).toHaveValue('smtp.office365.com');
  await expect(field('Port')).toHaveValue('587');
  await choose('Proton Mail');
  await expect(field('Server name')).toHaveValue('smtp.protonmail.ch');
  await choose('Google');
  await expect(field('Name')).toHaveValue('Google');
  await expect(field('Return address')).toHaveValue(`http://localhost:${PORT}/oauth/callback`);

  await choose('Other mail server');
  await win.getByText('OAuth', { exact: true }).click();
  await field('Name').fill('My service');
  await field('Server name').fill('127.0.0.1');
  await field('Sign-in address').fill(`http://127.0.0.1:${SERVICE}/auth`);
  await field('Token address').fill('http://example.com/token');
  await field('Client ID').fill('app');
  await win.getByRole('button', { name: 'Save' }).click();
  await expect(win.getByText('Enter an address that starts with https://.')).toBeVisible();
  await field('Token address').fill(`http://127.0.0.1:${SERVICE}/token`);
  await win.getByRole('button', { name: 'Save' }).click();
  await expect(win.getByText('Nobody has signed in yet.')).toBeVisible();

  // Refused at first; then allowed, and the window reports back by itself.
  const connect = async (button: string) => { const popup = page.waitForEvent('popup'); await win.getByRole('button', { name: button, exact: true }).click(); return popup; };
  allow = false;
  let popup = await connect('Connect');
  await expect(popup.getByText('The service refused: access_denied')).toBeVisible();
  await popup.close();
  allow = true;
  popup = await connect('Connect');
  await expect(popup.getByText('My service is connected as me@example.com.')).toBeVisible();
  await expect(popup).toHaveURL(`http://localhost:${PORT}/oauth/callback`); // the code is gone from the address
  await popup.close();
  await expect(win.getByText('Connected as me@example.com')).toBeVisible();
  await expect(field('Mailbox')).toHaveValue('me@example.com');
  await field('Mailbox').scrollIntoViewIfNeeded();

  // Somebody on another address of the same program pastes the address by hand.
  await page.goto(`http://127.0.0.1:${PORT}`);
  await page.getByLabel('Name').fill('admin');
  await page.getByRole('textbox', { name: 'Password' }).fill('correct horse battery');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.context().clearCookies({ domain: 'localhost' });
  await page.getByRole('navigation').getByRole('button', { name: 'Providers' }).click();
  await page.getByRole('row', { name: /My service/ }).click();
  popup = await connect('Connect again');
  await expect(popup.getByText("Copy this page's address")).toBeVisible();
  const address = popup.url();
  await popup.close();
  await field('Address after the sign-in').fill('http://localhost/');
  await win.getByRole('button', { name: 'Finish' }).click();
  await expect(win.getByText('Paste the whole address')).toBeVisible();
  await field('Address after the sign-in').fill(address);
  await win.getByRole('button', { name: 'Finish' }).click();
  await expect(field('Address after the sign-in')).toBeHidden();
  await page.keyboard.press('Escape');
  await expect(win).toBeHidden();

  expect(problems).toEqual([]);
});
