import { Alert, Button, Center, Fieldset, Group, Loader, NumberInput, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import type { ComponentType } from 'react';
import { api, type Settings } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from '../kit/Confirm';
import { info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { TagsField } from '../kit/TagsField';
import { Option } from '../kit/Option';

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
          <Option id="settings.hostname"><TextInput label={t('settings.hostname')} description={t('settings.hostnameHint')} inputWrapperOrder={ORDER} value={d.hostname} error={error('hostname')} onChange={(e) => set({ hostname: e.currentTarget.value })} /></Option>
          <Option id="settings.autoApprove"><Switch label={t('settings.autoApprove')} description={t('settings.autoApproveHint')} checked={d.autoApprove} onChange={(e) => set({ autoApprove: e.currentTarget.checked })} /></Option>
          {d.autoApprove && <Alert color="orange">{t('settings.autoApproveWarning')}</Alert>}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('suppressions.title')}>
        <Stack gap="sm">
          <Option id="settings.autoSuppress"><Switch label={t('settings.autoSuppress')} description={t('settings.autoSuppressHint')} checked={d.autoSuppress} onChange={(e) => set({ autoSuppress: e.currentTarget.checked })} /></Option>
          {d.autoSuppress && <SimpleGrid cols={{ base: 1, sm: 3 }}><Option id="settings.suppressDays">{number('suppressDays', 'suppressDays', 3650, t('common.days'))}</Option></SimpleGrid>}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('page.notifications')}><SimpleGrid cols={{ base: 1, sm: 3 }}><Option id="settings.failedPerHour">{number('failedPerHour', 'failedPerHour', 100_000, '')}</Option></SimpleGrid></Fieldset>
      <Fieldset legend={t('settings.metrics')}>
        <Stack gap="sm">
          <Option id="settings.metricsOn"><Switch label={t('settings.metricsOn')} description={t('settings.metricsHint')} checked={d.metrics} onChange={(e) => set({ metrics: e.currentTarget.checked })} /></Option>
          {d.metrics && <Option id="settings.metricsNetworks"><TagsField label={t('settings.metricsNetworks')} description={t('settings.metricsNetworksHint')} value={d.metricsNetworks} error={error('metricsNetworks')} onChange={(metricsNetworks) => set({ metricsNetworks })} /></Option>}
        </Stack>
      </Fieldset>
      <Fieldset legend={t('settings.acme')}>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Option id="settings.acmeEmail"><TextInput {...info(t('settings.acmeEmail'), t('settings.acmeEmailHint'))} type="email" value={d.acmeEmail} error={error('acmeEmail')} onChange={(e) => set({ acmeEmail: e.currentTarget.value })} /></Option>
          <Option id="settings.acmeBind"><TextInput {...info(t('settings.acmeBind'), t('settings.acmeBindHint'), 'certificates.md#fetch-one-from-lets-encrypt')} value={d.acmeBind} error={error('acmeBind')} onChange={(e) => set({ acmeBind: e.currentTarget.value })} /></Option>
          <Option id="settings.acmeDirectory"><TextInput {...info(t('settings.acmeDirectory'), t('settings.acmeDirectoryHint'))} value={d.acmeDirectory} error={error('acmeDirectory')} onChange={(e) => set({ acmeDirectory: e.currentTarget.value })} /></Option>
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
        <Option id="settings.bodyDays">{number('bodyDays', 'bodyDays', 3650, t('common.days'))}</Option>
        <Option id="settings.logDays">{number('logDays', 'logDays', 3650, t('common.days'))}</Option>
        <Option id="settings.maxBody">{number('maxBodyMb', 'maxBody', 200, t('common.megabytes'))}</Option>
      </SimpleGrid>
      <Text size="sm" c="dimmed">{t('settings.queueNote')}</Text>
      {button}
    </Stack>
  );
}
