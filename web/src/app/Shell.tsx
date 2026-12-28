import { ActionIcon, AppShell, Avatar, Breadcrumbs, Burger, Button, Drawer, Group, Menu, Modal, NavLink, ScrollArea, Stack, Tabs, Text, Title } from '@mantine/core';
import { useDisclosure, useDocumentTitle } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconCheck, IconHelpCircle, IconKey, IconLogout, IconPalette } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { Outlet, useNavigate, useParams } from '@tanstack/react-router';
import { api, ApiError, setSession, useCan, useSession } from '../api/client';
import { known, list, t } from '../i18n';
import { Brand } from '../kit/Brand';
import { EditorStack } from '../kit/EditorStack';
import { useLive } from './live';
import { PasswordForm } from './PasswordForm';
import { useTheme } from './theme';
import { THEMES } from './themes';
import { pageById, tree } from './tree';

export function Shell() {
  const [open, { toggle, close }] = useDisclosure(false);
  const nav = useNavigate();
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const page = pageById(at.page ?? 'dashboard');
  const crumbs = [page?.label, page?.tabs?.find((x) => x.id === at.tab)?.label].filter((x) => !!x);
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
            const pages = g.pages.filter((p) => can(p.perm));
            return pages.length > 0 && (
              <div key={g.id}>
                {g.label && <Text size="xs" c="dimmed" tt="uppercase" px="sm" pt="sm" pb={4}>{g.label}</Text>}
                {pages.map((p) => <NavLink key={p.id} component="button" label={p.label} leftSection={<p.icon size={18} />} active={page?.id === p.id} onClick={() => { close(); void nav({ to: '/$page', params: { page: p.id } }); }} />)}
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
  const { user = '', role } = useSession().data ?? {};
  const { theme, set, preview } = useTheme();
  const [password, { open, close }] = useDisclosure(false);
  const failed = (e: ApiError) => void notifications.show({ message: e.message, color: 'red' });
  const choose = (id: string) => {
    set(id);
    api('PUT', '/preferences', { theme: id }).then(() => qc.invalidateQueries({ queryKey: ['session'] })).catch(failed);
  };
  const signOut = () => api('DELETE', '/session').then(() => setSession(qc, null)).catch(failed);
  return (
    <>
      <Menu position="bottom-end" onClose={() => preview(null)}>
        <Menu.Target><ActionIcon variant="subtle" aria-label={t('common.account')}><Avatar size="sm" radius="xl">{user.slice(0, 1).toUpperCase()}</Avatar></ActionIcon></Menu.Target>
        <Menu.Dropdown>
          <Menu.Label>{user}{role && ` · ${t(`role.${role}`)}`}</Menu.Label>
          <Menu.Sub onChange={(o) => { if (!o) preview(null); }}>
            <Menu.Sub.Target><Menu.Sub.Item leftSection={<IconPalette size={14} />}>{t('account.theme')}</Menu.Sub.Item></Menu.Sub.Target>
            <Menu.Sub.Dropdown mah={360} style={{ overflowY: 'auto' }}>
              {/* The whole app wears a theme while it is pointed at. */}
              {THEMES.map((x) => <Menu.Item key={x.id} aria-current={x.id === theme || undefined} rightSection={x.id === theme && <IconCheck size={14} />} onMouseEnter={() => preview(x.id)} onFocus={() => preview(x.id)} onClick={() => { preview(null); choose(x.id); }}>{x.name}</Menu.Item>)}
            </Menu.Sub.Dropdown>
          </Menu.Sub>
          {/* Everybody else signs in elsewhere. */}
          {role === 'superuser' && <Menu.Item leftSection={<IconKey size={14} />} onClick={open}>{t('account.password')}</Menu.Item>}
          <Menu.Item leftSection={<IconLogout size={14} />} onClick={() => void signOut()}>{t('account.signOut')}</Menu.Item>
        </Menu.Dropdown>
      </Menu>
      <Modal opened={password} onClose={close} title={t('password.title')} centered closeButtonProps={{ 'aria-label': t('common.close') }}><PasswordForm onDone={close} onCancel={close} /></Modal>
    </>
  );
}

/** A page of the tree: title, help and tabs. */
export function PageView() {
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const nav = useNavigate();
  const [help, { open, close }] = useDisclosure(false);
  const page = pageById(at.page ?? '');
  const can = useCan();
  if (!page || !can(page.perm)) return <Title order={3}>{t('common.notFound')}</Title>;
  const tabs = (page.tabs ?? []).filter((x) => can(x.perm));
  const tab = tabs.find((x) => x.id === at.tab) ?? tabs[0];
  const Body = tab?.render ?? page.render;
  return (
    <Stack>
      <Group justify="space-between" wrap="nowrap">
        <Title order={2}>{page.label}</Title>
        {known(`help.${page.id}`) && <Button variant="subtle" size="compact-sm" leftSection={<IconHelpCircle size={16} />} onClick={open}>{t('common.help')}</Button>}
      </Group>
      {tab && (
        <Tabs value={tab.id} onChange={(v) => v && void nav({ to: '/$page/$tab', params: { page: page.id, tab: v } })}>
          <Tabs.List style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>{tabs.map((x) => <Tabs.Tab key={x.id} value={x.id}>{x.label}</Tabs.Tab>)}</Tabs.List>
        </Tabs>
      )}
      {Body && <Body key={tab?.id} />}
      <Drawer opened={help} onClose={close} position="right" zIndex={900} title={page.label} closeButtonProps={{ 'aria-label': t('common.close') }}>
        <Stack gap="sm">{list(`help.${page.id}`).map((x) => <Text key={x} size="sm">{x}</Text>)}</Stack>
      </Drawer>
    </Stack>
  );
}
