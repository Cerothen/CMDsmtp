import i18next from 'i18next';
import { useSyncExternalStore } from 'react';
import en from './locales/en.json';

/** The languages under their own names. */
export const LANGUAGES = [{ id: 'en', name: 'English' }, { id: 'fr', name: 'Français' }, { id: 'de', name: 'Deutsch' }, { id: 'it', name: 'Italiano' }];
/** English is always there, the others are fetched when somebody wants them. */
const loaders: Record<string, () => Promise<{ default: object }>> = {
  fr: () => import('./locales/fr.json'),
  de: () => import('./locales/de.json'),
  it: () => import('./locales/it.json'),
};

void i18next.init({ lng: 'en', fallbackLng: 'en', initAsync: false, resources: { en: { translation: en } }, interpolation: { escapeValue: false } });

/** Every visible text comes from locales/*.json. */
export const t = (key: string, values?: Record<string, unknown>) => i18next.t(key, { ...values });
/** Marks a key in lists that are made before the language is known; show it with t. */
export const tk = <K extends string>(key: K): K => key;
export const list = (key: string) => i18next.t(key, { returnObjects: true }) as unknown as string[];
export const known = (key: string) => i18next.exists(key);

const theirs = () => globalThis.navigator?.languages ?? [];
export const language = () => i18next.language;
/** For dates and numbers: the browser's region if it speaks the chosen language, such as en-CA. */
export const locale = () => theirs().find((l) => l.slice(0, 2) === language()) ?? language();

/** The browser keeps the choice too, so that the page starts in the right language. '' is the browser's own. */
export const rememberedLanguage = () => localStorage.getItem('language') ?? '';
let latest = 0;
export async function setLanguage(wanted: string) {
  const turn = ++latest;
  localStorage.setItem('language', wanted);
  const next = [wanted, ...theirs()].map((l) => l.slice(0, 2)).find((l) => l === 'en' || l in loaders) ?? 'en';
  if (next !== 'en' && !i18next.hasResourceBundle(next, 'translation')) i18next.addResourceBundle(next, 'translation', (await loaders[next]()).default);
  if (turn !== latest) return;
  if (next !== language()) await i18next.changeLanguage(next);
  document.documentElement.lang = next;
}
const subscribe = (changed: () => void) => { i18next.on('languageChanged', changed); return () => i18next.off('languageChanged', changed); };
export const useLanguage = () => useSyncExternalStore(subscribe, language);
