import { Alert, Badge, Button, Center, Fieldset, Group, Input, Loader, NumberInput, SegmentedControl, Select, SimpleGrid, Stack, Switch, TagsInput, Textarea, TextInput, Tooltip } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, useRows, type Certificate, type Listener } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { Info, info } from '../kit/parts';
import { failed, useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';

const status = (l: Listener) => (l.enabled ? (l.problem ? 'listeners.down' : 'listeners.working') : 'common.off');

export function Listeners() {
  const { data, error } = useRows<Listener>('listeners');
  const editor = useEditor(), remove = useRemove('listeners');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('listener', null)}>{t('listeners.new')}</Button></Group>
      <DataTable<Listener> rows={data ?? []} loading={!data} empty={t('listeners.empty')} id={(l) => String(l.id)} onOpen={(l) => editor.open('listener', String(l.id))} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (l) => void remove([l]) }]}
        columns={[
          { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (l) => l.name },
          { key: 'bind', title: t('listeners.bind'), card: 'line', filter: 'text', value: (l) => l.bind },
          { key: 'tls', title: t('listeners.tls'), card: 'line', filter: 'select', value: (l) => t(`listeners.tlsModes.${l.tlsMode}`) },
          { key: 'auth', title: t('listeners.auth'), card: 'line', filter: 'select', value: (l) => t(`listeners.authModes.${l.authMode}`) },
          { key: 'state', title: t('common.status'), card: 'badge', filter: 'select', value: (l) => t(status(l)), render: (l) => <Tooltip label={l.problem} disabled={!l.problem} multiline maw={300}><Badge variant="light" color={l.enabled ? (l.problem ? 'red' : 'green') : 'gray'}>{t(status(l))}</Badge></Tooltip> },
          { key: 'updated', title: t('common.updated'), value: (l) => l.updatedAt, render: (l) => <span title={exact(l.updatedAt)}>{when(l.updatedAt)}</span> },
        ]} />
    </Stack>
  );
}

const blank = { name: '', enabled: true, bind: '', tlsMode: 'starttls' as Listener['tlsMode'], authMode: 'optional' as Listener['authMode'], unknownClients: 'refuse' as Listener['unknownClients'], clientCerts: 'none' as Listener['clientCerts'], trustedProxies: '', tag: '', certificateId: null as number | null, maxSizeMb: 25, maxRecipients: 100, maxConnections: 50, timeoutSeconds: 300, version: 0 };

function ListenerEditor(p: EditorProps) {
  const row = useRows<Listener>('listeners').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <ListenerForm {...p} row={row} />;
}
registerEditor('listener', ListenerEditor);

