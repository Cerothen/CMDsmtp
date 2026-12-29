import { Alert, Button, Center, Fieldset, Group, Loader, NumberInput, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import type { ComponentType } from 'react';
import { api, type Settings } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from '../kit/Confirm';
import { info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { TagsField } from '../kit/TagsField';

const ORDER: ('label' | 'input' | 'description' | 'error')[] = ['label', 'input', 'description', 'error'];

export const General = () => <Load part={Relay} />;
export const Retention = () => <Load part={Keeping} />;

function Load({ part: Part }: { part: ComponentType<{ start: Settings }> }) {
  const { data, error } = useQuery({ queryKey: ['settings'], queryFn: () => api<Settings>('GET', '/settings') });
  if (!data) return error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>;
  return <Part start={data} />;
}

function useSettings(start: Settings) {
  const f = useForm(start), { d, set, error, save, dirty, restart } = f;
  const confirm = useConfirm();
  const submit = async () => {
    if (d.autoApprove && !start.autoApprove && !(await confirm({ title: t('settings.openTitle'), body: t('settings.autoApproveWarning'), confirmLabel: t('common.save'), danger: true, typed: t('clients.openWord') }))) return;
    save.mutate(() => api<Settings>('PUT', '/settings', d).then((x) => { restart(x); return { id: 0 }; }));
  };
  const number = (key: 'bodyDays' | 'logDays' | 'maxBodyMb' | 'suppressDays' | 'failedPerHour', name: string, max: number, suffix: string) => <NumberInput {...info(t(`settings.${name}`), t(`settings.${name}Hint`))} min={1} max={max} allowDecimal={false} suffix={suffix} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: Number(v) })} />;
  const button = <Group justify="flex-end"><Button disabled={!dirty} loading={save.isPending} onClick={() => void submit()}>{t('common.save')}</Button></Group>;
  return { ...f, number, button };
}

function Relay({ start }: { start: Settings }) {
  const { d, set, error, number, button } = useSettings(start);
  return (
    <Stack maw={780}>
      <Fieldset legend={t('settings.relay')}>
        <Stack gap="sm">
          <TextInput label={t('settings.hostname')} description={t('settings.hostnameHint')} inputWrapperOrder={ORDER} value={d.hostname} error={error('hostname')} onChange={(e) => set({ hostname: e.currentTarget.value })} />
          <Switch label={t('settings.autoApprove')} description={t('settings.autoApproveHint')} checked={d.autoApprove} onChange={(e) => set({ autoApprove: e.currentTarget.checked })} />
          {d.autoApprove && <Alert color="orange">{t('settings.autoApproveWarning')}</Alert>}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('suppressions.title')}>
        <Stack gap="sm">
          <Switch label={t('settings.autoSuppress')} description={t('settings.autoSuppressHint')} checked={d.autoSuppress} onChange={(e) => set({ autoSuppress: e.currentTarget.checked })} />
          {d.autoSuppress && <SimpleGrid cols={{ base: 1, sm: 3 }}>{number('suppressDays', 'suppressDays', 3650, t('common.days'))}</SimpleGrid>}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('page.notifications')}><SimpleGrid cols={{ base: 1, sm: 3 }}>{number('failedPerHour', 'failedPerHour', 100_000, '')}</SimpleGrid></Fieldset>
      <Fieldset legend={t('settings.metrics')}>
        <Stack gap="sm">
          <Switch label={t('settings.metricsOn')} description={t('settings.metricsHint')} checked={d.metrics} onChange={(e) => set({ metrics: e.currentTarget.checked })} />
          {d.metrics && <TagsField label={t('settings.metricsNetworks')} description={t('settings.metricsNetworksHint')} value={d.metricsNetworks} error={error('metricsNetworks')} onChange={(metricsNetworks) => set({ metricsNetworks })} />}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('settings.acme')}>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput {...info(t('settings.acmeEmail'), t('settings.acmeEmailHint'))} type="email" value={d.acmeEmail} error={error('acmeEmail')} onChange={(e) => set({ acmeEmail: e.currentTarget.value })} />
          <TextInput {...info(t('settings.acmeBind'), t('settings.acmeBindHint'), 'certificates.md#fetch-one-from-lets-encrypt')} value={d.acmeBind} error={error('acmeBind')} onChange={(e) => set({ acmeBind: e.currentTarget.value })} />
          <TextInput {...info(t('settings.acmeDirectory'), t('settings.acmeDirectoryHint'))} value={d.acmeDirectory} error={error('acmeDirectory')} onChange={(e) => set({ acmeDirectory: e.currentTarget.value })} />
        </SimpleGrid>
      </Fieldset>
      {button}
    </Stack>
  );
}

function Keeping({ start }: { start: Settings }) {
  const { number, button } = useSettings(start);
  return (
    <Stack maw={780}>
      <SimpleGrid cols={{ base: 1, sm: 3 }}>
        {number('bodyDays', 'bodyDays', 3650, t('common.days'))}
        {number('logDays', 'logDays', 3650, t('common.days'))}
        {number('maxBodyMb', 'maxBody', 200, t('common.megabytes'))}
      </SimpleGrid>
      <Text size="sm" c="dimmed">{t('settings.queueNote')}</Text>
      {button}
    </Stack>
  );
}
