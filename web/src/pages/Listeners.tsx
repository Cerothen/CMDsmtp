import { Alert, Badge, Button, Fieldset, Group, Input, NumberInput, SegmentedControl, Select, SimpleGrid, Stack, Switch, Textarea, TextInput, Tooltip } from '@mantine/core';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, useRows, type Certificate, type Listener, saveItem } from '../api/client';
import { t } from '../i18n';
import { EditorWindow } from '../kit/EditorStack';
import { Info, info } from '../kit/parts';
import { failed, useForm } from '../kit/useForm';
import { TagsField } from '../kit/TagsField';
import { ItemList, nameColumn, updatedColumn } from '../kit/ItemList';
import { registerItem, type ItemProps } from '../kit/ItemEditor';
import { exact, when } from '../lib/format';
import { PickLink } from '../kit/Links';
import { useCertificateUses } from '../app/uses';
import { Option } from '../kit/Option';

const status = (l: Listener) => (l.enabled ? (l.problem ? 'listeners.down' : 'listeners.working') : 'common.off');

export function Listeners() {
  return (
    <ItemList<Listener> kind="listeners" editor="listener" columns={[
      nameColumn(),
      { key: 'bind', title: t('listeners.bind'), card: 'line', filter: 'text', value: (l) => l.bind },
      { key: 'tls', title: t('listeners.tls'), card: 'line', filter: 'select', value: (l) => t(`listeners.tlsModes.${l.tlsMode}`) },
      { key: 'auth', title: t('listeners.auth'), card: 'line', filter: 'select', value: (l) => t(`listeners.authModes.${l.authMode}`) },
      { key: 'state', title: t('common.status'), card: 'badge', filter: 'select', value: (l) => t(status(l)), render: (l) => <Tooltip label={l.problem} disabled={!l.problem} multiline maw={300}><Badge variant="light" color={l.enabled ? (l.problem ? 'red' : 'green') : 'gray'}>{t(status(l))}</Badge></Tooltip> },
      updatedColumn(),
    ]} />
  );
}

const blank = { name: '', enabled: true, bind: '', tlsMode: 'starttls' as Listener['tlsMode'], authMode: 'optional' as Listener['authMode'], unknownClients: 'refuse' as Listener['unknownClients'], clientCerts: 'none' as Listener['clientCerts'], trustedProxies: '', tag: '', certificateId: null as number | null, maxSizeMb: 25, maxRecipients: 100, maxConnections: 50, timeoutSeconds: 300, version: 0 };

registerItem<Listener>('listener', 'listeners', ListenerForm);

