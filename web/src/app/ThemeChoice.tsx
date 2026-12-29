import { Button, Input, Menu } from '@mantine/core';
import { IconCheck, IconPalette } from '@tabler/icons-react';
import { useId } from 'react';
import { t } from '../i18n';
import { usePreferences } from './preferences';
import { useTheme } from './theme';
import { themeById, THEMES } from './themes';

/** The whole app wears a theme while it is pointed at. */
export function ThemeChoice() {
  const { theme, preview } = useTheme();
  const { choose } = usePreferences();
  const id = useId();
  return (
    <Input.Wrapper label={t('account.theme')} labelProps={{ htmlFor: id }}>
      <Menu position="bottom-start" onClose={() => preview(null)}>
        <Menu.Target><Button id={id} variant="default" fullWidth justify="flex-start" leftSection={<IconPalette size={16} />} aria-label={`${t('account.theme')}: ${themeById(theme).name}`}>{themeById(theme).name}</Button></Menu.Target>
        <Menu.Dropdown mah={360} style={{ overflowY: 'auto' }}>
          {THEMES.map((x) => <Menu.Item key={x.id} aria-current={x.id === theme || undefined} rightSection={x.id === theme && <IconCheck size={14} />} onMouseEnter={() => preview(x.id)} onFocus={() => preview(x.id)} onClick={() => { preview(null); choose({ theme: x.id }); }}>{x.name}</Menu.Item>)}
        </Menu.Dropdown>
      </Menu>
    </Input.Wrapper>
  );
}
