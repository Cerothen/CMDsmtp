import { Alert, Button, Card, Center, Group, Loader, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconAlertTriangle } from '@tabler/icons-react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { api, useDashboard } from '../api/client';
import { t } from '../i18n';
import { Line } from '../kit/parts';
import { bytes, exact, when } from '../lib/format';

export function Dashboard() {
  const { data, error } = useDashboard();
  const nav = useNavigate();
  const qc = useQueryClient();
  const keyDone = useMutation({
    mutationFn: () => api('PUT', '/key-backup'),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['dashboard'] }),
    onError: (e) => notifications.show({ message: e.message, color: 'red' }),
  });
  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  return (
    <Stack>
      {data.warnings.map((w) => (
        <Alert key={w.code} color="orange" icon={<IconAlertTriangle size={18} />} title={t(`warning.${w.code}`)}>
          <Stack gap="xs" align="flex-start">
            <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{t(`warning.${w.code}_text`, { file: data.masterKey })}</Text>
            {w.code === 'key_not_backed_up' && <Button size="compact-sm" loading={keyDone.isPending} onClick={() => keyDone.mutate()}>{t('warning.key_done')}</Button>}
          </Stack>
        </Alert>
      ))}
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Card withBorder>
          <Title order={5} mb="xs">{t('dashboard.system')}</Title>
          <Stack gap={6}>
            <Line label={t('dashboard.version')}>{data.version}</Line>
            <Line label={t('dashboard.running')}><span title={exact(data.startedAt)}>{when(data.startedAt)}</span></Line>
            <Line label={t('dashboard.core')}>{bytes(data.sizes.core)}</Line>
            <Line label={t('dashboard.mail')}>{bytes(data.sizes.mail)}</Line>
          </Stack>
        </Card>
        <Card withBorder>
          <Title order={5} mb="xs">{t('dashboard.recent')}</Title>
          <Stack gap={6}>
            {data.recent.map((e) => <Line key={e.id} label={`${e.actor} · ${e.summary}`}><span title={exact(e.at)}>{when(e.at)}</span></Line>)}
          </Stack>
          <Group mt="xs"><Button size="compact-xs" variant="subtle" onClick={() => void nav({ to: '/$page', params: { page: 'audit' } })}>{t('dashboard.all')}</Button></Group>
        </Card>
      </SimpleGrid>
    </Stack>
  );
}
