import { Alert, Button, Checkbox, Fieldset, PasswordInput, Select, SimpleGrid, Stack, Switch, TextInput } from '@mantine/core';
import { useMutation } from '@tanstack/react-query';
import { api, type Channel, saveItem } from '../api/client';
import { t } from '../i18n';
import { EditorWindow } from '../kit/EditorStack';
import { ItemList, nameColumn, onOffColumn } from '../kit/ItemList';
import { registerItem, type ItemProps } from '../kit/ItemEditor';
import { failed, useForm } from '../kit/useForm';
import { Option } from '../kit/Option';

const KINDS = ['email', 'telegram', 'teams', 'slack', 'discord', 'ntfy', 'webhook'];
const EVENTS = ['provider', 'mail_failed', 'client_waiting', 'client_limit', 'failover', 'certificate', 'update'];

export function Notifications() {
  return (
    <ItemList<Channel> kind="channels" editor="channel" columns={[
      nameColumn(),
      { key: 'kind', title: t('channels.kind'), card: 'line', filter: 'select', value: (c) => t(`channels.kinds.${c.kind}`) },
      { key: 'events', title: t('channels.events'), card: 'line', value: (c) => c.events.map((e) => t(`channels.event.${e}`)).join(', ') },
      onOffColumn(),
    ]} />
  );
}

registerItem<Channel>('channel', 'channels', Form);

function Form({ row, onClose, onSaved }: ItemProps<Channel>) {
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', kind: row?.kind ?? 'email', enabled: row?.enabled ?? true, key: '', target: row?.target ?? '', sender: row?.sender ?? '', events: row?.events ?? ['provider', 'mail_failed', 'client_waiting', 'certificate', 'update'], version: row?.version ?? 0 });
  const test = useMutation({ mutationFn: () => api<{ ok: boolean; text: string }>('POST', `/channels/${row!.id}/test`), onError: failed });
  const submit = () => save.mutate(() => saveItem('channels', row, d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const kept = !!row?.secretSet && row.kind === d.kind;
  const order = { inputWrapperOrder: ['label', 'input', 'description', 'error'] as ('label' | 'input' | 'description' | 'error')[] };
  return (
    <EditorWindow title={d.name || t('channels.new')} dirty={dirty} saving={save.isPending} onSave={submit}
      footer={row && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={test.isPending} onClick={() => test.mutate()}>{t('channels.test')}</Button>}>
      <Stack gap="sm">
        {test.data && <Alert color={test.data.ok ? 'green' : 'red'}>{test.data.ok ? t('channels.testOk') : t('channels.testFailed', { text: test.data.text })}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
          <Option id="channels.kind"><Select label={t('channels.kind')} allowDeselect={false} data={KINDS.map((value) => ({ value, label: t(`channels.kinds.${value}`) }))} value={d.kind} error={error('kind')} onChange={(kind) => set({ kind: kind!, target: '', key: '' })} /></Option>
        </SimpleGrid>
        <Switch label={t('rules.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        {d.kind === 'email' ? (
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <Option id="channels.to"><TextInput label={t('channels.to')} required type="email" value={d.target} error={error('target')} onChange={(e) => set({ target: e.currentTarget.value })} /></Option>
            <Option id="channels.from"><TextInput label={t('channels.from')} required type="email" {...order} description={t('channels.fromHint')} value={d.sender} error={error('sender')} onChange={(e) => set({ sender: e.currentTarget.value })} /></Option>
          </SimpleGrid>
        ) : (
          <Option id="channels.url"><PasswordInput label={t(d.kind === 'telegram' ? 'channels.bot' : 'channels.url')} required={!kept} autoComplete="off" {...order} description={t(kept ? 'channels.kept' : `channels.hints.${d.kind}`)} value={d.key} error={error('key')} onChange={(e) => set({ key: e.currentTarget.value })} /></Option>
        )}
        {d.kind === 'telegram' && <Option id="channels.chat"><TextInput label={t('channels.chat')} required {...order} description={t('channels.chatHint')} value={d.target} error={error('target')} onChange={(e) => set({ target: e.currentTarget.value })} /></Option>}
        {d.kind === 'email' && <Alert color="blue">{t('channels.emailNote')}</Alert>}
        <Option id="channels.events"><Fieldset legend={t('channels.events')}>
          <Checkbox.Group value={d.events} onChange={(events) => set({ events })}>
            <Stack gap="sm">{EVENTS.map((e) => <Checkbox key={e} value={e} label={t(`channels.event.${e}`)} description={t(`channels.eventHint.${e}`)} />)}</Stack>
          </Checkbox.Group>
        </Fieldset></Option>
      </Stack>
    </EditorWindow>
  );
}
