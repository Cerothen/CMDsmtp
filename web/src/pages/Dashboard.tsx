import { Alert, Button, Card, Center, Group, Loader, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconAlertTriangle, IconCircle, IconCircleCheck } from '@tabler/icons-react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { api, useCan, useDashboard, type MailState } from '../api/client';
import { t } from '../i18n';
import { useEditor } from '../kit/EditorStack';
import { Bar, Line } from '../kit/parts';
import { bytes, exact, when } from '../lib/format';
import { useDecide } from './Clients';
import { Moment } from '../kit/ItemList';
import './Providers';

export function Dashboard() {
  const { data, error } = useDashboard();
  const nav = useNavigate();
  const editor = useEditor();
  const qc = useQueryClient();
  const decide = useDecide();
  const admin = useCan()('admin');
  const keyDone = useMutation({
    mutationFn: () => api('PUT', '/key-backup'),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['dashboard'] }),
    onError: (e) => notifications.show({ message: e.message, color: 'red' }),
  });
  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  const n = (...states: MailState[]) => states.reduce((sum, x) => sum + (data.counts[x] ?? 0), 0);
  const sent = n('sent'), failures = n('failed', 'dead-letter'), queue = n('queued', 'sending', 'deferred', 'held'), done = sent + failures;
  const go = (page: string, tab: string) => () => void nav({ to: '/$page/$tab', params: { page, tab } });
  const steps = [['provider', 'providers'], ['client', 'clients'], ['mail', 'mail']] as const;
  return (
    <Stack>
      {data.warnings.map((w) => (
        <Alert key={`${w.code} ${w.name}`} color={w.code === 'update_available' ? 'blue' : 'orange'} icon={<IconAlertTriangle size={18} />} title={t(`warning.${w.code}`, { name: w.name })}>
          <Stack gap="xs" align="flex-start">
            <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{t(`warning.${w.code}_text`, { file: data.masterKey, text: w.text })}</Text>
            {w.code === 'provider_sign_in' && <Button size="compact-sm" onClick={() => editor.open('provider', String(w.id))}>{t('common.open')}</Button>}
            {w.code === 'open_client' && <Button size="compact-sm" onClick={() => editor.open('client', String(w.id))}>{t('common.open')}</Button>}
            {w.code.startsWith('update_') && <Button size="compact-sm" onClick={go('settings', 'updates')}>{t('common.open')}</Button>}
            {w.code === 'key_not_backed_up' && <Button size="compact-sm" loading={keyDone.isPending} onClick={() => keyDone.mutate()}>{t('warning.key_done')}</Button>}
          </Stack>
        </Alert>
      ))}
      {data.waiting.length > 0 && (
        <Card withBorder>
          <Title order={5} mb="xs">{t('dashboard.waitingTitle')}</Title>
          <Stack gap="xs">
            {data.waiting.slice(0, 5).map((c) => (
              <Group key={c.id} justify="space-between" wrap="nowrap">
                <Text size="sm">{c.name}{c.lastSeenAt && <Text span inherit c="dimmed" title={exact(c.lastSeenAt)}> · {when(c.lastSeenAt)}</Text>}</Text>
                <Group gap="xs" wrap="nowrap">
                  <Button size="compact-sm" disabled={decide.isPending} onClick={() => decide.mutate({ ids: [c.id], state: 'approved' })}>{t('clients.approve')}</Button>
                  <Button size="compact-sm" variant="default" disabled={decide.isPending} onClick={() => decide.mutate({ ids: [c.id], state: 'denied' })}>{t('clients.deny')}</Button>
                </Group>
              </Group>
            ))}
          </Stack>
          {data.waiting.length > 5 && <Group mt="xs"><Button size="compact-xs" variant="subtle" onClick={go('clients', 'waiting')}>{t('dashboard.allWaiting', { n: data.waiting.length })}</Button></Group>}
        </Card>
      )}
      {admin && !Object.values(data.setup).every(Boolean) && (
        <Card withBorder>
          <Title order={5} mb="xs">{t('dashboard.steps')}</Title>
          <Stack gap="xs">
            {steps.map(([step, page]) => (
              <Group key={step} justify="space-between" wrap="nowrap">
                <Group gap="xs" wrap="nowrap">
                  {data.setup[step] ? <IconCircleCheck size={18} color="var(--mantine-color-green-6)" aria-label={t('dashboard.stepDone')} /> : <IconCircle size={18} color="var(--mantine-color-dimmed)" aria-hidden />}
                  <Text size="sm" c={data.setup[step] ? 'dimmed' : undefined}>{t(`dashboard.step.${step}`)}</Text>
                </Group>
                {!data.setup[step] && <Button size="compact-sm" variant="light" onClick={() => void nav({ to: '/$page', params: { page } })}>{t('common.open')}</Button>}
              </Group>
            ))}
          </Stack>
        </Card>
      )}
      <SimpleGrid cols={{ base: 1, xs: 3 }}>
        <Tile label={t('dashboard.sent')} value={sent} full={done} color="green" text={t('dashboard.ofDay', { n: sent, total: done })} />
        <Tile label={t('dashboard.inQueue')} value={queue} full={queue} color="blue" waiting={n('deferred', 'held')} text={[data.counts.held && t('dashboard.held', { n: data.counts.held }), data.counts.deferred && t('dashboard.trying', { n: data.counts.deferred })].filter(Boolean).join(', ') || t(queue ? 'mail.why.queued' : 'dashboard.quiet')} />
        <Tile label={t('dashboard.failed')} value={failures} full={done} color="red" text={t('dashboard.ofDay', { n: failures, total: done })} />
      </SimpleGrid>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Card withBorder>
          <Title order={5} mb="xs">{t('dashboard.system')}</Title>
          <Stack gap={6}>
            <Line label={t('dashboard.version')}>{data.version}</Line>
            <Line label={t('dashboard.running')}><Moment at={data.startedAt} /></Line>
            <Line label={t('dashboard.core')}>{bytes(data.sizes.core)}</Line>
            <Line label={t('dashboard.mail')}>{bytes(data.sizes.mail)}</Line>
          </Stack>
        </Card>
        {admin && <Card withBorder>
          <Title order={5} mb="xs">{t('dashboard.recent')}</Title>
          <Stack gap={6}>
            {data.recent.map((e) => <Line key={e.id} label={`${e.actor} · ${e.summary}`}><span title={exact(e.at)} style={{ whiteSpace: 'nowrap' }}>{when(e.at)}</span></Line>)}
          </Stack>
          <Group mt="xs"><Button size="compact-xs" variant="subtle" onClick={() => void nav({ to: '/$page', params: { page: 'audit' } })}>{t('dashboard.all')}</Button></Group>
        </Card>}
      </SimpleGrid>
    </Stack>
  );
}

const Tile = ({ label, value, full, color, text, waiting = 0 }: { label: string; value: number; full: number; color: string; text: string; waiting?: number }) => (
  <Card withBorder>
    <Text size="sm" c="dimmed">{label}</Text>
    <Title order={2}>{value}</Title>
    <Bar label={text} full={full} parts={[{ value: value - waiting, color }, { value: waiting, color: 'yellow' }]} />
    <Text size="xs" c="dimmed" mt={4}>{text}</Text>
  </Card>
);
