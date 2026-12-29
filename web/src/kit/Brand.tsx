import { Group, Text } from '@mantine/core';
import { t } from '../i18n';

/** An envelope whose lower half is the arrow that passes it on. The same shapes are in public/icon.svg, with fixed colours. */
const Logo = () => (
  <svg width={26} height={26} viewBox="0 0 32 32" aria-hidden style={{ flex: 'none' }}>
    <path style={{ fill: 'light-dark(var(--mantine-primary-color-filled), var(--mantine-primary-color-3))' }} d="M5.5 3.5h21A3.5 3.5 0 0 1 30 7v.3l-14 8.4L2 7.3V7a3.5 3.5 0 0 1 3.5-3.5Z" />
    <path fill="none" stroke="#ff8a5c" strokeWidth={2.75} strokeLinecap="round" strokeLinejoin="round" d="M3.4 12.5V20a3 3 0 0 0 3 3H29m-4.5-4.5L29 23l-4.5 4.5" />
  </svg>
);

export const Brand = () => <Group gap={8} wrap="nowrap"><Logo /><Text fw={600} ff="heading" fz={22}>{t('app')}</Text></Group>;
