import { Group, Text } from '@mantine/core';
import { IconTerminal2 } from '@tabler/icons-react';
import { t } from '../i18n';

/** Stands in until the app has a logo of its own. */
export const Brand = () => <Group gap={8} wrap="nowrap"><IconTerminal2 size={26} color="var(--mantine-primary-color-filled)" aria-hidden /><Text fw={600} ff="heading" fz={22}>{t('app')}</Text></Group>;