function ListenerForm({ row, onClose, onSaved }: ItemProps<Listener>) {
  const certificates = useRows<Certificate>('certificates').data ?? [];
  const { d, set, error, save, dirty } = useForm(row ? Object.fromEntries(Object.keys(blank).map((k) => [k, row[k as keyof Listener]])) as typeof blank : blank);
  const submit = () => save.mutate(() => saveItem('listeners', row, d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const number = (key: 'maxSizeMb' | 'maxRecipients' | 'maxConnections' | 'timeoutSeconds', label: string, min: number, max: number, suffix?: string) => <NumberInput {...info(t(`listeners.${label}`), t(`listeners.${label}Hint`))} min={min} max={max} allowDecimal={false} suffix={suffix} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: Number(v) })} />;
  return (
    <EditorWindow title={d.name || t('listeners.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        {row?.enabled && row.problem && <Alert color="red" title={t('listeners.down')}>{row.problem}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
          <Option id="listeners.bind"><TextInput label={t('listeners.bind')} required description={t('listeners.bindHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.bind} error={error('bind')} onChange={(e) => set({ bind: e.currentTarget.value })} /></Option>
        </SimpleGrid>
        <Switch label={t('providers.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Option id="listeners.tls"><Select {...info(t('listeners.tls'), t('listeners.tlsHint'))} allowDeselect={false} data={(['none', 'starttls', 'starttls_required', 'implicit'] as const).map((value) => ({ value, label: t(`listeners.tlsModes.${value}`) }))} value={d.tlsMode} onChange={(v) => set({ tlsMode: v as Listener['tlsMode'] })} /></Option>
          {d.tlsMode !== 'none' && <Option id="listeners.certificate"><PickLink kind="certificate" {...info(t('listeners.certificate'), t('listeners.certificateHint'), 'certificates.md')} placeholder={t('listeners.ownCertificate')} options={certificates.filter((c) => !c.selfMade)} value={d.certificateId} error={error('certificateId')} onChange={(certificateId) => set({ certificateId })} /></Option>}
        </SimpleGrid>
        {d.tlsMode === 'none' && <Alert color="orange">{t('listeners.plainWarning')}</Alert>}
        <Option id="listeners.auth"><Choice label={t('listeners.auth')} hint={t('listeners.authHint')} data={(['none', 'optional', 'required'] as const).map((value) => ({ value, label: t(`listeners.authModes.${value}`) }))} value={d.authMode} onChange={(authMode) => set({ authMode })} /></Option>
        <Option id="listeners.unknown"><Choice label={t('listeners.unknown')} hint={t('listeners.unknownHint')} more="listeners.md#somebody-unknown" data={(['refuse', 'hold'] as const).map((value) => ({ value, label: t(`listeners.unknownModes.${value}`) }))} value={d.unknownClients} onChange={(unknownClients) => set({ unknownClients })} /></Option>
        {d.tlsMode !== 'none' && <Option id="listeners.clientCerts"><Choice label={t('listeners.clientCerts')} hint={t('listeners.clientCertsHint')} more="listeners.md#client-certificates" error={error('clientCerts')} data={(['none', 'optional', 'required'] as const).map((value) => ({ value, label: t(`listeners.clientCertModes.${value}`) }))} value={d.clientCerts} onChange={(clientCerts) => set({ clientCerts })} /></Option>}
        <Option id="listeners.proxies"><TagsField label={t('listeners.proxies')} description={t('listeners.proxiesHint')} value={d.trustedProxies.split(' ').filter(Boolean)} error={error('trustedProxies')} onChange={(v) => set({ trustedProxies: v.join(' ') })} /></Option>
        <Option id="listeners.tag"><TextInput label={t('listeners.tag')} description={t('listeners.tagHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} maxLength={100} value={d.tag} error={error('tag')} onChange={(e) => set({ tag: e.currentTarget.value })} /></Option>
        <Fieldset legend={t('listeners.limits')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <Option id="listeners.size">{number('maxSizeMb', 'size', 1, 200, t('common.megabytes'))}</Option>
            <Option id="listeners.recipients">{number('maxRecipients', 'recipients', 1, 1000)}</Option>
            <Option id="listeners.connections">{number('maxConnections', 'connections', 1, 1000)}</Option>
            <Option id="listeners.timeout">{number('timeoutSeconds', 'timeout', 10, 3600, t('common.seconds'))}</Option>
          </SimpleGrid>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}

const Choice = <T extends string>({ label, hint, more, error, data, value, onChange }: { label: string; hint: string; more?: string; error?: string; data: { value: T; label: string }[]; value: T; onChange: (v: T) => void }) => (
  <Input.Wrapper label={<>{label}<Info text={hint} more={more} /></>} labelElement="div" error={error}><div><SegmentedControl aria-label={label} data={data} value={value} onChange={(v) => onChange(v as T)} /></div></Input.Wrapper>
);

const MONTH = 30 * 24 * 3600_000;
const validity = (c: Certificate) => (c.expiresAt < Date.now() ? 'certificates.expired' : c.expiresAt < Date.now() + MONTH ? 'certificates.soon' : null);

const source = (c: Certificate) => t(`certificates.${c.acmeNames ? (c.acmeProblem ? 'failed' : c.acmeIssued ? 'automatic' : 'fetching') : c.selfMade ? 'selfMade' : 'pasted'}`);

export function Certificates() {
  return (
    <ItemList<Certificate> kind="certificates" editor="certificate" usesOf={useCertificateUses()} columns={[
      nameColumn(),
      { key: 'names', title: t('certificates.names'), card: 'line', filter: 'text', value: (c) => [...new Set([c.subject, ...c.names])].filter(Boolean).join(', ') },
      { key: 'source', title: t('certificates.source'), card: 'line', filter: 'select', value: source, render: (c) => <Tooltip label={c.acmeProblem} disabled={!c.acmeProblem} multiline maw={300}><Badge variant="light" color={c.acmeProblem ? 'red' : c.acmeNames && !c.acmeIssued ? 'blue' : 'gray'}>{source(c)}</Badge></Tooltip> },
      { key: 'expires', title: t('certificates.expires'), card: 'line', value: (c) => c.expiresAt, render: (c) => { const v = validity(c); return <Group gap="xs">{exact(c.expiresAt)}{v && <Badge variant="light" color="orange">{t(v)}</Badge>}</Group>; } },
    ]} />
  );
}

registerItem<Certificate>('certificate', 'certificates', CertificateForm);

const ORDER: ('label' | 'input' | 'description' | 'error')[] = ['label', 'input', 'description', 'error'];

function CertificateForm({ row, onClose, onSaved }: ItemProps<Certificate>) {
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', fetch: !row || !!row.acmeNames, acmeNames: row?.acmeNames.split(' ').filter(Boolean) ?? [], certPem: row && !row.acmeNames ? row.certPem : '', keyPem: '', version: row?.version ?? 0 });
  const body = { name: d.name, version: d.version, ...(d.fetch ? { acmeNames: d.acmeNames } : { certPem: d.certPem, keyPem: d.keyPem }) };
  const submit = () => save.mutate(() => saveItem('certificates', row, body), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const qc = useQueryClient();
  const again = useMutation({ mutationFn: () => api('POST', `/certificates/${row!.id}/fetch`), onError: failed, onSuccess: () => qc.invalidateQueries({ queryKey: ['certificates'] }) });
  const pem = { autosize: true, minRows: 4, maxRows: 10, spellCheck: false, styles: { input: { fontFamily: 'var(--mantine-font-family-monospace)' } }, inputWrapperOrder: ORDER };
  return (
    <EditorWindow title={d.name || t('certificates.new')} dirty={dirty} saving={save.isPending} onSave={submit}
      footer={row?.acmeProblem && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={again.isPending} onClick={() => again.mutate()}>{t('certificates.fetchNow')}</Button>}>
      <Stack gap="sm">
        {row?.acmeProblem && <Alert color="red" title={t('certificates.failed')}>{row.acmeProblem} ({when(row.acmeTriedAt)})</Alert>}
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Option id="certificates.source"><Input.Wrapper label={<>{t('certificates.source')}<Info text={t('certificates.sourceHint')} /></>} labelElement="div"><div><SegmentedControl aria-label={t('certificates.source')} data={[{ value: 'fetch', label: t('certificates.byItself') }, { value: 'paste', label: t('certificates.paste') }]} value={d.fetch ? 'fetch' : 'paste'} onChange={(v) => set({ fetch: v === 'fetch' })} /></div></Input.Wrapper></Option>
        {d.fetch ? (
          <>
            <Option id="certificates.names"><TagsField label={t('certificates.names')} required description={t('certificates.namesHint')} value={d.acmeNames} error={error('acmeNames')} onChange={(acmeNames) => set({ acmeNames })} /></Option>
            <Alert color="blue">{t('certificates.how')}</Alert>
          </>
        ) : (
          <>
            <Option id="certificates.cert"><Textarea {...pem} label={t('certificates.cert')} required description={t('certificates.certHint')} value={d.certPem} error={error('certPem')} onChange={(e) => set({ certPem: e.currentTarget.value })} /></Option>
            <Option id="certificates.key"><Textarea {...pem} label={t('certificates.key')} required={!row || !!row.acmeNames} autoComplete="off" description={t(row && !row.acmeNames ? 'certificates.keyKept' : 'certificates.keyHint')} value={d.keyPem} error={error('keyPem')} onChange={(e) => set({ keyPem: e.currentTarget.value })} /></Option>
          </>
        )}
      </Stack>
    </EditorWindow>
  );
}
