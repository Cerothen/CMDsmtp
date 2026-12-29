import { expect, test, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

/** Runs the real program (CMDSMTP=path, default ../cmdsmtp) with an empty data folder. */
const PORT = 18025;
const base = `http://127.0.0.1:${PORT}`;
const next = 'correct horse battery';
let dir: string, server: ChildProcess;

test.describe.configure({ mode: 'serial' });
test.beforeAll(async () => {
  dir = mkdtempSync(join(tmpdir(), 'cmdsmtp-'));
  server = spawn(process.env.CMDSMTP ?? '../cmdsmtp', ['--data-dir', dir, '--ui-bind', `127.0.0.1:${PORT}`, '--smtp-bind', '127.0.0.1:0'], { stdio: 'ignore' });
  await expect.poll(() => fetch(`${base}/healthz`).then((r) => r.status, () => 0), { timeout: 15_000 }).toBe(200);
});
test.afterAll(async () => {
  const ended = new Promise((r) => server.once('exit', r));
  server.kill();
  await ended;
  rmSync(dir, { recursive: true, force: true });
});

const watch = (page: Page) => {
  const problems: string[] = [];
  page.on('console', (m) => { if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text()); });
  page.on('pageerror', (e) => problems.push(String(e)));
  return problems;
};
const signIn = async (page: Page, password: string) => {
  await page.goto(base);
  await page.getByLabel('Name').fill('admin');
  await page.getByRole('textbox', { name: 'Password' }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
};

test('from the first start to the dashboard', async ({ page }) => {
  const problems = watch(page);
  await signIn(page, 'wrong');
  await expect(page.getByRole('alert')).toContainText('The name or the password is wrong.');
  await signIn(page, readFileSync(join(dir, 'initial-password.txt'), 'utf8').trim());
  await expect(page.getByRole('heading', { name: 'Choose a password' })).toBeVisible();
  await page.getByLabel('Current password').fill(readFileSync(join(dir, 'initial-password.txt'), 'utf8').trim());
  await page.getByLabel('New password', { exact: true }).fill('short');
  await page.getByLabel('New password again').fill('short');
  await page.getByRole('button', { name: 'Change password' }).click();
  await expect(page.getByText('Use at least 12 characters.')).toBeVisible();
  await page.getByLabel('New password', { exact: true }).fill(next);
  await page.getByLabel('New password again').fill(next);
  await page.getByRole('button', { name: 'Change password' }).click();

  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  // Midnight is the default on every device; this browser prefers light.
  await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', 'dark');
  await expect(page.locator('main')).toHaveCSS('background-color', 'rgb(11, 16, 32)');
  await page.getByRole('button', { name: 'I have a copy' }).click();
  await expect(page.getByText('Copy the master key to a safe place')).toBeHidden();
  // Arrives over the live connection, without a reload.
  await expect(page.getByText('Confirmed a copy of the master key')).toBeVisible();
  expect(problems).toEqual([]);
});

test('audit log, help, theme and phone', async ({ page }) => {
  const problems = watch(page);
  await signIn(page, next);
  await page.getByRole('button', { name: 'Audit log', exact: true }).click();
  await expect(page).toHaveURL(`${base}/audit`);
  await expect(page.getByRole('cell', { name: 'Changed the password' })).toBeVisible();
  await page.getByRole('textbox', { name: 'Search' }).fill('nothing like this');
  await expect(page.getByText('Nothing here yet.')).toBeVisible();
  await page.getByRole('textbox', { name: 'Search' }).fill('');
  await expect(page.getByRole('cell', { name: 'Changed the password' })).toBeVisible();
  await page.getByRole('main').getByRole('link', { name: 'Help' }).click();
  await expect(page.getByRole('dialog')).toContainText('Every sign-in');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toBeHidden();

  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('menuitem', { name: 'Personal settings' }).click();
  await page.getByRole('button', { name: 'Theme: Midnight' }).click();
  await page.getByRole('menuitem', { name: 'Temple' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', 'light');
  await page.getByRole('combobox', { name: 'Language' }).click();
  await page.getByRole('option', { name: 'Deutsch' }).click();
  await expect(page.getByRole('heading', { name: 'Einstellungen' })).toBeVisible();
  await page.reload();
  await expect(page.locator('main')).toHaveCSS('background-color', 'rgb(248, 244, 233)');
  await expect(page.locator('html')).toHaveAttribute('lang', 'de');
  await page.getByRole('combobox', { name: 'Sprache' }).click();
  await page.getByRole('option', { name: 'Wie der Browser' }).click();
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();
  await page.goto(`${base}/audit`);

  await page.setViewportSize({ width: 390, height: 800 });
  await expect(page.getByRole('cell')).toHaveCount(0);
  await expect(page.getByText('Changed the password').first()).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.goto(`${base}/nowhere`);
  await expect(page.getByText('Page not found')).toBeVisible();
  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('menuitem', { name: 'Sign out' }).click();
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  expect(problems).toEqual([]);
});
