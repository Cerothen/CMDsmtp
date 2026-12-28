import { Alert, Anchor, Badge, Button, Center, Fieldset, Group, Input, List, Loader, NumberInput, PasswordInput, SegmentedControl, Select, SimpleGrid, Stack, Switch, TagsInput, TextInput, Tooltip } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useMutation } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, useRows, type Certificate, type Provider } from '../api/client';
import { known, list, t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { Info, info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';
import { Connect, CopyField, returnAddress } from './Connect';
import { StateBadge, useMail } from './Mail';

const PORTS = { starttls: 587, implicit: 465, none: 25 };
const blank = {
  id: 0, name: '', enabled: true, default: false, kind: 'smtp' as Provider['kind'], host: '', port: 587, tlsMode: 'starttls' as Provider['tlsMode'], certSha256: '',
  auth: 'password' as Provider['auth'], username: '', password: '', clientId: '', secret: '', tenant: '', authUrl: '', tokenUrl: '', scope: '', certificateId: null as number | null, perMinute: 0, perDay: 0, maxConnections: 3, senders: '', version: 0,
};
/** What each service needs, and its ways to sign in with the best one first. */
const SERVICES: Record<Provider['kind'], { host: string; ways: Provider['auth'][]; console?: string }> = {
  google: { host: 'smtp.gmail.com', ways: ['oauth', 'password'], console: 'https://console.cloud.google.com/auth/clients' },
  microsoft: { host: 'smtp.office365.com', ways: ['oauth', 'oauth_app', 'password'], console: 'https://entra.microsoft.com' },
  proton: { host: 'smtp.protonmail.ch', ways: ['password'] },
  exchange: { host: '', ways: ['password', 'none'] },
  smtp: { host: '', ways: ['password', 'none', 'oauth', 'oauth_app'] },
};
const KINDS = Object.keys(SERVICES) as Provider['kind'][];
const status = (p: Provider) => (!p.enabled ? 'common.off' : p.auth === 'oauth' && !p.connectedAt ? 'providers.notConnected' : p.problem ? 'providers.problem' : 'common.on');
const STATUS_COLOR: Record<string, string> = { 'common.off': 'gray', 'providers.notConnected': 'yellow', 'providers.problem': 'orange', 'common.on': 'green' };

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
          { key: 'kind', title: t('providers.kind'), card: 'line', filter: 'select', value: (p) => t(`providers.kinds.${p.kind}`) },
          { key: 'host', title: t('providers.server'), card: 'line', filter: 'text', value: (p) => `${p.host}:${p.port}` },
          { key: 'username', title: t('providers.user'), card: 'line', value: (p) => p.username },
          { key: 'state', title: t('common.status'), card: 'badge', filter: 'select', value: (p) => t(status(p)), render: (p) => <Tooltip label={p.problem} disabled={!p.problem} multiline maw={300}><Badge variant="light" color={STATUS_COLOR[status(p)]}>{t(status(p))}</Badge></Tooltip> },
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

const fromRow = (row?: Provider) => (row ? Object.fromEntries(Object.keys(blank).map((k) => [k, k === 'password' || k === 'secret' ? '' : row[k as keyof Provider]])) as typeof blank : blank);

function ProviderForm({ row, onClose, onSaved }: EditorProps & { row?: Provider }) {
  const editor = useEditor();
  const { d, set, error, refuse, save, dirty, restart } = useForm(fromRow(row));
  // Connecting may fill in the user name.
  useEffect(() => { if (row && !dirty && row.version !== d.version) restart(fromRow(row)); }, [row]);
  const certificates = useRows<Certificate>('certificates').data ?? [];
  const oauth = d.auth === 'oauth' || d.auth === 'oauth_app';
  const test = useMutation({ mutationFn: () => api<{ ok: boolean; text: string }>('POST', '/provider-test', { ...d, name: d.name || d.host }), onError: refuse });
  const change = (x: Partial<typeof d>) => { set(x); test.reset(); };
  const text = (key: 'name' | 'host' | 'username' | 'clientId' | 'tenant' | 'authUrl' | 'tokenUrl' | 'scope' | 'certSha256') => ({ value: d[key], error: error(key), autoComplete: 'off', inputWrapperOrder: ORDER, onChange: (e: { currentTarget: { value: string } }) => change({ [key]: e.currentTarget.value }) });
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/providers/${row.id}` : '/providers', d), { onSuccess: (r) => {
    onSaved?.(String(r.id));
    // The next step is in this window, so it stays open.
    if (d.auth === 'oauth' && !row) editor.replace('provider', String(r.id));
    else if (d.auth === 'oauth' && !row?.connectedAt) restart({ ...d, secret: '', version: d.version + 1 });
    else onClose();
  } });
  const pick = (kind: Provider['kind']) => {
    const s = SERVICES[kind], known = Object.values(SERVICES).some((x) => x.host && x.host === d.host);
    change({ kind, auth: s.ways[0], ...((s.host || known) && { host: s.host, port: 587, tlsMode: 'starttls' }), ...((!d.name || KINDS.some((k) => t(`providers.kinds.${k}`) === d.name)) && { name: kind === 'smtp' ? '' : t(`providers.kinds.${kind}`) }) });
  };
  const guide = `providers.guide.${d.kind}_${d.auth}`;
  const testable = !!d.host && !(oauth && (dirty || !row || (d.auth === 'oauth' && !row.connectedAt)));
  return (
    <EditorWindow title={d.name || t('providers.new')} dirty={dirty} saving={save.isPending} onSave={submit} footer={(
      <Group gap="xs">
        <Button variant="light" loading={test.isPending} disabled={!testable} title={oauth && dirty ? t('providers.testSaveFirst') : undefined} onClick={() => test.mutate()}>{t('providers.test')}</Button>
        {row && <Button variant="light" disabled={dirty || !row.enabled} title={dirty ? t('providers.testSaveFirst') : undefined} onClick={() => editor.open('test-mail', String(row.id))}>{t('providers.testMail')}</Button>}
      </Group>
    )}>
      <Stack gap="sm">
        {test.data && <Alert color={test.data.ok ? 'green' : 'red'}>{test.data.ok ? (test.data.text ? t('providers.testOkTls', { v: test.data.text }) : t('providers.testOk')) : test.data.text}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Select label={t('providers.kind')} allowDeselect={false} data={KINDS.map((value) => ({ value, label: t(`providers.kinds.${value}`) }))} value={d.kind} onChange={(v) => pick(v as Provider['kind'])} />
          <TextInput label={t('common.name')} required data-autofocus maxLength={100} {...text('name')} />
        </SimpleGrid>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Switch label={t('providers.enabled')} description={t('providers.enabledHint')} checked={d.enabled} onChange={(e) => change({ enabled: e.currentTarget.checked })} />
          <Switch label={t('providers.isDefault')} description={t('providers.isDefaultHint')} checked={d.default} onChange={(e) => change({ default: e.currentTarget.checked })} />
        </SimpleGrid>
        <Fieldset legend={t('providers.signInSection')}>
          <Stack gap="sm">
            {SERVICES[d.kind].ways.length > 1 && (
              <Input.Wrapper label={<>{t('providers.auth')}<Info text={t('providers.authHint')} /></>} labelElement="div" error={error('auth')}>
                <div><SegmentedControl aria-label={t('providers.auth')} data={SERVICES[d.kind].ways.map((value) => ({ value, label: t(`providers.ways.${value}`) }))} value={d.auth} onChange={(v) => change({ auth: v as Provider['auth'] })} /></div>
              </Input.Wrapper>
            )}
            {d.kind === 'microsoft' && d.auth === 'password' && <Alert color="orange">{t('providers.microsoftPassword')}</Alert>}
            {known(guide) && (
              <Alert color="blue" title={t('providers.guideTitle')}>
                <List type="ordered" size="sm" spacing={4}>{list(guide).map((x) => <List.Item key={x}>{x}</List.Item>)}</List>
                {oauth && SERVICES[d.kind].console && <Anchor size="sm" href={SERVICES[d.kind].console} target="_blank" rel="noreferrer">{t(`providers.console.${d.kind}`)}</Anchor>}
              </Alert>
            )}
            {d.auth === 'oauth' && <CopyField label={t('connect.return')} hint={t('connect.returnHint')} value={returnAddress()} />}
            {oauth && d.kind === 'smtp' && (
              <>
                {d.auth === 'oauth' && <TextInput label={t('providers.authUrl')} required placeholder="https://" {...text('authUrl')} />}
                <TextInput label={t('providers.tokenUrl')} required placeholder="https://" {...text('tokenUrl')} />
                <TextInput label={t('providers.scope')} description={t('providers.scopeHint')} {...text('scope')} />
              </>
            )}
            {oauth && (
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput label={t('providers.clientId')} required {...text('clientId')} />
                <PasswordInput label={t('providers.secret')} autoComplete="new-password" required={!row?.secretSet && (d.kind === 'google' || d.auth === 'oauth_app')} description={t(row?.secretSet ? 'providers.passwordKept' : d.kind === 'microsoft' ? 'providers.secretHintMicrosoft' : 'providers.secretHint')} inputWrapperOrder={ORDER} value={d.secret} error={error('secret')} onChange={(e) => change({ secret: e.currentTarget.value })} />
                {d.kind === 'microsoft' && <TextInput label={t('providers.tenant')} required={d.auth === 'oauth_app'} description={t('providers.tenantHint')} {...text('tenant')} />}
              </SimpleGrid>
            )}
            {d.auth !== 'none' && (
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput label={t(oauth ? 'providers.mailbox' : 'providers.user')} required={d.auth !== 'oauth'} description={known(`providers.userHints.${d.kind}_${d.auth}`) ? t(`providers.userHints.${d.kind}_${d.auth}`) : t(oauth ? 'providers.mailboxHint' : 'providers.userHint')} {...text('username')} />
                {d.auth === 'password' && <PasswordInput label={t('providers.password')} required={!row?.passwordSet} autoComplete="new-password" description={t(row?.passwordSet ? 'providers.passwordKept' : 'providers.passwordHint')} inputWrapperOrder={ORDER} value={d.password} error={error('password')} onChange={(e) => change({ password: e.currentTarget.value })} />}
              </SimpleGrid>
            )}
            {d.auth === 'oauth' && <Connect provider={row} dirty={dirty} />}
          </Stack>
        </Fieldset>
        <Fieldset legend={t('providers.serverSection')}>
          <Stack gap="sm">
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <TextInput label={t('providers.host')} required description={t('providers.hostHint')} {...text('host')} />
              <NumberInput label={t('providers.port')} required min={1} max={65535} hideControls allowDecimal={false} value={d.port} error={error('port')} onChange={(v) => change({ port: Number(v) })} />
            </SimpleGrid>
            <Input.Wrapper label={<>{t('providers.tls')}<Info text={t('providers.tlsHint')} /></>} labelElement="div" error={error('tlsMode')}>
              <div><SegmentedControl aria-label={t('providers.tls')} data={(['starttls', 'implicit', 'none'] as const).map((value) => ({ value, label: t(`providers.tlsModes.${value}`), disabled: oauth && value === 'none' }))} value={d.tlsMode}
                onChange={(v) => { const tlsMode = v as Provider['tlsMode']; change({ tlsMode, ...(d.port === PORTS[d.tlsMode] && { port: PORTS[tlsMode] }) }); }} /></div>
            </Input.Wrapper>
            {d.tlsMode === 'none' && d.auth === 'password' && <Alert color="orange">{t('providers.plainWarning')}</Alert>}
          </Stack>
        </Fieldset>
        <TagsInput label={t('providers.senders')} description={t('providers.sendersHint')} inputWrapperOrder={ORDER} splitChars={[',', ' ', ';']} value={d.senders.split(' ').filter(Boolean)} error={error('senders')} onChange={(v) => change({ senders: v.join(' ') })} />
        <Fieldset legend={t('providers.limits')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <NumberInput {...info(t('providers.connections'), t('providers.connectionsHint'))} min={1} max={50} allowDecimal={false} value={d.maxConnections} error={error('maxConnections')} onChange={(v) => change({ maxConnections: Number(v) })} />
            {d.tlsMode !== 'none' && <TextInput {...info(t('providers.pin'), t('providers.pinHint'))} {...text('certSha256')} />}
            <NumberInput {...info(t('providers.perMinute'), t('providers.perHint'))} min={0} max={1_000_000} allowDecimal={false} value={d.perMinute} error={error('perMinute')} onChange={(v) => change({ perMinute: Number(v) })} />
            <NumberInput {...info(t('providers.perDay'), t('providers.perHint'))} min={0} max={10_000_000} allowDecimal={false} value={d.perDay} error={error('perDay')} onChange={(v) => change({ perDay: Number(v) })} />
            {d.tlsMode !== 'none' && <Select {...info(t('providers.certificate'), t('providers.certificateHint'))} allowDeselect={false} data={[{ value: '0', label: t('providers.noCertificate') }, ...certificates.map((c) => ({ value: String(c.id), label: c.name }))]} value={String(d.certificateId ?? 0)} error={error('certificateId')} onChange={(v) => change({ certificateId: Number(v) || null })} />}
          </SimpleGrid>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}
const ORDER = ['label', 'input', 'description', 'error'] as ('label' | 'input' | 'description' | 'error')[];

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
