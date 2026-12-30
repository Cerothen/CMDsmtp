import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import type { Server } from 'node:net';
import { fakeProvider, sendMail, signInFirst, startProgram, type Program } from './program';

const PORT = 18105, SMTP = 18106, PROVIDER = 18107, BASE = `http://127.0.0.1:${PORT}`;
let program: Program, provider: Server;
test.beforeAll(async () => { program = await startProgram(PORT, SMTP); provider = fakeProvider(PROVIDER, []); });
test.afterAll(async () => { provider?.close(); await program?.stop(); });

const PAGES = ['dashboard', 'mail/all', 'mail/queue', 'mail/captured', 'providers/all', 'providers/groups', 'providers/dkim', 'rules/routing', 'rules/transform', 'rules/test', 'clients/all', 'clients/waiting', 'clients/suppressions', 'listeners/all', 'listeners/certificates', 'notifications', 'settings/personal', 'settings/general', 'settings/sign-in', 'settings/tokens', 'settings/retention', 'settings/backups', 'settings/updates', 'statistics/traffic', 'statistics/providers', 'statistics/clients', 'statistics/rules', 'audit', 'help', 'help/providers'];
/** Pages with a button that opens an empty editor. */
const NEW: Record<string, string> = { 'providers/all': 'New provider', 'providers/groups': 'New failover group', 'providers/dkim': 'New DKIM key', 'rules/routing': 'New routing rule', 'rules/transform': 'New transform rule', 'clients/all': 'New client', 'clients/suppressions': 'Add addresses', 'listeners/all': 'New listener', 'listeners/certificates': 'New certificate', notifications: 'New channel', 'settings/tokens': 'New API token' };

const found = new Set<string>();
async function check(page: Page, where: string) {
  await page.waitForTimeout(250); // windows and tabs fade in, and half-faded text has too little contrast
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  for (const v of violations) for (const n of v.nodes.slice(0, 3)) found.add(`${where}: ${v.id} ${n.html.slice(0, 160)} ${(n.any[0]?.message ?? '').slice(0, 140)}`);
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  if (wide > 0) found.add(`${where}: ${wide} px too wide`);
}

