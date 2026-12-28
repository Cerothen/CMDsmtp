import { Alert, Badge, Button, Center, Fieldset, Group, Input, Loader, NumberInput, PasswordInput, SegmentedControl, SimpleGrid, Stack, Switch, TextInput, Tooltip } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { api, useRows, type Provider } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { Info, info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';
import { StateBadge, useMail } from './Mail';

const PORTS = { starttls: 587, implicit: 465, none: 25 };
const blank = { id: 0, name: '', enabled: true, default: false, host: '', port: 587, tlsMode: 'starttls' as Provider['tlsMode'], certSha256: '', username: '', password: '', maxConnections: 3, version: 0 };

export function Providers() {
  const { data, error } = useRows<Provider>('providers');
  const editor = useEditor(), remove = useRemove('providers');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('provider', null)}>{t('providers.new')}</Button></Group>
      <DataTable<Provider> rows={data ?? []} loading={!data} empty={t('providers.empty')} id={(p) => String(p.id)} onOpen={(p) => editor.open('provider', String(p.id))} onBulkDelete={(r) => void remove(r)}
        actions={[
          { label: t('providers.testMail'), onClick: (p) => editor.open('test-mail', String(p.id)), hidden: (p) => !p.enabled },
          { label: t('common.delete'), color: 'red', onClick: (p) => void remove([p]) },
        ]}
        columns={[
          { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (p) => p.name, render: (p) => <Group gap="xs" wrap="nowrap">{p.name}{p.default && <Badge variant="light" color="gray" size="sm" tt="none">{t('providers.default')}</Badge>}</Group> },
          { key: 'host', title: t('providers.server'), card: 'line', filter: 'text', value: (p) => `${p.host}:${p.port}` },
          { key: 'username', title: t('providers.user'), card: 'line', value: (p) => p.username },
          { key: 'state', title: t('common.status'), card: 'badge', filter: 'select', value: (p) => (p.enabled ? (p.problem ? t('providers.problem') : t('common.on')) : t('common.off')),
            render: (p) => (p.enabled && p.problem ? <Tooltip label={p.problem} multiline maw={300}><Badge variant="light" color="orange">{t('providers.problem')}</Badge></Tooltip> : <Badge variant="light" color={p.enabled ? 'green' : 'gray'}>{t(p.enabled ? 'common.on' : 'common.off')}</Badge>) },
          { key: 'updated', title: t('common.updated'), value: (p) => p.updatedAt, render: (p) => <span title={exact(p.updatedAt)}>{when(p.updatedAt)}</span> },
        ]} />
    </Stack>
  );
}

function ProviderEditor(p: EditorProps) {
  const { data } = useRows<Provider>('providers');
  const row = data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <ProviderForm {...p} row={row} />;
}
registerEditor('provider', ProviderEditor);

