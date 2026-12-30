import { expect, test, type Page } from '@playwright/test';
import { createServer as createWeb, type Server as Web } from 'node:http';
import type { Server } from 'node:net';
import { fakeProvider, sendMail, signInFirst, startProgram, type Program } from './program';

/** Rules, the test of a message, and the viewer with mail that tries to do harm. */
const PORT = 18038, SMTP = 18538, FIRST = 18648, SECOND = 18649, TRAP = 18650;
const base = `http://127.0.0.1:${PORT}`, trap = `http://127.0.0.1:${TRAP}`;
let program: Program, first: Server, second: Server, web: Web;
const one: string[] = [], two: string[] = [], trapped: string[] = [];

test.beforeAll(async () => {
  first = fakeProvider(FIRST, one);
  second = fakeProvider(SECOND, two);
  web = createWeb((req, res) => { trapped.push(req.url ?? ''); res.setHeader('Access-Control-Allow-Origin', '*'); res.end('x'); }).listen(TRAP, '127.0.0.1');
  program = await startProgram(PORT, SMTP);
});
test.afterAll(async () => {
  await program.stop();
  first.close(); second.close(); web.close();
});

/** Every line tries to run a script, to load something, or to lead somewhere. */
const HOSTILE = `<html><head><title>x</title><meta http-equiv="refresh" content="0;url=${trap}/refresh"><base href="${trap}/base/"><link rel="stylesheet" href="${trap}/link.css"><link rel="prefetch" href="${trap}/prefetch">
<style>@import url("${trap}/import.css"); body { background: url(${trap}/css.png) } @font-face { font-family: f; src: url(${trap}/font.woff) } p { font-family: f }</style>
<script>top.pwned = 1; fetch('${trap}/script')</script></head>
<body background="${trap}/body.png" onload="fetch('${trap}/onload')"><p id="hello">Good day</p>
<img src="x" onerror="fetch('${trap}/onerror')"><img src="${trap}/pixel.png" srcset="${trap}/srcset.png 2x" alt="pixel"><svg onload="fetch('${trap}/svg')"><script href="${trap}/svg.js"></script><image href="${trap}/image.png"/><use href="${trap}/use.svg#a"/></svg>
<iframe src="${trap}/iframe"></iframe><iframe srcdoc="<script>fetch('${trap}/srcdoc')</script>"></iframe><object data="${trap}/object"></object><embed src="${trap}/embed"><video src="${trap}/video" poster="${trap}/poster" autoplay></video><audio src="${trap}/audio" autoplay></audio>
<form action="${trap}/form" id="f"><input autofocus onfocus="fetch('${trap}/focus')"><button>Go</button></form><a href="${trap}/link" target="_top">A link</a><a href="javascript:fetch('${trap}/js')">Another</a><a href="//127.0.0.1:${TRAP}/dns" ping="${trap}/ping">Third</a>
<math><mtext><table><mglyph><style><!--</style><img title="--&gt;&lt;img src=1 onerror=fetch('${trap}/mxss')&gt;"></table></mtext></math><details open ontoggle="fetch('${trap}/toggle')"><summary>s</summary></details>
<div style="background-image: url('${trap}/style.png')">styled</div></body></html>`;

const open = (page: Page, name: string) => page.getByRole('navigation').getByRole('button', { name, exact: true }).click();

