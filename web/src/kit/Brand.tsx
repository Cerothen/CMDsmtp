import { Group, Text } from '@mantine/core';
import { t } from '../i18n';

/** An envelope that is passed on. The same shapes are in public/icon.svg, with fixed colours. */
const Logo = () => (
  <svg width={26} height={26} viewBox="0 0 32 32" aria-hidden style={{ flex: 'none' }}>
    <path style={{ fill: 'light-dark(var(--mantine-primary-color-filled), var(--mantine-primary-color-3))' }} d="M5.5 6h21A3.5 3.5 0 0 1 30 9.5v.3l-14 8.4L2 9.8v-.3A3.5 3.5 0 0 1 5.5 6ZM2 13.2v9.3A3.5 3.5 0 0 0 5.5 26H15v-4.5Z" />
    <path fill="none" stroke="#ff8a5c" strokeWidth={2.75} strokeLinecap="round" strokeLinejoin="round" d="M18.5 22.5H29m-3.5-4 4 4-4 4" />
  </svg>
);

export const Brand = () => <Group gap={8} wrap="nowrap"><Logo /><Text fw={600} ff="heading" fz={22}>{t('app')}</Text></Group>;
