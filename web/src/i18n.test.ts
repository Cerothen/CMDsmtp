import { expect, it } from 'vitest';
import { language, setLanguage, t } from './i18n';
import { bytes, exact } from './lib/format';

const files = import.meta.glob('./locales/*.json', { import: 'default', eager: true }) as Record<string, object>;
const code = Object.values(import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.*'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>).join('\n');
const flat = (o: object, p = ''): [string, string][] => Object.entries(o).flatMap(([k, v]) => (typeof v === 'string' ? [[p + k, v] as [string, string]] : flat(v as object, `${p}${k}.`)));
const all = Object.fromEntries(Object.entries(files).map(([f, o]) => [f.slice(10, -5), new Map(flat(o))]));
const plain = (k: string) => k.replace(/_(one|other)$/, '').replace(/(\.\d+)+$/, '');
const en = [...all.en.keys()];
const holes = (s = '') => [...s.matchAll(/{{(\w+)}}/g)].map((m) => m[1]).sort().join();

/** Whole keys, also those chosen by a condition such as t(on ? 'common.on' : 'common.off'). */
const written = new Set([...code.matchAll(/'([a-zA-Z]+(?:\.\w+)+|app|empty)'/g)].map((m) => m[1]));
/** `mail.states.${state}` stands for every text that fits. */
const patterns = [...new Set([...code.matchAll(/`((?:[a-zA-Z]+\.[\w.]*)?\$\{[^`\n]*\}[\w.]*)`/g)].map((m) => m[1]))]
  .map((x) => x.replace(/\$\{(?:[^{}]|\{[^{}]*\})*\}/g, '\0')).filter((x) => /[a-zA-Z]/.test(x) && x.includes('.') && !/\s/.test(x))
  .map((x) => new RegExp(`^${x.split('\0').map((y) => y.replaceAll('.', '\\.')).join('.+')}$`));

it('has a text for every key in the code', () => {
  const keys = new Set(en.map(plain));
  const asked = [...code.matchAll(/\b(?:t|tk|list|known)\(\s*'([\w.]+)'/g)].map((m) => m[1]);
  expect(asked.filter((k) => !keys.has(k))).toEqual([]);
});
it('has no text that nobody uses', () => expect(en.map(plain).filter((k) => !written.has(k) && !patterns.some((p) => p.test(k)))).toEqual([]));
it.each(['fr', 'de', 'it'])('%s has the same keys and placeholders as English', (l) => {
  const wanted = en.filter((k) => !k.startsWith('help.'));
  expect([...all[l].keys()].sort()).toEqual([...wanted].sort());
  expect(wanted.filter((k) => holes(all[l].get(k)) !== holes(all.en.get(k)))).toEqual([]);
});
it('changes texts, dates and numbers together', async () => {
  const kept = new Map<string, string>();
  Object.assign(globalThis, { localStorage: { setItem: (k: string, v: string) => kept.set(k, v) }, document: { documentElement: {} } });
  await setLanguage('de');
  expect([language(), t('common.save'), bytes(1_500_000), kept.get('language')]).toEqual(['de', 'Speichern', '1,5 MB', 'de']);
  expect(exact(Date.UTC(2026, 11, 29, 12))).toContain('29.12.2026');
  await setLanguage('en');
  expect(t('providers.deleteTitle', { count: 2 })).toBe('Delete 2 providers?');
});
