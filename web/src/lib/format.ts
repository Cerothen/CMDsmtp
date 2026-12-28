const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
const full = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium' });

export const exact = (ms: number) => full.format(ms);
/** "3 minutes ago" for the last day, a date before that. */
export function when(ms: number, now = Date.now()) {
  const min = Math.round((ms - now) / 60_000);
  if (Math.abs(min) < 60) return relative.format(min, 'minute');
  if (Math.abs(min) < 24 * 60) return relative.format(Math.round(min / 60), 'hour');
  return exact(ms);
}
export function bytes(n: number) {
  const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) { n /= 1000; i++; }
  return new Intl.NumberFormat(undefined, { style: 'unit', unit: units[i], unitDisplay: i ? 'short' : 'long', maximumFractionDigits: n < 10 && i ? 1 : 0 }).format(n);
}