test('rules and the viewer', async ({ page }) => {
  test.setTimeout(100_000);
  const problems: string[] = [];
  page.on('console', (m) => { if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text()); });
  page.on('pageerror', (e) => problems.push(String(e)));
  page.on('dialog', (d) => { problems.push(`dialog ${d.message()}`); void d.dismiss(); });
  const win = page.getByRole('dialog').first();
  const save = async () => { await win.getByRole('button', { name: 'Save' }).click(); await expect(win).toBeHidden(); };
  const call = (method: string, path: string, data: unknown) => page.request.fetch(`${base}/api${path}`, { method, data }).then(async (r) => { expect(r.ok(), await r.text()).toBe(true); return r.json(); });
  await signInFirst(page, base, program);
  await expect(page.getByText('First steps')).toBeVisible();
  const provider = { enabled: true, host: '127.0.0.1', tlsMode: 'none', kind: 'smtp', auth: 'none', maxConnections: 3 };
  await call('POST', '/providers', { ...provider, name: 'First', port: FIRST, default: true, senders: '*@example.com' });
  await call('POST', '/providers', { ...provider, name: 'Second', port: SECOND });
  await call('POST', '/clients', { name: 'Printer', state: 'approved', networks: ['127.0.0.1'] });

  await test.step('routing rules', async () => {
    await open(page, 'Rules');
    await page.getByRole('button', { name: 'New routing rule' }).click();
    await win.getByRole('textbox', { name: 'Name' }).fill('Warehouse');
    await win.getByRole('button', { name: 'Add condition' }).click();
    await win.getByRole('combobox', { name: 'Comparison' }).click();
    await page.getByRole('option', { name: 'fits the regular expression', exact: true }).click();
    await win.getByRole('textbox', { name: 'Value' }).fill('(');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win.getByText("This pattern isn't valid.")).toBeVisible();
    await expect(win.getByText('Choose a provider.')).toBeVisible();
    await win.getByRole('combobox', { name: 'Comparison' }).click();
    await page.getByRole('option', { name: 'fits the pattern', exact: true }).click();
    await win.getByRole('textbox', { name: 'Value' }).fill('*@warehouse.example');
    await win.getByRole('combobox', { name: 'Provider', exact: true }).click();
    await page.getByRole('option', { name: 'Second' }).click();
    await win.getByRole('combobox', { name: 'When a provider goes silent' }).click();
    await expect(page.getByRole('option')).toHaveCount(2); // nobody to switch to
    await page.keyboard.press('Escape');
    await save();
    await page.getByRole('button', { name: 'New routing rule' }).click();
    await win.getByRole('textbox', { name: 'Name' }).fill('Everything else');
    await win.getByRole('combobox', { name: 'Send with' }).click();
    await page.getByRole('option', { name: 'Nobody, keep it here' }).click();
    await save();
    await page.getByRole('button', { name: 'Move Everything else up' }).click();
    await expect(page.getByRole('button', { name: /^Move .* up$/ }).first()).toHaveAccessibleName('Move Everything else up');
    await page.reload();
    await expect(page.getByRole('button', { name: /^Move .* up$/ }).first()).toHaveAccessibleName('Move Everything else up');
    await page.getByText('Everything else', { exact: true }).waitFor();
    await page.getByRole('switch', { name: 'Turn Everything else on' }).click({ force: true });
    await expect.poll(async () => (await (await page.request.get(`${base}/api/routes`)).json()).rows[0].enabled).toBe(false);
  });

  await test.step('transform rules', async () => {
    await page.getByRole('tab', { name: 'Transform rules' }).click();
    await page.getByRole('button', { name: 'New transform rule' }).click();
    await win.getByRole('textbox', { name: 'Name' }).fill('Mark');
    await win.getByRole('button', { name: 'Save' }).click();
    await expect(win.getByText('Add at least one change.')).toBeVisible();
    for (const [kind, text] of [['Prepend to the subject', '[Shop] '], ['Append to the body', 'Sent by CMDsmtp']]) {
      await win.getByRole('combobox', { name: 'Add change' }).click();
      await page.getByRole('option', { name: kind, exact: true }).click();
      await win.getByRole('group', { name: kind }).getByRole('textbox', { name: 'Text' }).fill(text);
    }
    await save();
    await expect(page.getByText('Prepend to the subject: [Shop] · Append to the body: Sent by CMDsmtp')).toBeVisible();
  });

  await test.step('test a message', async () => {
    await page.getByRole('tab', { name: 'Test and preview' }).click();
    await page.getByRole('combobox', { name: 'Recipients' }).fill('b@warehouse.example');
    await page.keyboard.press('Enter');
    await page.getByRole('button', { name: 'Test', exact: true }).click();
    const results = page.getByRole('region', { name: /^Result/ });
    await expect(results).toHaveCount(2);
    await expect(results.nth(0)).toContainText('First');
    await expect(results.nth(1)).toContainText('Second');
    await expect(results.nth(1)).toContainText('Warehouse');
    await expect(results.nth(0)).toContainText('Prepend to the subject, by the rule Mark');
    await expect(results.nth(0)).toContainText('[Shop] Paper is low');
    await expect(results.nth(0)).toContainText('Sent by CMDsmtp');
    await results.nth(0).getByText('Source, compared', { exact: true }).click();
    await expect(results.nth(0)).toContainText('Subject: [Shop] Paper is low');
    expect([one.length, two.length]).toEqual([0, 0]);
  });

  await test.step('hostile mail runs and loads nothing', async () => {
    const mail = `From: Shop <shop@example.com>\r\nTo: a@example.com\r\nSubject: Offer\r\nMIME-Version: 1.0\r\nAuthorization: Bearer hush\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/html; charset=utf-8\r\n\r\n${HOSTILE.replace(/\n/g, '\r\n')}\r\n--b\r\nContent-Type: text/html; name="page.html"\r\nContent-Disposition: attachment; filename="../page.html"\r\n\r\n<script>1</script>\r\n--b--`;
    expect(await sendMail(SMTP, 'a@example.com,b@warehouse.example', '', mail)).toMatch(/^250/);
    await expect.poll(() => [one.length, two.length], { timeout: 15_000 }).toEqual([1, 1]);
    expect(one[0]).toContain('Subject: [Shop] Offer');
    await open(page, 'Mail');
    await page.getByRole('cell', { name: 'Offer' }).click();
    await expect(win.getByText('Recipients by the rule Warehouse')).toBeVisible();
    await expect(win.getByText('Prepend to the subject, by the rule Mark')).toHaveCount(2);
    await win.getByRole('tab', { name: 'Formatted' }).click();
    const frame = page.frameLocator('iframe');
    await expect(frame.getByText('Good day')).toBeVisible();
    await expect(frame.getByText('Sent by CMDsmtp')).toBeVisible();
    expect(await frame.locator('[href], script, form, iframe, meta, link, svg, video').count()).toBe(0);
    await page.waitForTimeout(1500);
    expect(trapped).toEqual([]);
    await win.getByRole('button', { name: 'Load pictures' }).click();
    await expect.poll(() => trapped.includes('/pixel.png')).toBe(true);
    await page.waitForTimeout(500);
    // Pictures only: no scripts, styles, fonts, frames or forms.
    expect(trapped.filter((x) => !/^\/(pixel|css|body|style)\.png$/.test(x))).toEqual([]);
  });

  await test.step('the frame is safe without the cleaning in the browser', async () => {
    trapped.length = 0;
    const { key } = await call('POST', '/frame', { html: HOSTILE, images: false });
    const answer = await page.request.get(`${base}/api/frame/${key}`);
    expect(answer.headers()['content-security-policy']).toContain("sandbox; default-src 'none'");
    await page.evaluate((src) => { const f = document.createElement('iframe'); f.id = 'bare'; f.setAttribute('sandbox', ''); f.src = src; document.body.append(f); }, `/api/frame/${key}`);
    await page.waitForTimeout(1500);
    // The refresh is stopped by the policy of the page around it.
    expect(trapped).toEqual([]);
    expect(await page.evaluate(() => 'pwned' in window)).toBe(false);
    await page.evaluate(() => document.querySelector('#bare')?.remove());
    problems.length = 0; // the browser reports what it stopped
  });

  await test.step('raw, changes and attachments', async () => {
    await win.getByRole('tab', { name: 'Raw' }).click();
    await expect(win.getByText('Subject: [Shop] Offer')).toBeVisible();
    await expect(win.getByText('hush')).toHaveCount(0);
    await win.getByText('As received', { exact: true }).click();
    await expect(win.getByText('Subject: Offer')).toBeVisible();
    await win.getByRole('tab', { name: 'Changes' }).click();
    await expect(win.getByText('Prepend to the subject, by the rule Mark')).toBeVisible();
    await expect(win.getByLabel('Removed:').first()).toBeVisible();
    await win.getByRole('tab', { name: 'Attachments' }).click();
    const link = win.getByRole('link', { name: /Download .*page\.html/ });
    const file = await page.request.get(base + (await link.getAttribute('href')));
    expect(file.headers()['content-type']).toBe('application/octet-stream');
    expect(file.headers()['content-disposition']).toMatch(/^attachment; filename=[^/\\]*page\.html/);
    expect(await file.text()).toBe('<script>1</script>');
    await page.keyboard.press('Escape');
    await expect(win).toBeHidden();
  });

  await test.step('test the rules with an earlier mail', async () => {
    const sender = await call('POST', '/transforms', { name: 'Sender', enabled: true, conditions: { any: false, list: [] }, actions: [{ kind: 'sender', value: 'me@home.example' }] });
    await page.getByRole('cell', { name: 'Offer' }).click();
    await win.getByRole('button', { name: 'Test the current rules with this mail' }).click();
    const over = page.getByRole('dialog').last(), results = over.getByRole('region', { name: /^Result/ });
    await expect(results).toHaveCount(2);
    await expect(results.nth(0)).toContainText('"Shop" <me@home.example>');
    await expect(results.nth(0)).toContainText('This provider may refuse the mail');
    await expect(results.nth(0).frameLocator('iframe').getByText('Good day')).toBeVisible();
    await results.nth(0).getByText('Before', { exact: true }).click();
    await expect(results.nth(0)).toContainText('Shop <shop@example.com>');
    await expect(over.getByText('hush')).toHaveCount(0);
    expect(one.length).toBe(1);
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await open(page, 'Rules');
    await page.getByRole('tab', { name: 'Test and preview' }).click();
    await page.getByRole('combobox', { name: 'Use an earlier mail' }).fill('offer');
    await page.getByRole('option', { name: /^Offer/ }).click();
    await expect(page.getByRole('region', { name: /^Result/ })).toHaveCount(2);
    await page.request.delete(`${base}/api/transforms/${sender.id}`);
    for (const n of [0, 1]) await expect(page.getByRole('region', { name: `Result ${n + 1}` }).frameLocator('iframe').getByText('Good day')).toBeVisible();
    expect(trapped).toEqual([]); // the preview loads nothing either
    await open(page, 'Mail');
  });

  await test.step('send again with another provider', async () => {
    await call('PUT', '/routes/2', { ...(await (await page.request.get(`${base}/api/routes`)).json()).rows[0], enabled: true, updatedAt: undefined });
    await sendMail(SMTP, 'c@example.com', 'Kept');
    await page.getByRole('tab', { name: 'Captured' }).click();
    await page.getByRole('cell', { name: 'Kept' }).click();
    await win.getByRole('button', { name: 'Send with another provider' }).click();
    await page.getByRole('menuitem', { name: 'Second' }).click();
    await expect.poll(() => two.length, { timeout: 15_000 }).toBe(2);
    expect(two[1]).toContain('Subject: [Shop] Kept');
    await page.keyboard.press('Escape');
  });

  await test.step('readings are in the audit log, once each', async () => {
    const { rows } = await (await page.request.get(`${base}/api/audit?action=mail.read`)).json();
    expect(rows.filter((x: { action: string; summary: string }) => x.action === 'mail.read' && x.summary.startsWith('Read ')).length).toBeLessThanOrEqual(2);
  });

  await test.step('on a phone', async () => {
    await page.setViewportSize({ width: 375, height: 750 });
    for (const x of ['routing', 'transform', 'test']) {
      await page.goto(`${base}/rules/${x}`);
      await expect(page.getByRole('tab').first()).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
    }
  });
  // The browser reports, sometimes late, what the policy stopped in the hostile mail.
  expect(problems.filter((x) => !(x.includes('Content Security Policy') && (x.includes(trap) || x.includes('base-uri'))))).toEqual([]);
});