function ListenerForm({ row, onClose, onSaved }: EditorProps & { row?: Listener }) {
  const certificates = useRows<Certificate>('certificates').data ?? [];
  const { d, set, error, save, dirty } = useForm(row ? Object.fromEntries(Object.keys(blank).map((k) => [k, row[k as keyof Listener]])) as typeof blank : blank);
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/listeners/${row.id}` : '/listeners', d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const number = (key: 'maxSizeMb' | 'maxRecipients' | 'maxConnections' | 'timeoutSeconds', label: string, min: number, max: number, suffix?: string) => <NumberInput label={t(`listeners.${label}`)} min={min} max={max} allowDecimal={false} suffix={suffix} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: Number(v) })} />;
  return (
    <EditorWindow title={d.name || t('listeners.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        {row?.enabled && row.problem && <Alert color="red" title={t('listeners.down')}>{row.problem}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
          <TextInput label={t('listeners.bind')} required description={t('listeners.bindHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} value={d.bind} error={error('bind')} onChange={(e) => set({ bind: e.currentTarget.value })} />
        </SimpleGrid>
        <Switch label={t('providers.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Select {...info(t('listeners.tls'), t('listeners.tlsHint'))} allowDeselect={false} data={(['none', 'starttls', 'starttls_required', 'implicit'] as const).map((value) => ({ value, label: t(`listeners.tlsModes.${value}`) }))} value={d.tlsMode} onChange={(v) => set({ tlsMode: v as Listener['tlsMode'] })} />
          {d.tlsMode !== 'none' && <Select {...info(t('listeners.certificate'), t('listeners.certificateHint'))} allowDeselect={false} data={[{ value: '0', label: t('listeners.ownCertificate') }, ...certificates.filter((c) => !c.selfMade).map((c) => ({ value: String(c.id), label: c.name }))]} value={String(d.certificateId ?? 0)} error={error('certificateId')} onChange={(v) => set({ certificateId: Number(v) || null })} />}
        </SimpleGrid>
        {d.tlsMode === 'none' && <Alert color="orange">{t('listeners.plainWarning')}</Alert>}
        <Choice label={t('listeners.auth')} hint={t('listeners.authHint')} data={(['none', 'optional', 'required'] as const).map((value) => ({ value, label: t(`listeners.authModes.${value}`) }))} value={d.authMode} onChange={(authMode) => set({ authMode })} />
        <Choice label={t('listeners.unknown')} hint={t('listeners.unknownHint')} data={(['refuse', 'hold'] as const).map((value) => ({ value, label: t(`listeners.unknownModes.${value}`) }))} value={d.unknownClients} onChange={(unknownClients) => set({ unknownClients })} />
        {d.tlsMode !== 'none' && <Choice label={t('listeners.clientCerts')} hint={t('listeners.clientCertsHint')} error={error('clientCerts')} data={(['none', 'optional', 'required'] as const).map((value) => ({ value, label: t(`listeners.clientCertModes.${value}`) }))} value={d.clientCerts} onChange={(clientCerts) => set({ clientCerts })} />}
        <TagsInput label={t('listeners.proxies')} description={t('listeners.proxiesHint')} splitChars={[',', ' ', ';']} value={d.trustedProxies.split(' ').filter(Boolean)} error={error('trustedProxies')} onChange={(v) => set({ trustedProxies: v.join(' ') })} />
        <TextInput label={t('listeners.tag')} description={t('listeners.tagHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} maxLength={100} value={d.tag} error={error('tag')} onChange={(e) => set({ tag: e.currentTarget.value })} />
        <Fieldset legend={t('listeners.limits')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            {number('maxSizeMb', 'size', 1, 200, t('common.megabytes'))}
            {number('maxRecipients', 'recipients', 1, 1000)}
            {number('maxConnections', 'connections', 1, 1000)}
            {number('timeoutSeconds', 'timeout', 10, 3600, t('common.seconds'))}
          </SimpleGrid>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}

const Choice = <T extends string>({ label, hint, error, data, value, onChange }: { label: string; hint: string; error?: string; data: { value: T; label: string }[]; value: T; onChange: (v: T) => void }) => (
  <Input.Wrapper label={<>{label}<Info text={hint} /></>} labelElement="div" error={error}><div><SegmentedControl aria-label={label} data={data} value={value} onChange={(v) => onChange(v as T)} /></div></Input.Wrapper>
);

const MONTH = 30 * 24 * 3600_000;
const validity = (c: Certificate) => (c.expiresAt < Date.now() ? 'certificates.expired' : c.expiresAt < Date.now() + MONTH ? 'certificates.soon' : null);

const source = (c: Certificate) => t(`certificates.${c.acmeNames ? (c.acmeProblem ? 'failed' : c.acmeIssued ? 'automatic' : 'fetching') : c.selfMade ? 'selfMade' : 'pasted'}`);

export function Certificates() {
  const { data, error } = useRows<Certificate>('certificates');
  const editor = useEditor(), remove = useRemove('certificates');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('certificate', null)}>{t('certificates.new')}</Button></Group>
      <DataTable<Certificate> rows={data ?? []} loading={!data} id={(c) => String(c.id)} onOpen={(c) => editor.open('certificate', String(c.id))} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (c) => void remove([c]) }]}
        columns={[
          { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (c) => c.name },
          { key: 'names', title: t('certificates.names'), card: 'line', filter: 'text', value: (c) => [...new Set([c.subject, ...c.names])].filter(Boolean).join(', ') },
          { key: 'source', title: t('certificates.source'), card: 'line', filter: 'select', value: source, render: (c) => <Tooltip label={c.acmeProblem} disabled={!c.acmeProblem} multiline maw={300}><Badge variant="light" color={c.acmeProblem ? 'red' : c.acmeNames && !c.acmeIssued ? 'blue' : 'gray'}>{source(c)}</Badge></Tooltip> },
          { key: 'expires', title: t('certificates.expires'), card: 'line', value: (c) => c.expiresAt, render: (c) => { const v = validity(c); return <Group gap="xs">{exact(c.expiresAt)}{v && <Badge variant="light" color="orange">{t(v)}</Badge>}</Group>; } },
        ]} />
    </Stack>
  );
}

function CertificateEditor(p: EditorProps) {
  const row = useRows<Certificate>('certificates').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <CertificateForm {...p} row={row} />;
}
registerEditor('certificate', CertificateEditor);

const ORDER: ('label' | 'input' | 'description' | 'error')[] = ['label', 'input', 'description', 'error'];

function CertificateForm({ row, onClose, onSaved }: EditorProps & { row?: Certificate }) {
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', fetch: !row || !!row.acmeNames, acmeNames: row?.acmeNames.split(' ').filter(Boolean) ?? [], certPem: row && !row.acmeNames ? row.certPem : '', keyPem: '', version: row?.version ?? 0 });
  const body = { name: d.name, version: d.version, ...(d.fetch ? { acmeNames: d.acmeNames } : { certPem: d.certPem, keyPem: d.keyPem }) };
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/certificates/${row.id}` : '/certificates', body), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const qc = useQueryClient();
  const again = useMutation({ mutationFn: () => api('POST', `/certificates/${row!.id}/fetch`), onError: failed, onSuccess: () => qc.invalidateQueries({ queryKey: ['certificates'] }) });
  const pem = { autosize: true, minRows: 4, maxRows: 10, spellCheck: false, styles: { input: { fontFamily: 'var(--mantine-font-family-monospace)' } }, inputWrapperOrder: ORDER };
  return (
    <EditorWindow title={d.name || t('certificates.new')} dirty={dirty} saving={save.isPending} onSave={submit}
      footer={row?.acmeProblem && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={again.isPending} onClick={() => again.mutate()}>{t('certificates.fetchNow')}</Button>}>
      <Stack gap="sm">
        {row?.acmeProblem && <Alert color="red" title={t('certificates.failed')}>{row.acmeProblem} ({when(row.acmeTriedAt)})</Alert>}
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Input.Wrapper label={t('certificates.source')} labelElement="div"><div><SegmentedControl aria-label={t('certificates.source')} data={[{ value: 'fetch', label: t('certificates.byItself') }, { value: 'paste', label: t('certificates.paste') }]} value={d.fetch ? 'fetch' : 'paste'} onChange={(v) => set({ fetch: v === 'fetch' })} /></div></Input.Wrapper>
        {d.fetch ? (
          <>
            <TagsInput label={t('certificates.names')} required description={t('certificates.namesHint')} inputWrapperOrder={ORDER} splitChars={[',', ' ', ';']} value={d.acmeNames} error={error('acmeNames')} onChange={(acmeNames) => set({ acmeNames })} />
            <Alert color="blue">{t('certificates.how')}</Alert>
          </>
        ) : (
          <>
            <Textarea {...pem} label={t('certificates.cert')} required description={t('certificates.certHint')} value={d.certPem} error={error('certPem')} onChange={(e) => set({ certPem: e.currentTarget.value })} />
            <Textarea {...pem} label={t('certificates.key')} required={!row || !!row.acmeNames} autoComplete="off" description={t(row && !row.acmeNames ? 'certificates.keyKept' : 'certificates.keyHint')} value={d.keyPem} error={error('keyPem')} onChange={(e) => set({ keyPem: e.currentTarget.value })} />
          </>
        )}
      </Stack>
    </EditorWindow>
  );
}
