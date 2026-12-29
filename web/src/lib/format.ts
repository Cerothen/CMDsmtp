import { locale } from '../i18n';

/** Makes a formatter once for each language. */
function perLocale<T>(make: (l: string) => T) {
  const made = new Map<string, T>();
  return () => { const l = locale(); if (!made.has(l)) made.set(l, make(l)); return made.get(l)!; };
}
const relative = perLocale((l) => new Intl.RelativeTimeFormat(l, { numeric: 'auto' }));
const full = perLocale((l) => new Intl.DateTimeFormat(l, { dateStyle: 'medium', timeStyle: 'medium' }));
const date = perLocale((l) => new Intl.DateTimeFormat(l, { dateStyle: 'medium' }));
const hours = perLocale((l) => new Intl.DateTimeFormat(l, { dateStyle: 'medium', timeStyle: 'short' }));
const whole = perLocale((l) => new Intl.NumberFormat(l));
const tenths = perLocale((l) => new Intl.NumberFormat(l, { minimumFractionDigits: 1, maximumFractionDigits: 1 }));

export const exact = (ms: number) => full().format(ms);
export const day = (ms: number) => date().format(ms);
export const hour = (ms: number) => hours().format(ms);
export const number = (n: number) => whole().format(n);
/** Milliseconds as seconds with one decimal, without the unit. */
export const seconds = (ms: number) => tenths().format(ms / 1000);
/** "3 minutes ago" for the last day, a date before that. */
export function when(ms: number, now = Date.now()) {
  const min = Math.round((ms - now) / 60_000);
  if (Math.abs(min) < 60) return relative().format(min, 'minute');
  if (Math.abs(min) < 24 * 60) return relative().format(Math.round(min / 60), 'hour');
  return exact(ms);
}
export function bytes(n: number) {
  const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) { n /= 1000; i++; }
  return new Intl.NumberFormat(locale(), { style: 'unit', unit: units[i], unitDisplay: i ? 'short' : 'long', maximumFractionDigits: n < 10 && i ? 1 : 0 }).format(n);
}
