import { Alert, Anchor, Badge, Button, Card, Center, Code, Fieldset, Group, Loader, Select, Spoiler, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef } from 'react';
import { api, useCan, type Release, type UpdateData } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from '../kit/Confirm';
import { exact, when } from '../lib/format';
import { Option } from '../kit/Option';

const KEY = ['updates'];
const ORDER: ('label' | 'input' | 'description' | 'error')[] = ['label', 'input', 'description', 'error'];
/** Where a command installs the update. */
const COMMANDS: Record<string, string> = { no_permission: 'sudo cmdsmtp update', package: 'sudo cmdsmtp update', capability: 'sudo ./cmdsmtp update' };

/** Settings > Updates: this version, newer ones, and when to install them. */
export function Updates() {
  const qc = useQueryClient(), confirm = useConfirm(), own = useCan()('own');
  const { data, error } = useQuery({ queryKey: KEY, queryFn: () => api<UpdateData>('GET', '/updates'), refetchInterval: (q) => (q.state.data?.state.installing ? 2_000 : false) });
  const done = { onSuccess: (r: UpdateData) => { qc.setQueryData(KEY, r); void qc.invalidateQueries({ queryKey: ['dashboard'] }); }, onError: (e: Error) => { notifications.show({ message: e.message, color: 'red' }); void qc.invalidateQueries({ queryKey: KEY }); } };
  const save = useMutation({ mutationFn: (s: UpdateData['settings']) => api<UpdateData>('PUT', '/updates', s), ...done });
  const check = useMutation({ mutationFn: () => api<UpdateData>('POST', '/updates/check'), ...done });
  const install = useMutation({ mutationFn: (version: string) => api<UpdateData>('POST', '/updates/install', { version }), ...done });
  // The program that answers now is another one, so this page is out of date too.
  const first = useRef<string>(undefined);
  const current = data?.state.current;
  useEffect(() => { if (current && first.current && current !== first.current) location.reload(); first.current ??= current; }, [current]);

  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  const { state: u, settings: s } = data;
  const possible = u.install.how !== 'hand', reason = u.install.reason ?? 'no_permission';
  const others = u.releases.filter((r) => r.version !== u.latest?.version || !u.available);
  const start = async (version: string) => {
    if (await confirm({ title: t('updates.installTitle', { version }), body: t('updates.installText'), confirmLabel: t('updates.install') })) install.mutate(version);
  };
  return (
    <Stack maw={780}>
      <Fieldset legend={t('dashboard.version')}>
        <Stack gap="sm">
          <Group justify="space-between">
            <Group gap="xs">
              <Text fw={600}>{u.current}</Text>
              {u.available ? <Badge variant="light" color="blue">{t('updates.available')}</Badge> : u.latest && !u.checkError && reason !== 'development' && <Badge variant="light" color="green">{t('updates.newest')}</Badge>}
            </Group>
            <Group gap="xs">
              <Button variant="light" loading={check.isPending} disabled={!!u.installing} onClick={() => check.mutate()}>{t('updates.check')}</Button>
              {own && possible && u.available && <Button loading={install.isPending || !!u.installing} onClick={() => void start(u.latest!.version)}>{t('updates.installVersion', { version: u.latest!.version })}</Button>}
            </Group>
          </Group>
          <Text size="xs" c="dimmed" title={u.checkedAt ? exact(u.checkedAt) : undefined}>{u.checkedAt ? t('updates.checked', { time: when(u.checkedAt) }) : t('updates.neverChecked')}</Text>
          {u.installing && <Alert color="blue" title={t('updates.installing', { version: u.installing })}>{t('updates.installingText')}</Alert>}
          {u.installError && <Alert color="red" title={t('updates.failed')} style={{ overflowWrap: 'anywhere' }}>{u.installError}</Alert>}
          {u.noReleases && <Alert color="blue">{t('updates.noReleases')}</Alert>}
          {u.checkError && <Alert color="orange" title={t('updates.checkFailed')} style={{ overflowWrap: 'anywhere' }}>{u.checkError}</Alert>}
          {!possible && <Alert color="blue"><Stack gap="xs">{t(`updates.hand.${reason}`)}{COMMANDS[reason] && <Code block>{COMMANDS[reason]}</Code>}</Stack></Alert>}
          {u.available && <Notes r={u.latest!} />}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('updates.when')} disabled={!own}>
        <Stack gap="sm">
          <Option id="updates.mode"><Select label={t('updates.mode')} description={t(`updates.modeHint.${s.mode}`)} inputWrapperOrder={ORDER} allowDeselect={false} value={s.mode} data={(['off', 'notify', 'auto'] as const).map((value) => ({ value, label: t(`updates.modes.${value}`) }))} onChange={(mode) => save.mutate({ ...s, mode: mode as typeof s.mode })} /></Option>
          <Option id="updates.previews"><Switch label={t('updates.previews')} description={t('updates.previewsHint')} checked={s.previews} onChange={(e) => save.mutate({ ...s, previews: e.currentTarget.checked })} /></Option>
        </Stack>
      </Fieldset>
      {others.length > 0 && <Fieldset legend={t('updates.releases')}><Stack gap="sm">{others.map((r) => <Notes key={r.version} r={r} mine={r.version === u.current} />)}</Stack></Fieldset>}
    </Stack>
  );
}

const Notes = ({ r, mine }: { r: Release; mine?: boolean }) => (
  <Card withBorder padding="sm">
    <Group gap="xs" mb="xs">
      <Anchor href={r.url} target="_blank" rel="noreferrer" fw={600} size="sm">{r.version}</Anchor>
      <Text size="xs" c="dimmed">{exact(Date.parse(r.published))}</Text>
      {r.preview && <Badge size="sm" tt="none" variant="light" color="gray">{t('updates.preview')}</Badge>}
      {mine && <Badge size="sm" tt="none" variant="light" color="green">{t('updates.installed')}</Badge>}
    </Group>
    <Spoiler maxHeight={120} showLabel={t('updates.more')} hideLabel={t('updates.less')}><Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{r.notes.trim() || t('updates.noNotes')}</Text></Spoiler>
  </Card>
);
