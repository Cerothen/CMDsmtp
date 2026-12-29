import { expect, test } from '@playwright/test';
import { signInFirst, startProgram, type Program } from './program';

const PORT = 18405, SMTP = 18406, BASE = `http://127.0.0.1:${PORT}`;
let program: Program;
test.beforeAll(async () => { program = await startProgram(PORT, SMTP); });
test.afterAll(async () => { await program?.stop(); });

test('Ctrl+K finds settings, fields, items and help', async ({ page }) => {
  await signInFirst(page, BASE, program);
  await expect(page.getByRole('navigation')).toBeVisible();
  const made = await page.request.post(`${BASE}/api/providers`, { data: { name: 'Post office', enabled: true, default: true, host: 'smtp.example.com', port: 587, tlsMode: 'starttls', maxConnections: 1 } });
  expect(made.status()).toBe(200);
  const box = page.getByRole('combobox', { name: 'Search', exact: true });
  const find = async (text: string, name: RegExp) => { await page.keyboard.press('Control+k'); await box.fill(text); await expect(page.getByRole('option').first()).toHaveAccessibleName(name); await page.keyboard.press('Enter'); };

  await find('prometheus', /^Offer metrics for Prometheus/);
  await expect(page).toHaveURL(`${BASE}/settings/general#settings.metricsOn`);
  await expect(page.getByRole('switch', { name: /Offer metrics/ })).toBeFocused();

  await find('server na', /^Server name/); // a field of an item: which one?
  await expect(page.getByText('In which one?')).toBeVisible();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('textbox', { name: 'Server name' })).toBeFocused();
  await expect(page.getByRole('textbox', { name: 'Server name' })).toHaveValue('smtp.example.com');

  await find('post', /^Post office/); // also over an open editor
  await expect(page.getByRole('dialog')).toHaveCount(2);
  await page.keyboard.press('Control+k');
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();
  await expect(page.getByRole('dialog')).toHaveCount(2);
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await find('new rout', /^New routing rule/);
  await expect(page.getByRole('dialog', { name: '' }).getByRole('heading', { name: 'New routing rule' })).toBeVisible();
  await page.keyboard.press('Escape');

  await page.setViewportSize({ width: 390, height: 800 });
  await page.getByRole('button', { name: 'Search', exact: true }).click();
  await box.fill('goes silent');
  await page.getByRole('option', { name: /Help › Routing rules/ }).first().click();
  await expect(page.getByRole('dialog', { name: 'Help' }).getByRole('heading', { name: 'When a provider goes silent' })).toBeInViewport();

  // Viewers find only what they may open.
  await page.route('**/api/session', async (route) => { const r = await route.fetch(); await route.fulfill({ response: r, json: { ...(await r.json()), role: 'viewer', can: ['view', 'person'] } }); });
  await page.goto(BASE);
  await page.getByRole('button', { name: 'Search', exact: true }).click();
  await expect(page.getByRole('option')).toHaveText([/^Dashboard/, /^Mail/, /^Settings/, /^Statistics/, /^Help/]);
});
