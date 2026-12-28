import { Alert, Button, Center, Fieldset, Group, Loader, NumberInput, PasswordInput, Select, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api, type Settings } from '../api/client';
import { t } from '../i18n';
import { info } from '../kit/parts';
import { failed, useForm } from '../kit/useForm';

export function SettingsPage() {
  const { data, error } = useQuery({ queryKey: ['settings'], queryFn: () => api<Settings>('GET', '/settings') });
  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  return <Stack maw={780}><Form start={data} /><Alerts /></Stack>;
}

function Form({ start }: { start: Settings }) {
  const { d, set, error, save, dirty, restart } = useForm(start);
  const submit = () => save.mutate(() => api<Settings>('PUT', '/settings', d).then((x) => { restart(x); return { id: 0 }; }));
  const number = (key: 'bodyDays' | 'logDays' | 'maxBodyMb' | 'suppressDays', name: string, max: number, suffix: string) => <NumberInput {...info(t(`settings.${name}`), t(`settings.${name}Hint`))} min={1} max={max} allowDecimal={false} suffix={suffix} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: Number(v) })} />;
  return (
    <Stack>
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
      <Fieldset legend={t('suppressions.title')}>
        <Stack gap="sm">
          <Switch label={t('settings.autoSuppress')} description={t('settings.autoSuppressHint')} checked={d.autoSuppress} onChange={(e) => set({ autoSuppress: e.currentTarget.checked })} />
          {d.autoSuppress && <SimpleGrid cols={{ base: 1, sm: 3 }}>{number('suppressDays', 'suppressDays', 3650, t('common.days'))}</SimpleGrid>}
        </Stack>
      </Fieldset>
      <Group justify="flex-end"><Button disabled={!dirty} loading={save.isPending} onClick={submit}>{t('common.save')}</Button></Group>
    </Stack>
  );
}

const KINDS = ['', 'ntfy', 'discord', 'slack', 'webhook'];

function Alerts() {
  const { data } = useQuery({ queryKey: ['alert'], queryFn: () => api<{ kind: string; urlSet: boolean }>('GET', '/alert') });
  return data ? <AlertForm start={data} /> : null;
}

/** Saved apart from the rest, since it is a credential. */
function AlertForm({ start }: { start: { kind: string; urlSet: boolean } }) {
  const { d, set, error, save, dirty, restart } = useForm({ kind: start.kind, url: '' });
  const test = useMutation({ mutationFn: () => api<{ ok: boolean; text: string }>('POST', '/alert/test'), onError: failed });
  const submit = () => save.mutate(() => api('PUT', '/alert', d).then(() => { restart({ kind: d.kind, url: '' }); return { id: 0 }; }));
  const kept = start.urlSet && start.kind === d.kind;
  return (
    <Fieldset legend={t('alerts.title')}>
      <Stack gap="sm">
        <Text size="sm" c="dimmed">{t('alerts.hint')}</Text>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Select label={t('alerts.kind')} allowDeselect={false} data={KINDS.map((value) => ({ value, label: t(`alerts.kinds.${value || 'none'}`) }))} value={d.kind} error={error('kind')} onChange={(kind) => { set({ kind: kind ?? '' }); test.reset(); }} />
          {d.kind && <PasswordInput label={t('alerts.url')} required={!kept} autoComplete="off" description={t(kept ? 'alerts.urlKept' : `alerts.urlHints.${d.kind}`)} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.url} error={error('url')} onChange={(e) => { set({ url: e.currentTarget.value }); test.reset(); }} />}
        </SimpleGrid>
        {test.data && <Alert color={test.data.ok ? 'green' : 'red'}>{test.data.ok ? t('alerts.testOk') : t('alerts.testFailed', { text: test.data.text })}</Alert>}
        <Group justify="flex-end">
          {start.kind && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={test.isPending} onClick={() => test.mutate()}>{t('alerts.test')}</Button>}
          <Button disabled={!dirty} loading={save.isPending} onClick={submit}>{t('alerts.save')}</Button>
        </Group>
      </Stack>
    </Fieldset>
  );
}