test('names, contrast and width of every page and window', async ({ page, browser }) => {
  test.setTimeout(150_000);
  await signInFirst(page, BASE, program);
  await expect(page.getByRole('navigation')).toBeVisible();
  const make = async (path: string, data: object) => { const r = await page.request.post(`${BASE}/api/${path}`, { data }); expect(r.status(), await r.text()).toBe(200); return ((await r.json()) as { id: number }).id; };
  const up = await make('providers', { name: 'Up', enabled: true, default: true, host: '127.0.0.1', port: PROVIDER, tlsMode: 'none', maxConnections: 1 });
  await make('groups', { name: 'Both', providers: [up], switchAfter: 3, onPolicy: false });
  await make('clients', { name: 'Printer', state: 'approved', networks: ['127.0.0.1'], macs: ['00-1A-2B-3C-4D-5E'] });
  await make('clients', { name: 'Stranger', state: 'pending', networks: ['192.0.2.1'] });
  await make('dkim', { name: 'example.com', selector: 'cmdsmtp' });
  await make('routes', { name: 'Reports', enabled: true, conditions: { any: false, list: [{ field: 'subject', op: 'contains', value: 'report' }] }, destination: 'provider', providerId: up, uncertain: 'same' });
  await make('channels', { name: 'Hook', kind: 'webhook', enabled: true, key: 'http://127.0.0.1:1/x', events: ['provider'] });
  expect(await sendMail(SMTP, 'a@example.com', 'A report')).toMatch(/^250/);

  // Whoever lets strangers send has to type a word first.
  await page.getByRole('navigation').getByRole('button', { name: 'Clients' }).click();
  await page.getByRole('button', { name: 'New client' }).click();
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('World');
  await page.getByRole('combobox', { name: 'Addresses', exact: true }).fill('0.0.0.0/0');
  await page.getByRole('button', { name: 'Save' }).click();
  const ask = page.getByRole('dialog', { name: 'Let strangers send?' });
  await expect(ask.getByRole('button', { name: 'Save' })).toBeDisabled();
  await ask.getByRole('textbox').fill('open');
  await ask.getByRole('button', { name: 'Save' }).click();
  await expect(ask).toBeHidden();
  await page.getByRole('navigation').getByRole('button', { name: 'Dashboard' }).click();
  await expect(page.getByText('World may send from almost anywhere')).toBeVisible();

  // Three pages at once: a wide one with a dark theme, a phone with a light one, and a phone in German, which has the longest words.
  const state = await page.context().storageState();
  /** The theme and the language belong to the person, so each phone gets its own answer about them. */
  const phone = async (preferences: { theme: string; language: string }) => {
    const p = await (await browser.newContext({ viewport: { width: 390, height: 844 }, storageState: state })).newPage();
    await p.route('**/api/session', async (route) => { const r = await route.fetch(); await route.fulfill({ response: r, json: { ...(await r.json()), preferences } }); });
    return p;
  };
  const look = { theme: 'temple', language: '' };
  const small = await phone(look), german = await phone({ theme: 'midnight', language: 'de' });
  const visit = async (p: Page, how: string) => {
    for (const path of PAGES) {
      await p.goto(`${BASE}/${path}`);
      await expect(p.getByRole('heading', { level: 2 }).first()).toBeVisible();
      await expect(p.locator('.mantine-Loader-root')).toHaveCount(0);
      await check(p, `${how} ${path}`);
      if (!NEW[path]) continue;
      await p.getByRole('button', { name: NEW[path], exact: true }).first().click();
      await expect(p.getByRole('dialog')).toBeVisible();
      await check(p, `${how} ${path} window`);
    }
    await p.goto(`${BASE}/mail/all`);
    await p.getByText('A report').first().click();
    await expect(p.getByRole('dialog').getByText('Received', { exact: true })).toBeVisible();
    await check(p, `${how} mail window`);
    await p.getByRole('dialog').getByRole('button', { name: 'Test the current rules with this mail' }).click();
    await expect(p.getByRole('region', { name: 'Result 1' })).toBeVisible();
    await check(p, `${how} test window`);
    await p.goto(`${BASE}/providers/dkim`);
    await p.getByText('example.com').first().click();
    await expect(p.getByRole('dialog').getByLabel('Text', { exact: true })).toHaveValue(/^v=DKIM1; k=rsa; p=/);
    await check(p, `${how} key window`);
    await p.goto(`${BASE}/dashboard`);
    await p.getByRole('button', { name: 'Search', exact: true }).click();
    await p.getByRole('combobox', { name: 'Search', exact: true }).fill('mail');
    await check(p, `${how} search`);
  };
  const visitGerman = async () => {
    for (const path of PAGES) {
      await german.goto(`${BASE}/${path}`);
      await expect(german.locator('html')).toHaveAttribute('lang', 'de');
      await expect(german.getByRole('heading', { level: 2 }).first()).toBeVisible();
      await expect(german.locator('.mantine-Loader-root')).toHaveCount(0);
      await check(german, `German ${path}`);
    }
  };
  await Promise.all([visit(page, 'wide'), visit(small, 'phone'), visitGerman()]);
  for (look.theme of ['nightfall', 'marble', 'terracotta', 'dark', 'light', 'ember', 'graphite', 'forest', 'plum', 'paper', 'sky', 'sage', 'sand', 'rose']) {
    await small.goto(`${BASE}/dashboard`);
    await expect(small.getByRole('heading', { level: 2 }).first()).toBeVisible();
    await check(small, `${look.theme} dashboard`);
  }
  for (const p of [small, german]) await p.context().close();
  expect([...found]).toEqual([]);
});
