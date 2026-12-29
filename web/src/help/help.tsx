import { ActionIcon, Button, Drawer, Group, Text } from '@mantine/core';
import { IconArrowLeft, IconExternalLink, IconHelpCircle } from '@tabler/icons-react';
import { createContext, useContext, useMemo, useState, type MouseEvent, type ReactNode } from 'react';
import { t } from '../i18n';
import { helpHref, target, type Target } from './docs';
import { useEscape } from './escape';
import { HelpDoc, plainClick } from './HelpDoc';

const Ctx = createContext<{ show: (to: string) => void }>({ show: () => {} });
/** useHelp().show('projects.md#tasks') slides an article out. */
export const useHelp = () => useContext(Ctx);

/** The slide-out. Around the whole app, so that it lies over pages and editors. */
export function HelpProvider({ children }: { children: ReactNode }) {
  const [seen, setSeen] = useState<Target[]>([]);
  const [opened, setOpened] = useState(false);
  const now = seen.at(-1);
  useEscape(opened, () => setOpened(false));
  const api = useMemo(() => ({ show: (to: string) => { setSeen([target(to)]); setOpened(true); } }), []);
  return (
    <Ctx.Provider value={api}>
      {children}
      <Drawer opened={opened} onClose={() => setOpened(false)} position="right" size="lg" closeButtonProps={{ 'aria-label': t('common.close') }} closeOnEscape={false} zIndex={900} overlayProps={{ backgroundOpacity: 0.25 }}
        title={
          <Group gap="xs">
            {seen.length > 1 && <ActionIcon variant="subtle" aria-label={t('common.back')} onClick={() => setSeen((s) => s.slice(0, -1))}><IconArrowLeft size={18} /></ActionIcon>}
            <Text fw={600}>{t('common.help')}</Text>
            {now && <Button component="a" href={helpHref(now)} target="_blank" size="compact-sm" variant="subtle" rightSection={<IconExternalLink size={14} />}>{t('guide.newTab')}</Button>}
          </Group>
        }>
        {now && <HelpDoc {...now} onOpen={(to) => setSeen((s) => [...s, to])} />}
      </Drawer>
    </Ctx.Provider>
  );
}

/** Slides out the article about this place. `icon`: only the question mark, for window headers. */
export function HelpLink({ to, icon }: { to: string; icon?: boolean }) {
  const { show } = useHelp();
  const go = { href: helpHref(target(to)), onClick: (e: MouseEvent) => { if (plainClick(e)) { e.preventDefault(); show(to); } } };
  return icon
    ? <ActionIcon component="a" variant="subtle" aria-label={t('common.help')} title={t('common.help')} {...go}><IconHelpCircle size={18} /></ActionIcon>
    : <Button component="a" variant="subtle" size="compact-sm" leftSection={<IconHelpCircle size={16} />} style={{ flexShrink: 0 }} {...go}>{t('common.help')}</Button>;
}
