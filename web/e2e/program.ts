import { expect, type Page } from '@playwright/test';
import { spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { connect, createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

export interface Program { password: string; stop: () => Promise<void> }

/** Runs the real program (CMDSMTP=path, default ../cmdsmtp) with an empty data folder. */
export async function startProgram(web: number, smtp: number): Promise<Program> {
  const dir = mkdtempSync(join(tmpdir(), 'cmdsmtp-'));
  const run = spawn(process.env.CMDSMTP ?? '../cmdsmtp', ['--data-dir', dir, '--ui-bind', `127.0.0.1:${web}`, '--smtp-bind', `127.0.0.1:${smtp}`], { stdio: 'ignore' });
  await expect.poll(() => fetch(`http://127.0.0.1:${web}/healthz`).then((r) => r.status, () => 0), { timeout: 15_000 }).toBe(200);
  return {
    password: readFileSync(join(dir, 'initial-password.txt'), 'utf8').trim(),
    stop: async () => {
      const ended = new Promise((r) => run.once('exit', r));
      run.kill();
      await ended;
      rmSync(dir, { recursive: true, force: true });
    },
  };
}

export async function signInFirst(page: Page, base: string, program: Program) {
  await page.goto(base);
  await page.getByLabel('Name').fill('admin');
  await page.getByRole('textbox', { name: 'Password' }).fill(program.password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.getByLabel('Current password').fill(program.password);
  await page.getByLabel('New password', { exact: true }).fill('correct horse battery');
  await page.getByLabel('New password again').fill('correct horse battery');
  await page.getByRole('button', { name: 'Change password' }).click();
}

/** Takes every mail, unless `answer` has something else to say to a line in capitals. */
export const fakeProvider = (port: number, arrived: string[], answer: (line: string) => string = () => '') => createServer((c) => {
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
      const own = answer(line);
      if (own) c.write(`${own}\r\n`); else if (line === 'DATA') { data = true; c.write('354 go\r\n'); } else if (line === 'QUIT') c.end('221 bye\r\n'); else c.write('250 ok\r\n');
    }
  });
}).listen(port, '127.0.0.1');

/** Sends a mail and returns the last answer. */
export const sendMail = (port: number, to: string, subject: string, content = `From: Printer <printer@example.com>\r\nTo: ${to}\r\nSubject: ${subject}\r\n\r\nPaper is low.`) => new Promise<string>((done, fail) => {
  const say = ['EHLO printer', 'MAIL FROM:<printer@example.com>', ...to.split(',').map((x) => `RCPT TO:<${x}>`), 'DATA', `${content}\r\n.`];
  const c = connect(port, '127.0.0.1');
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
