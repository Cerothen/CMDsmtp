import { expect, test } from '@playwright/test';
import { signInFirst, startProgram, type Program } from './program';

const PORT = 18305, SMTP = 18306, BASE = `http://127.0.0.1:${PORT}`;
let program: Program;
test.beforeAll(async () => { program = await startProgram(PORT, SMTP); });
test.afterAll(async () => { await program?.stop(); });

test('help signed out, beside an editor and as a page', async ({ page }) => {
  await page.goto(BASE);
  await page.getByRole('link', { name: 'Help' }).click();
  const drawer = page.getByRole('dialog', { name: 'Help' });
  await expect(drawer.getByRole('heading', { name: 'Sign in', exact: true })).toBeVisible();
  await page.goto(`${BASE}/help/clients#limits`);
  await expect(page.getByRole('heading', { name: 'Limits' })).toBeInViewport();
  await page.getByRole('button', { name: 'Back' }).click();
  await signInFirst(page, BASE, program);
  await expect(page.getByRole('navigation')).toBeVisible();

  // The drawer lies over an editor, and Escape closes only the drawer.
  await page.goto(`${BASE}/providers/groups`);
  await page.getByRole('button', { name: 'New failover group' }).first().click();
  const name = page.getByRole('textbox', { name: 'Name', exact: true });
  await name.fill('Half done');
  await page.getByRole('dialog').getByRole('link', { name: 'Help' }).click();
  await expect(drawer.getByRole('heading', { name: 'Make a group' })).toBeInViewport();
  await drawer.getByRole('link', { name: 'routing rule' }).first().click();
  await expect(drawer.getByRole('heading', { name: 'Routing rules' })).toBeVisible();
  await drawer.getByRole('button', { name: 'Back' }).click();
  await expect(drawer.getByRole('heading', { name: 'Make a group' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  await expect(name).toHaveValue('Half done');

  await page.goto(`${BASE}/help`);
  await page.getByRole('searchbox', { name: 'Search the help' }).fill('fingerprint');
  await page.getByRole('link', { name: /Server and encryption/ }).click();
  await expect(page).toHaveURL(`${BASE}/help/providers#server-and-encryption`);
  await page.setViewportSize({ width: 390, height: 800 });
  await page.getByRole('button', { name: 'Contents' }).click();
  await page.getByRole('dialog').getByRole('link', { name: 'Backups' }).click();
  await expect(page.getByRole('heading', { name: 'Backups', exact: true })).toBeVisible();
});
