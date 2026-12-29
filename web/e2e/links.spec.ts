import { expect, test, type Locator, type Page } from '@playwright/test';
import { signInFirst, startProgram, type Program } from './program';

/** Making, opening and finding linked items without leaving an editor. */
const PORT = 18205, SMTP = 18206, BASE = `http://127.0.0.1:${PORT}`;
let program: Program;
test.beforeAll(async () => { program = await startProgram(PORT, SMTP); });
test.afterAll(async () => { await program?.stop(); });

const name = (win: Locator) => win.getByRole('textbox', { name: 'Name', exact: true });
const choose = async (page: Page, win: Locator, box: string, option: string) => { await win.getByRole('combobox', { name: box, exact: true }).click(); await page.getByRole('option', { name: option, exact: true }).click(); };

test('a rule, its group and its provider in one go', async ({ page }) => {
  await signInFirst(page, BASE, program);
  await expect(page.getByRole('navigation')).toBeVisible();
  await page.goto(`${BASE}/rules/routing`);
  await page.getByRole('button', { name: 'New routing rule' }).first().click();
  const rule = page.getByRole('dialog').filter({ has: page.getByRole('group', { name: 'Destination' }) });
  await name(rule).fill('Reports');
  await choose(page, rule, 'Send with', 'A failover group');
  await rule.getByRole('button', { name: 'New', exact: true }).click();
  const group = page.getByRole('dialog').filter({ has: page.getByRole('button', { name: 'Add provider' }) });
  await name(group).fill('Both');
  await group.getByRole('button', { name: 'Add provider' }).click();
  await page.getByRole('menuitem', { name: 'Create a new one' }).click();
  const provider = page.getByRole('dialog').filter({ has: page.getByRole('textbox', { name: 'Server name' }) });
  await expect(provider.getByText('Both')).toBeVisible(); // the way back
  await name(provider).fill('Up');
  await provider.getByText('No sign-in', { exact: true }).click();
  await provider.getByText('None', { exact: true }).click();
  await provider.getByRole('textbox', { name: 'Server name' }).fill('127.0.0.1');
  await provider.getByRole('button', { name: 'Save' }).click();
  await expect(group.getByRole('button', { name: 'Open Up' })).toBeVisible();
  await group.getByRole('button', { name: 'Save' }).click();
  await expect(rule.getByRole('combobox', { name: 'Failover group' })).toHaveValue('Both');
  await rule.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByText('Goes to the failover group Both')).toBeVisible();

  // Used by: from the provider to the group, and in the question before deleting.
  await page.goto(`${BASE}/providers/all`);
  await page.getByRole('button', { name: 'Used by 1 item' }).click();
  await page.getByRole('button', { name: 'Both' }).click();
  await expect(name(page.getByRole('dialog'))).toHaveValue('Both');
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await expect(page.getByRole('dialog', { name: 'Delete 1 provider?' })).toContainText('Both (Failover groups)');
  await page.getByRole('button', { name: 'Cancel' }).click();

  // Operators choose, but can't open or make what only admins may change.
  await page.route('**/api/session', async (route) => { const r = await route.fetch(), s = await r.json(); await route.fulfill({ response: r, json: { ...s, role: 'operator', can: s.can.filter((x: string) => !['admin', 'own'].includes(x)) } }); });
  await page.goto(`${BASE}/rules/routing`);
  await page.getByRole('button', { name: /^Reports/ }).click();
  await expect(rule.getByRole('combobox', { name: 'Failover group' })).toHaveValue('Both');
  await expect(rule.getByRole('button', { name: /^(New|Open Both)$/ })).toHaveCount(0);
});
