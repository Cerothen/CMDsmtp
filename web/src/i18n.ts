import i18next from 'i18next';
import en from './locales/en.json';

void i18next.init({ lng: 'en', fallbackLng: 'en', initAsync: false, resources: { en: { translation: en } }, interpolation: { escapeValue: false } });

/** Every visible text comes from locales/en.json. */
export const t = (key: string, values?: Record<string, unknown>) => i18next.t(key, { ...values });
export const list = (key: string) => i18next.t(key, { returnObjects: true }) as unknown as string[];
export const known = (key: string) => i18next.exists(key);