function ProviderForm({ row, onClose, onSaved }: EditorProps & { row?: Provider }) {
  const editor = useEditor();
  const { d, set, error, refuse, save, dirty } = useForm(row ? Object.fromEntries(Object.keys(blank).map((k) => [k, k === 'password' ? '' : row[k as keyof Provider]])) as typeof blank : blank);
  const test = useMutation({ mutationFn: () => api<{ ok: boolean; text: string }>('POST', '/provider-test', { ...d, name: d.name || d.host }), onError: refuse });
  const change = (x: Partial<typeof d>) => { set(x); test.reset(); };
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/providers/${row.id}` : '/providers', d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  return (
    <EditorWindow title={d.name || t('providers.new')} dirty={dirty} saving={save.isPending} onSave={submit} footer={(
      <Group gap="xs">
        <Button variant="light" loading={test.isPending} disabled={!d.host} onClick={() => test.mutate()}>{t('providers.test')}</Button>
        {row && <Button variant="light" disabled={dirty || !row.enabled} title={dirty ? t('providers.testSaveFirst') : undefined} onClick={() => editor.open('test-mail', String(row.id))}>{t('providers.testMail')}</Button>}
      </Group>
    )}>
      <Stack gap="sm">
        {test.data && <Alert color={test.data.ok ? 'green' : 'red'}>{test.data.ok ? (test.data.text ? t('providers.testOkTls', { v: test.data.text }) : t('providers.testOk')) : test.data.text}</Alert>}
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => change({ name: e.currentTarget.value })} />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Switch label={t('providers.enabled')} description={t('providers.enabledHint')} checked={d.enabled} onChange={(e) => change({ enabled: e.currentTarget.checked })} />
          <Switch label={t('providers.isDefault')} description={t('providers.isDefaultHint')} checked={d.default} onChange={(e) => change({ default: e.currentTarget.checked })} />
        </SimpleGrid>
        <Fieldset legend={t('providers.serverSection')}>
          <Stack gap="sm">
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <TextInput label={t('providers.host')} required description={t('providers.hostHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.host} error={error('host')} onChange={(e) => change({ host: e.currentTarget.value })} />
              <NumberInput label={t('providers.port')} required min={1} max={65535} hideControls allowDecimal={false} value={d.port} error={error('port')} onChange={(v) => change({ port: Number(v) })} />
            </SimpleGrid>
            <Input.Wrapper label={<>{t('providers.tls')}<Info text={t('providers.tlsHint')} /></>} labelElement="div">
              <div><SegmentedControl aria-label={t('providers.tls')} data={(['starttls', 'implicit', 'none'] as const).map((value) => ({ value, label: t(`providers.tlsModes.${value}`) }))} value={d.tlsMode}
                onChange={(v) => { const tlsMode = v as Provider['tlsMode']; change({ tlsMode, ...(d.port === PORTS[d.tlsMode] && { port: PORTS[tlsMode] }) }); }} /></div>
            </Input.Wrapper>
            {d.tlsMode === 'none' && d.username && <Alert color="orange">{t('providers.plainWarning')}</Alert>}
          </Stack>
        </Fieldset>
        <Fieldset legend={t('providers.signInSection')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <TextInput label={t('providers.user')} autoComplete="off" description={t('providers.userHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.username} error={error('username')} onChange={(e) => change({ username: e.currentTarget.value })} />
            <PasswordInput label={t('providers.password')} autoComplete="new-password" disabled={!d.username} description={t(row?.passwordSet ? 'providers.passwordKept' : 'providers.passwordHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.password} error={error('password')} onChange={(e) => change({ password: e.currentTarget.value })} />
          </SimpleGrid>
        </Fieldset>
        <Fieldset legend={t('providers.limits')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <NumberInput {...info(t('providers.connections'), t('providers.connectionsHint'))} min={1} max={50} allowDecimal={false} value={d.maxConnections} error={error('maxConnections')} onChange={(v) => change({ maxConnections: Number(v) })} />
            {d.tlsMode !== 'none' && <TextInput {...info(t('providers.pin'), t('providers.pinHint'))} value={d.certSha256} error={error('certSha256')} onChange={(e) => change({ certSha256: e.currentTarget.value })} />}
          </SimpleGrid>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}

function TestMail({ id }: EditorProps) {
  const p = useRows<Provider>('providers').data?.find((x) => String(x.id) === id);
  const [mail, setMail] = useState<string | null>(null);
  const sent = useMail(mail).data;
  const { d, set, error, refuse } = useForm({ from: p?.username.includes('@') ? p.username : '', to: '' });
  const send = useMutation({ mutationFn: () => api<{ id: number }>('POST', `/providers/${id}/test-mail`, d), onMutate: () => setMail(null), onSuccess: (r) => setMail(String(r.id)), onError: refuse });
  return (
    <EditorWindow title={t('providers.testMailTitle', { name: p?.name ?? '' })} dirty={!!d.from && !!d.to && !mail} saving={send.isPending} saveLabel={t('providers.send')} onSave={() => send.mutate()}>
      <Stack gap="sm">
        <TextInput label={t('providers.testFrom')} required type="email" description={t('providers.testFromHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.from} error={error('from')} onChange={(e) => { set({ from: e.currentTarget.value }); setMail(null); }} />
        <TextInput label={t('providers.testTo')} required type="email" data-autofocus value={d.to} error={error('to')} onChange={(e) => { set({ to: e.currentTarget.value }); setMail(null); }} />
        {sent && <Alert color={sent.state === 'sent' ? 'green' : ['queued', 'sending'].includes(sent.state) ? 'blue' : 'red'}><Stack gap="xs" align="flex-start"><StateBadge state={sent.state} />{sent.reply || t(`mail.why.${sent.state}`)}</Stack></Alert>}
      </Stack>
    </EditorWindow>
  );
}
registerEditor('test-mail', TestMail);
