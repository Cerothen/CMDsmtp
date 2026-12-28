import { Alert, Button, Center, Fieldset, Group, Loader, NumberInput, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { api, type Settings } from '../api/client';
import { t } from '../i18n';
import { info } from '../kit/parts';
import { useForm } from '../kit/useForm';

export function SettingsPage() {
  const { data, error } = useQuery({ queryKey: ['settings'], queryFn: () => api<Settings>('GET', '/settings') });
  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  return <Form start={data} />;
}

function Form({ start }: { start: Settings }) {
  const { d, set, error, save, dirty, restart } = useForm(start);
  const submit = () => save.mutate(() => api<Settings>('PUT', '/settings', d).then((x) => { restart(x); return { id: 0 }; }));
  const number = (key: 'bodyDays' | 'logDays' | 'maxBodyMb', name: string, max: number, suffix: string) => <NumberInput {...info(t(`settings.${name}`), t(`settings.${name}Hint`))} min={1} max={max} allowDecimal={false} suffix={suffix} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: Number(v) })} />;
  return (
    <Stack maw={780}>
      <Fieldset legend={t('settings.relay')}>
        <Stack gap="sm">
          <TextInput label={t('settings.hostname')} description={t('settings.hostnameHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.hostname} error={error('hostname')} onChange={(e) => set({ hostname: e.currentTarget.value })} />
          <Switch label={t('settings.autoApprove')} description={t('settings.autoApproveHint')} checked={d.autoApprove} onChange={(e) => set({ autoApprove: e.currentTarget.checked })} />
          {d.autoApprove && <Alert color="orange">{t('settings.autoApproveWarning')}</Alert>}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('settings.retention')}>
        <Stack gap="sm">
          <SimpleGrid cols={{ base: 1, sm: 3 }}>
            {number('bodyDays', 'bodyDays', 3650, t('common.days'))}
            {number('logDays', 'logDays', 3650, t('common.days'))}
            {number('maxBodyMb', 'maxBody', 200, t('common.megabytes'))}
          </SimpleGrid>
          <Text size="sm" c="dimmed">{t('settings.queueNote')}</Text>
        </Stack>
      </Fieldset>
      <Group justify="flex-end"><Button disabled={!dirty} loading={save.isPending} onClick={submit}>{t('common.save')}</Button></Group>
    </Stack>
  );
}
