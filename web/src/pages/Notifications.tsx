import { Alert, Badge, Button, Center, Checkbox, Fieldset, Group, Loader, PasswordInput, Select, SimpleGrid, Stack, Switch, TextInput } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useMutation } from '@tanstack/react-query';
import { api, useRows, type Channel } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { failed, useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';

const KINDS = ['email', 'telegram', 'teams', 'slack', 'discord', 'ntfy', 'webhook'];
const EVENTS = ['provider', 'mail_failed', 'client_waiting', 'client_limit', 'failover', 'certificate', 'update'];

export function Notifications() {
  const { data, error } = useRows<Channel>('channels');
  const editor = useEditor(), remove = useRemove('channels');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('channel', null)}>{t('channels.new')}</Button></Group>
      <DataTable<Channel> rows={data ?? []} loading={!data} empty={t('channels.empty')} id={(c) => String(c.id)} onOpen={(c) => editor.open('channel', String(c.id))} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (c) => void remove([c]) }]}
        columns={[
          { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (c) => c.name },
          { key: 'kind', title: t('channels.kind'), card: 'line', filter: 'select', value: (c) => t(`channels.kinds.${c.kind}`) },
          { key: 'events', title: t('channels.events'), card: 'line', value: (c) => c.events.map((e) => t(`channels.event.${e}`)).join(', ') },
          { key: 'status', title: t('common.status'), card: 'badge', value: (c) => t(c.enabled ? 'common.on' : 'common.off'), render: (c) => <Badge variant="light" color={c.enabled ? 'green' : 'gray'}>{t(c.enabled ? 'common.on' : 'common.off')}</Badge> },
        ]} />
    </Stack>
  );
}

function ChannelEditor(p: EditorProps) {
  const row = useRows<Channel>('channels').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <Form {...p} row={row} />;
}
registerEditor('channel', ChannelEditor);

function Form({ row, onClose, onSaved }: EditorProps & { row?: Channel }) {
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', kind: row?.kind ?? 'email', enabled: row?.enabled ?? true, key: '', target: row?.target ?? '', sender: row?.sender ?? '', events: row?.events ?? ['provider', 'mail_failed', 'client_waiting', 'certificate', 'update'], version: row?.version ?? 0 });
  const test = useMutation({ mutationFn: () => api<{ ok: boolean; text: string }>('POST', `/channels/${row!.id}/test`), onError: failed });
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/channels/${row.id}` : '/channels', d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const kept = !!row?.secretSet && row.kind === d.kind;
  const order = { inputWrapperOrder: ['label', 'input', 'description', 'error'] as ('label' | 'input' | 'description' | 'error')[] };
  return (
    <EditorWindow title={d.name || t('channels.new')} dirty={dirty} saving={save.isPending} onSave={submit}
      footer={row && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={test.isPending} onClick={() => test.mutate()}>{t('channels.test')}</Button>}>
      <Stack gap="sm">
        {test.data && <Alert color={test.data.ok ? 'green' : 'red'}>{test.data.ok ? t('channels.testOk') : t('channels.testFailed', { text: test.data.text })}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
          <Select label={t('channels.kind')} allowDeselect={false} data={KINDS.map((value) => ({ value, label: t(`channels.kinds.${value}`) }))} value={d.kind} error={error('kind')} onChange={(kind) => set({ kind: kind!, target: '', key: '' })} />
        </SimpleGrid>
        <Switch label={t('rules.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        {d.kind === 'email' ? (
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <TextInput label={t('channels.to')} required type="email" value={d.target} error={error('target')} onChange={(e) => set({ target: e.currentTarget.value })} />
            <TextInput label={t('channels.from')} required type="email" {...order} description={t('channels.fromHint')} value={d.sender} error={error('sender')} onChange={(e) => set({ sender: e.currentTarget.value })} />
          </SimpleGrid>
        ) : (
          <PasswordInput label={t(d.kind === 'telegram' ? 'channels.bot' : 'channels.url')} required={!kept} autoComplete="off" {...order} description={t(kept ? 'channels.kept' : `channels.hints.${d.kind}`)} value={d.key} error={error('key')} onChange={(e) => set({ key: e.currentTarget.value })} />
        )}
        {d.kind === 'telegram' && <TextInput label={t('channels.chat')} required {...order} description={t('channels.chatHint')} value={d.target} error={error('target')} onChange={(e) => set({ target: e.currentTarget.value })} />}
        {d.kind === 'email' && <Alert color="blue">{t('channels.emailNote')}</Alert>}
        <Fieldset legend={t('channels.events')}>
          <Checkbox.Group value={d.events} onChange={(events) => set({ events })}>
            <Stack gap="sm">{EVENTS.map((e) => <Checkbox key={e} value={e} label={t(`channels.event.${e}`)} description={t(`channels.eventHint.${e}`)} />)}</Stack>
          </Checkbox.Group>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}
