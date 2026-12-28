import { expect, type Page } from '@playwright/test';
import { spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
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
