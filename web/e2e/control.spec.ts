import { expect, test, type Locator, type Page } from '@playwright/test';
import type { Server } from 'node:net';
import { fakeProvider, sendMail, signInFirst, startProgram, type Program } from './program';

/** Failover, capture, limits and the suppression list, set up by hand in the browser. */
const PORT = 18037, SMTP = 18537, FIRST = 18637, SECOND = 18638;
const base = `http://127.0.0.1:${PORT}`;
let program: Program, first: Server, second: Server;
const one: string[] = [], two: string[] = [];

test.beforeAll(async () => {
  first = fakeProvider(FIRST, one, (line) => (line.startsWith('MAIL') ? '550 5.4.5 Daily limit reached' : ''));
  second = fakeProvider(SECOND, two, (line) => (line.includes('GONE') ? '550 5.1.1 No such user' : ''));
  program = await startProgram(PORT, SMTP);
});
test.afterAll(async () => {
  await program.stop();
  first.close();
  second.close();
});

const field = (win: Locator, name: string) => win.getByRole('textbox', { name, exact: true });
const open = (page: Page, name: string) => page.getByRole('navigation').getByRole('button', { name, exact: true }).click();
const save = async (win: Locator) => { await win.getByRole('button', { name: 'Save' }).click(); await expect(win).toBeHidden(); };

test('failover, capture and suppression', async ({ page }) => {
  test.setTimeout(90_000);
  const problems: string[] = [];
  page.on('console', (m) => { if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text()); });
  page.on('pageerror', (e) => problems.push(String(e)));
  const win = page.getByRole('dialog').first();
  await signInFirst(page, base, program);
  await expect(page.getByText('First steps')).toBeVisible();

  await test.step('a group of two providers', async () => {
    await open(page, 'Providers');
    for (const [name, port] of [['Second', SECOND], ['First', FIRST]] as const) {
      await page.getByRole('button', { name: 'New provider' }).click();
      await field(win, 'Name').fill(name);
      await win.getByText('No sign-in', { exact: true }).click();
      await win.getByText('None', { exact: true }).click();
      await field(win, 'Port').fill(String(port));
      await field(win, 'Server name').fill('127.0.0.1');
      await save(win);
    }
    await page.getByRole('tab', { name: 'Failover groups' }).click();
    await page.getByRole('button', { name: 'New failover group' }).click();
    await field(win, 'Name').fill('Everything');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win.getByText('Add at least one provider.').first()).toBeVisible();
    for (const name of ['Second', 'First']) {
      await win.getByRole('button', { name: 'Add provider' }).click();
      await page.getByRole('menuitem', { name }).click();
    }
    await win.getByRole('button', { name: 'Move First up' }).click();
    await expect(win.getByRole('button', { name: 'Move First up' })).toBeDisabled();
    await save(win);
    await expect(page.getByRole('row', { name: /Everything/ })).toContainText('First, Second');
  });

  await test.step('the second one helps', async () => {
    expect(await sendMail(SMTP, 'you@example.com', 'Hello')).toMatch(/^451/);
    await open(page, 'Dashboard');
    await page.getByRole('button', { name: 'Approve' }).click();
    await expect(page.getByText('Waiting for your answer')).toBeHidden();
    expect(await sendMail(SMTP, 'you@example.com', 'By the second')).toMatch(/^250/);
    await expect.poll(() => two.length).toBe(1);
    expect(one).toHaveLength(0);
    await open(page, 'Mail');
    await page.getByRole('row', { name: /By the second/ }).click();
    await win.getByRole('tab', { name: 'Attempts' }).click();
    await expect(win.getByText('550 5.4.5 Daily limit reached').first()).toBeVisible();
    await page.keyboard.press('Escape');
  });

  await test.step('suppression list', async () => {
    expect(await sendMail(SMTP, 'gone@example.com', 'Nobody there')).toMatch(/^250/);
    await open(page, 'Clients');
    await page.getByRole('tab', { name: 'Suppression list' }).click();
    await expect(page.getByRole('row', { name: /gone@example\.com/ })).toContainText('No such user');
    await page.getByRole('button', { name: 'Add addresses' }).click();
    await field(win, 'Addresses').fill('nonsense');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win.getByText(/One of these is no email address/).first()).toBeVisible();
    await field(win, 'Addresses').fill('@closed.example, a@example.com');
    await save(win);
    await expect(page.getByRole('row', { name: /@closed\.example/ })).toBeVisible();
    expect(await sendMail(SMTP, 'x@closed.example', 'Closed')).toMatch(/^250/);
    await open(page, 'Mail');
    await expect(page.getByRole('row', { name: /x@closed\.example/ })).toContainText('Failed');
  });

  await test.step('capture and limits', async () => {
    await open(page, 'Clients');
    await page.getByRole('row', { name: /127\.0\.0\.1/ }).click();
    await win.getByRole('switch', { name: 'Capture instead of sending' }).check();
    await field(win, 'Per minute').fill('100');
    await field(win, 'In 24 hours').fill('4');
    await win.getByRole('textbox', { name: 'Certificates' }).fill('AB:'.repeat(31) + 'AB');
    await save(win);
    expect(await sendMail(SMTP, 'you@example.com', 'Only a test')).toMatch(/^250/);
    expect(await sendMail(SMTP, 'you@example.com', 'Too many')).toMatch(/^451 4\.7\.0/);
    await open(page, 'Mail');
    await page.getByRole('tab', { name: 'Captured' }).click();
    await page.getByRole('row', { name: /Only a test/ }).click();
    expect(two).toHaveLength(1);
    await win.getByRole('button', { name: 'Send now' }).click();
    await expect.poll(() => two.length).toBe(2);
    await page.keyboard.press('Escape');
  });

  await test.step('listener and phone', async () => {
    await open(page, 'Listeners');
    await page.getByRole('row', { name: /Main/ }).click();
    await win.getByRole('radiogroup', { name: 'Client certificate' }).getByText('Required').click();
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win.getByText(/nobody gets around it/).first()).toBeVisible();
    await win.getByRole('radiogroup', { name: 'Client certificate' }).getByText('Possible').click();
    await win.getByRole('combobox', { name: 'Trusted proxies' }).fill('10.0.0.5');
    await page.keyboard.press('Enter');
    await save(win);
    await page.setViewportSize({ width: 390, height: 800 });
    await page.goto(`${base}/providers/groups`);
    await page.getByText('Everything').click();
    await expect(win.getByRole('button', { name: 'Move Second up' })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  });
  expect(problems).toEqual([]);
});
