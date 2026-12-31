import { Alert, Anchor, Badge, Button, Fieldset, Group, Input, List, NumberInput, PasswordInput, SegmentedControl, Select, SimpleGrid, Stack, Switch, TextInput, Tooltip } from '@mantine/core';
import { useMutation } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, useRows, type Certificate, type Provider, saveItem } from '../api/client';
import { known, list, t } from '../i18n';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { Info, info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { TagsField } from '../kit/TagsField';
import { useProviderUses } from '../app/uses';
import { Connect, CopyField, returnAddress } from './Connect';
import { ItemList, markedNameColumn, updatedColumn } from '../kit/ItemList';
import { registerItem, type ItemProps } from '../kit/ItemEditor';
import { PickLink } from '../kit/Links';
import { StateBadge, useMail } from './Mail';
import { Option } from '../kit/Option';

const PORTS = { starttls: 587, implicit: 465, none: 25 };
const blank = {
  id: 0, name: '', enabled: true, default: false, kind: 'smtp' as Provider['kind'], host: '', port: 587, tlsMode: 'starttls' as Provider['tlsMode'], certSha256: '',
  auth: 'password' as Provider['auth'], username: '', password: '', clientId: '', secret: '', tenant: '', authUrl: '', tokenUrl: '', scope: '', certificateId: null as number | null, perMinute: 0, perDay: 0, maxConnections: 3, senders: '', version: 0,
};
/** What each service needs, and its ways to sign in with the best one first. */
const SERVICES: Record<Provider['kind'], { host: string; ways: Provider['auth'][]; console?: string }> = {
  google: { host: 'smtp.gmail.com', ways: ['oauth', 'password'], console: 'https://console.cloud.google.com/auth/clients' },
  microsoft: { host: 'smtp.office365.com', ways: ['oauth', 'oauth_app', 'none', 'password'], console: 'https://entra.microsoft.com' },
  proton: { host: 'smtp.protonmail.ch', ways: ['password'] },
  exchange: { host: '', ways: ['password', 'none'] },
  smtp: { host: '', ways: ['password', 'none', 'oauth', 'oauth_app'] },
};
const KINDS = Object.keys(SERVICES) as Provider['kind'][];
const status = (p: Provider) => (!p.enabled ? 'common.off' : p.auth === 'oauth' && !p.connectedAt ? 'providers.notConnected' : p.problem ? 'providers.problem' : 'common.on');
const STATUS_COLOR: Record<string, string> = { 'common.off': 'gray', 'providers.notConnected': 'yellow', 'providers.problem': 'orange', 'common.on': 'green' };

export function Providers() {
  const editor = useEditor();
  return (
    <ItemList<Provider> kind="providers" editor="provider" usesOf={useProviderUses()}
      actions={[{ label: t('providers.testMail'), onClick: (p) => editor.open('test-mail', String(p.id)), hidden: (p) => !p.enabled }]} columns={[
      markedNameColumn((p) => p.default, t('providers.default')),
      { key: 'kind', title: t('providers.kind'), card: 'line', filter: 'select', value: (p) => t(`providers.kinds.${p.kind}`) },
      { key: 'host', title: t('providers.server'), card: 'line', filter: 'text', value: (p) => `${p.host}:${p.port}` },
      { key: 'username', title: t('providers.user'), card: 'line', value: (p) => p.username },
      { key: 'state', title: t('common.status'), card: 'badge', filter: 'select', value: (p) => t(status(p)), render: (p) => <Tooltip label={p.problem} disabled={!p.problem} multiline maw={300}><Badge variant="light" color={STATUS_COLOR[status(p)]}>{t(status(p))}</Badge></Tooltip> },
      updatedColumn(),
    ]} />
  );
}

registerItem<Provider>('provider', 'providers', ProviderForm);

const fromRow = (row?: Provider) => (row ? Object.fromEntries(Object.keys(blank).map((k) => [k, k === 'password' || k === 'secret' ? '' : row[k as keyof Provider]])) as typeof blank : blank);

function ProviderForm({ row, onClose, onSaved }: ItemProps<Provider>) {
  const editor = useEditor();
  const { d, set, error, refuse, save, dirty, restart } = useForm(fromRow(row));
  // Connecting may fill in the user name.
  useEffect(() => { if (row && !dirty && row.version !== d.version) restart(fromRow(row)); }, [row]);
  const certificates = useRows<Certificate>('certificates').data ?? [];
  const oauth = d.auth === 'oauth' || d.auth === 'oauth_app';
  const test = useMutation({ mutationFn: () => api<{ ok: boolean; text: string }>('POST', '/provider-test', { ...d, name: d.name || d.host }), onError: refuse });
  const change = (x: Partial<typeof d>) => { set(x); test.reset(); };
  const text = (key: 'name' | 'host' | 'username' | 'clientId' | 'tenant' | 'authUrl' | 'tokenUrl' | 'scope' | 'certSha256') => ({ value: d[key], error: error(key), autoComplete: 'off', inputWrapperOrder: ORDER, onChange: (e: { currentTarget: { value: string } }) => change({ [key]: e.currentTarget.value }) });
  const submit = () => save.mutate(() => saveItem('providers', row, d), { onSuccess: (r) => {
    onSaved?.(String(r.id));
    // The next step is in this window, so it stays open.
    if (d.auth === 'oauth' && !row) editor.replace('provider', String(r.id));
    else if (d.auth === 'oauth' && !row?.connectedAt) restart({ ...d, secret: '', version: d.version + 1 });
    else onClose();
  } });
  // A connector of Microsoft 365 knows CMDsmtp by its certificate or address, on a server of its own.
  const connector = d.kind === 'microsoft' && d.auth === 'none';
  const way = (auth: Provider['auth']) => change({ auth, ...(d.kind === 'microsoft' && connector !== (auth === 'none') && { tlsMode: 'starttls', ...(connector ? { host: SERVICES.microsoft.host, port: 587 } : { host: '', port: 25 }) }) });
  const pick = (kind: Provider['kind']) => {
    const s = SERVICES[kind], known = Object.values(SERVICES).some((x) => x.host && x.host === d.host);
    change({ kind, auth: s.ways[0], ...((s.host || known || connector) && { host: s.host, port: 587, tlsMode: 'starttls' }), ...((!d.name || KINDS.some((k) => t(`providers.kinds.${k}`) === d.name)) && { name: kind === 'smtp' ? '' : t(`providers.kinds.${kind}`) }) });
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
          <Option id="providers.kind"><Select label={t('providers.kind')} allowDeselect={false} data={KINDS.map((value) => ({ value, label: t(`providers.kinds.${value}`) }))} value={d.kind} onChange={(v) => pick(v as Provider['kind'])} /></Option>
          <TextInput label={t('common.name')} required data-autofocus maxLength={100} {...text('name')} />
        </SimpleGrid>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Switch label={t('providers.enabled')} description={t('providers.enabledHint')} checked={d.enabled} onChange={(e) => change({ enabled: e.currentTarget.checked })} />
          <Option id="providers.isDefault"><Switch label={t('providers.isDefault')} description={t('providers.isDefaultHint')} checked={d.default} onChange={(e) => change({ default: e.currentTarget.checked })} /></Option>
        </SimpleGrid>
        <Fieldset legend={t('providers.signInSection')}>
          <Stack gap="sm">
            {SERVICES[d.kind].ways.length > 1 && (
              <Option id="providers.auth"><Input.Wrapper label={<>{t('providers.auth')}<Info text={t('providers.authHint')} more={d.kind === 'microsoft' ? 'providers.md#microsoft-365' : 'providers.md#connect-with-oauth'} /></>} labelElement="div" error={error('auth')}>
                <div><SegmentedControl aria-label={t('providers.auth')} data={SERVICES[d.kind].ways.map((value) => ({ value, label: t(d.kind === 'microsoft' && value === 'none' ? 'providers.connector' : `providers.ways.${value}`) }))} value={d.auth} onChange={(v) => way(v as Provider['auth'])} /></div>
              </Input.Wrapper></Option>
            )}
            {d.kind === 'microsoft' && d.auth === 'password' && <Alert color="orange">{t('providers.microsoftPassword')}</Alert>}
            {known(guide) && (
              <Alert color="blue" title={t('providers.guideTitle')}>
                <List type="ordered" size="sm" spacing={4}>{list(guide).map((x) => <List.Item key={x}>{x}</List.Item>)}</List>
                {oauth && SERVICES[d.kind].console && <Anchor size="sm" href={SERVICES[d.kind].console} target="_blank" rel="noreferrer">{t(`providers.console.${d.kind}`)}</Anchor>}
                {connector && <Anchor size="sm" href="https://admin.cloud.microsoft/exchange#/connectors" target="_blank" rel="noreferrer">{t('providers.console.connector')}</Anchor>}
              </Alert>
            )}
            {d.auth === 'oauth' && <CopyField label={t('connect.return')} hint={t('connect.returnHint')} value={returnAddress()} />}
            {oauth && d.kind === 'smtp' && (
              <>
                {d.auth === 'oauth' && <Option id="providers.authUrl"><TextInput {...info(t('providers.authUrl'), t('providers.authUrlHint'))} required placeholder="https://" {...text('authUrl')} /></Option>}
                <Option id="providers.tokenUrl"><TextInput {...info(t('providers.tokenUrl'), t('providers.tokenUrlHint'))} required placeholder="https://" {...text('tokenUrl')} /></Option>
                <Option id="providers.scope"><TextInput label={t('providers.scope')} description={t('providers.scopeHint')} {...text('scope')} /></Option>
              </>
            )}
            {oauth && (
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <Option id="providers.clientId"><TextInput {...info(t('providers.clientId'), t('providers.clientIdHint'))} required {...text('clientId')} /></Option>
                <Option id="providers.secret"><PasswordInput label={t('providers.secret')} autoComplete="new-password" required={!row?.secretSet && (d.kind === 'google' || d.auth === 'oauth_app')} description={t(row?.secretSet ? 'providers.passwordKept' : d.kind === 'microsoft' ? 'providers.secretHintMicrosoft' : 'providers.secretHint')} inputWrapperOrder={ORDER} value={d.secret} error={error('secret')} onChange={(e) => change({ secret: e.currentTarget.value })} /></Option>
                {d.kind === 'microsoft' && <Option id="providers.tenant"><TextInput label={t('providers.tenant')} required={d.auth === 'oauth_app'} description={t('providers.tenantHint')} {...text('tenant')} /></Option>}
              </SimpleGrid>
            )}
            {d.auth !== 'none' && (
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <Option id="providers.user"><TextInput label={t(oauth ? 'providers.mailbox' : 'providers.user')} required={d.auth !== 'oauth'} description={known(`providers.userHints.${d.kind}_${d.auth}`) ? t(`providers.userHints.${d.kind}_${d.auth}`) : t(oauth ? 'providers.mailboxHint' : 'providers.userHint')} {...text('username')} /></Option>
                {d.auth === 'password' && <Option id="providers.password"><PasswordInput label={t('providers.password')} required={!row?.passwordSet} autoComplete="new-password" description={t(row?.passwordSet ? 'providers.passwordKept' : 'providers.passwordHint')} inputWrapperOrder={ORDER} value={d.password} error={error('password')} onChange={(e) => change({ password: e.currentTarget.value })} /></Option>}
              </SimpleGrid>
            )}
            {d.auth === 'oauth' && <Connect provider={row} dirty={dirty} />}
          </Stack>
        </Fieldset>
        <Fieldset legend={t('providers.serverSection')}>
          <Stack gap="sm">
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <Option id="providers.host"><TextInput label={t('providers.host')} required description={t(connector ? 'providers.hostHintConnector' : 'providers.hostHint')} {...text('host')} /></Option>
              <Option id="providers.port"><NumberInput {...info(t('providers.port'), t('providers.portHint'))} required min={1} max={65535} hideControls allowDecimal={false} value={d.port} error={error('port')} onChange={(v) => change({ port: Number(v) })} /></Option>
            </SimpleGrid>
            <Option id="providers.tls"><Input.Wrapper label={<>{t('providers.tls')}<Info text={t('providers.tlsHint')} /></>} labelElement="div" error={error('tlsMode')}>
              <div><SegmentedControl aria-label={t('providers.tls')} data={(['starttls', 'implicit', 'none'] as const).map((value) => ({ value, label: t(`providers.tlsModes.${value}`), disabled: oauth && value === 'none' }))} value={d.tlsMode}
                onChange={(v) => { const tlsMode = v as Provider['tlsMode']; change({ tlsMode, ...(d.port === PORTS[d.tlsMode] && { port: PORTS[tlsMode] }) }); }} /></div>
            </Input.Wrapper></Option>
            {d.tlsMode === 'none' && d.auth === 'password' && <Alert color="orange">{t('providers.plainWarning')}</Alert>}
            {d.tlsMode !== 'none' && (
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <Option id="providers.certificate"><PickLink kind="certificate" {...info(t('providers.certificate'), t('providers.certificateHint'), 'certificates.md#for-a-provider')} placeholder={t('providers.noCertificate')} options={certificates} value={d.certificateId} error={error('certificateId')} onChange={(certificateId) => change({ certificateId })} /></Option>
                <Option id="providers.pin"><TextInput {...info(t('providers.pin'), t('providers.pinHint'))} {...text('certSha256')} /></Option>
              </SimpleGrid>
            )}
          </Stack>
        </Fieldset>
        <Option id="providers.senders"><TagsField label={t('providers.senders')} description={t('providers.sendersHint')} value={d.senders.split(' ').filter(Boolean)} error={error('senders')} onChange={(v) => change({ senders: v.join(' ') })} /></Option>
        <Fieldset legend={t('providers.limits')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <Option id="providers.connections"><NumberInput {...info(t('providers.connections'), t('providers.connectionsHint'))} min={1} max={50} allowDecimal={false} value={d.maxConnections} error={error('maxConnections')} onChange={(v) => change({ maxConnections: Number(v) })} /></Option>
            <Option id="providers.perMinute"><NumberInput {...info(t('providers.perMinute'), t('providers.perHint'))} min={0} max={1_000_000} allowDecimal={false} value={d.perMinute} error={error('perMinute')} onChange={(v) => change({ perMinute: Number(v) })} /></Option>
            <Option id="providers.perDay"><NumberInput {...info(t('providers.perDay'), t('providers.perHint'))} min={0} max={10_000_000} allowDecimal={false} value={d.perDay} error={error('perDay')} onChange={(v) => change({ perDay: Number(v) })} /></Option>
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
