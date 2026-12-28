import { expect, test } from 'vitest';
import en from '../locales/en.json';
import { bytes, when } from './format';

test('sizes and times', () => {
  expect(bytes(12)).toContain('12');
  expect(bytes(1_500_000)).toContain('1.5');
  expect(when(1_000_000, 1_000_000 + 3 * 60_000)).toMatch(/3 minutes ago/);
});

test('texts keep to the style guide', () => {
  const all: string[] = [];
  const walk = (x: unknown) => { if (typeof x === 'string') all.push(x); else Object.values(x as object).forEach(walk); };
  walk(en);
  for (const s of all) expect(s).not.toMatch(/!|\b(please|oops)\b/i);
});
