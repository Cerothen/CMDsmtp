import { ActionIcon, AppShell, Avatar, Breadcrumbs, Burger, Button, Drawer, Group, Menu, NavLink, ScrollArea, Stack, Tabs, Text, Title } from '@mantine/core';
import { useDisclosure, useDocumentTitle } from '@mantine/hooks';
import { IconHelpCircle, IconLogout, IconUserCog } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { Outlet, useNavigate, useParams } from '@tanstack/react-router';
import { api, setSession, useCan, useSession } from '../api/client';
import { known, list, t } from '../i18n';
import { Brand } from '../kit/Brand';
import { EditorStack } from '../kit/EditorStack';
import { failed } from '../kit/useForm';
import { useLive } from './live';
import { pageById, shown, tabsFor, tree } from './tree';

export function Shell() {
  const [open, { toggle, close }] = useDisclosure(false);
  const nav = useNavigate();
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const page = pageById(at.page ?? 'dashboard');
  const crumbs = [page?.label, page?.tabs?.find((x) => x.id === at.tab)?.label].filter((x) => !!x).map((x) => t(x!));
  useDocumentTitle([...crumbs].reverse().concat(t('app')).join(' · '));
  useLive();
  const can = useCan();
  return (
    <AppShell header={{ height: 52 }} navbar={{ width: 230, breakpoint: 'sm', collapsed: { mobile: !open } }} padding="md" styles={{ main: { background: 'var(--app-page)' } }}>
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
            <Burger opened={open} onClick={toggle} hiddenFrom="sm" size="sm" aria-label={t('common.menu')} />
            <Group visibleFrom="sm" w={206}><Brand /></Group>
            <Breadcrumbs>{crumbs.map((c, i) => <Text key={c} size="sm" fw={i === crumbs.length - 1 ? 600 : undefined}>{c}</Text>)}</Breadcrumbs>
          </Group>
          <AccountMenu />
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <ScrollArea>
          {tree.map((g) => {
            const pages = g.pages.filter((p) => shown(p, can));
            return pages.length > 0 && (
              <div key={g.id}>
                {g.label && <Text size="xs" c="dimmed" tt="uppercase" px="sm" pt="sm" pb={4}>{t(g.label)}</Text>}
                {pages.map((p) => <NavLink key={p.id} component="button" label={t(p.label)} leftSection={<p.icon size={18} />} active={page?.id === p.id} onClick={() => { close(); void nav({ to: '/$page', params: { page: p.id } }); }} />)}
              </div>
            );
          })}
        </ScrollArea>
      </AppShell.Navbar>
      <AppShell.Main><EditorStack><Outlet /></EditorStack></AppShell.Main>
    </AppShell>
  );
}

function AccountMenu() {
  const qc = useQueryClient();
  const nav = useNavigate();
  const { user = '', role } = useSession().data ?? {};
  const signOut = () => api('DELETE', '/session').then(() => setSession(qc, null)).catch(failed);
  return (
    <Menu position="bottom-end">
      <Menu.Target><ActionIcon variant="subtle" aria-label={t('common.account')}><Avatar size="sm" radius="xl">{user.slice(0, 1).toUpperCase()}</Avatar></ActionIcon></Menu.Target>
      <Menu.Dropdown>
        <Menu.Label>{user}{role && ` · ${t(`role.${role}`)}`}</Menu.Label>
        <Menu.Item leftSection={<IconUserCog size={14} />} onClick={() => void nav({ to: '/$page/$tab', params: { page: 'settings', tab: 'personal' } })}>{t('account.settings')}</Menu.Item>
        <Menu.Item leftSection={<IconLogout size={14} />} onClick={() => void signOut()}>{t('account.signOut')}</Menu.Item>
      </Menu.Dropdown>
    </Menu>
  );
}

/** A page of the tree: title, help and tabs. */
export function PageView() {
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const nav = useNavigate();
  const [help, { open, close }] = useDisclosure(false);
  const page = pageById(at.page ?? '');
  const can = useCan();
  if (!page || !shown(page, can)) return <Title order={3}>{t('common.notFound')}</Title>;
  const tabs = tabsFor(page, can);
  const tab = tabs.find((x) => x.id === at.tab) ?? tabs[0];
  const Body = tab?.render ?? page.render;
  return (
    <Stack>
      <Group justify="space-between" wrap="nowrap">
        <Title order={2}>{t(page.label)}</Title>
        {known(`help.${page.id}`) && <Button variant="subtle" size="compact-sm" leftSection={<IconHelpCircle size={16} />} onClick={open}>{t('common.help')}</Button>}
      </Group>
      {tab && (
        <Tabs value={tab.id} onChange={(v) => v && void nav({ to: '/$page/$tab', params: { page: page.id, tab: v } })}>
          <Tabs.List style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>{tabs.map((x) => <Tabs.Tab key={x.id} value={x.id}>{t(x.label)}</Tabs.Tab>)}</Tabs.List>
        </Tabs>
      )}
      {Body && <Body key={tab?.id} />}
      <Drawer opened={help} onClose={close} position="right" zIndex={900} title={t(page.label)} closeButtonProps={{ 'aria-label': t('common.close') }}>
        <Stack gap="sm">{list(`help.${page.id}`).map((x) => <Text key={x} size="sm">{x}</Text>)}</Stack>
      </Drawer>
    </Stack>
  );
}
