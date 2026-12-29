import { ActionIcon, Alert, Badge, Button, Center, Code, CopyButton, Fieldset, Group, Input, Loader, NumberInput, SegmentedControl, SimpleGrid, Stack, Switch, TagsInput, Text, Textarea, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPlus, IconX } from '@tabler/icons-react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, ApiError, useRows, type Client } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from '../kit/Confirm';
import { DataTable, type Column } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { info } from '../kit/parts';
import { failed, useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';

const seen = (at: number | null) => (at ? <span title={exact(at)}>{when(at)}</span> : t('common.never'));

export function useDecide() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ ids, state }: { ids: number[]; state: 'approved' | 'denied' }) => { for (const id of ids) await api('PUT', `/clients/${id}/state`, { state }); },
    onError: failed,
    onSuccess: (_, x) => notifications.show({ message: t(`clients.${x.state}`), color: 'green' }),
    onSettled: () => qc.invalidateQueries(),
  });
}

function List({ waiting }: { waiting: boolean }) {
  const { data, error } = useRows<Client>('clients');
  const editor = useEditor(), remove = useRemove('clients'), decide = useDecide();
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  const act = (state: 'approved' | 'denied') => (rows: Client[]) => decide.mutate({ ids: rows.map((r) => r.id), state });
  const columns: Column<Client>[] = [
    { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (c) => c.name },
    ...(waiting ? [] : [{ key: 'state', title: t('common.status'), card: 'badge', filter: 'select', value: (c) => t(`clients.states.${c.state}`), render: (c) => <Group gap="xs" wrap="nowrap"><Badge variant="light" color={c.state === 'approved' ? 'green' : 'red'}>{t(`clients.states.${c.state}`)}</Badge>{c.capture && <Badge variant="light" color="blue">{t('mail.captured')}</Badge>}</Group> } satisfies Column<Client>]),
    { key: 'networks', title: t('clients.networks'), card: 'line', filter: 'text', value: (c) => c.networks.map(short).join(', ') },
    ...(waiting ? [] : [{ key: 'username', title: t('clients.user'), card: 'line', filter: 'text', value: (c) => c.username } satisfies Column<Client>]),
    { key: 'seen', title: t('clients.lastSeen'), card: 'line', value: (c) => c.lastSeenAt ?? 0, render: (c) => seen(c.lastSeenAt) },
  ];
  return (
    <Stack>
      {!waiting && <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('client', null)}>{t('clients.new')}</Button></Group>}
      <DataTable<Client> rows={(data ?? []).filter((c) => (c.state === 'pending') === waiting)} loading={!data} empty={t(waiting ? 'clients.waitingEmpty' : 'clients.empty')} id={(c) => String(c.id)} onOpen={(c) => editor.open('client', String(c.id))}
        bulk={waiting ? [{ label: t('clients.approve'), onClick: act('approved') }, { label: t('clients.deny'), onClick: act('denied') }] : undefined} onBulkDelete={(r) => void remove(r)}
        actions={[
          { label: t('clients.approve'), onClick: (c) => act('approved')([c]), hidden: (c) => c.state === 'approved' },
          { label: t('clients.deny'), onClick: (c) => act('denied')([c]), hidden: (c) => c.state === 'denied' },
          { label: t('common.delete'), color: 'red', onClick: (c) => void remove([c]) },
        ]}
        columns={columns} />
    </Stack>
  );
}
export const Clients = () => <List waiting={false} />;
export const WaitingClients = () => <List waiting />;

const PEM = /-----BEGIN CERTIFICATE-----[^-]+-----END CERTIFICATE-----/g;
/** Whole certificates, or one fingerprint in each line. */
const prints = (text: string) => [...(text.match(PEM) ?? []), ...text.replace(PEM, '').split('\n').map((x) => x.trim()).filter(Boolean)];

/** A network of the internet that is too large for one owner's devices. The dashboard warns by the same rule. */
export function wide(n: string) {
  const [ip, size] = n.trim().split('/'), bits = Number(size ?? 128);
  if (ip.includes(':')) return bits < 32 && !(bits >= 8 && /^f[cd]/i.test(ip));
  return bits < 16 && !(bits >= 8 && /^(10\.|127\.|172\.(1[6-9]|2\d|3[01])\.|192\.168\.)/.test(ip));
}

/** A single address needs no "/32". */
const short = (n: string) => n.replace(n.includes(':') ? /\/128$/ : /\/32$/, '');

function ClientEditor(p: EditorProps) {
  const row = useRows<Client>('clients').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <ClientForm {...p} row={row} />;
}
registerEditor('client', ClientEditor);

function ClientForm({ row, onClose, onSaved }: EditorProps & { row?: Client }) {
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', state: row?.state ?? 'approved', username: row?.username ?? '', networks: row?.networks.map(short) ?? [], certificates: row?.certificates ?? [], certText: row?.certificates.join('\n') ?? '', macs: row?.macs ?? [], capture: row?.capture ?? false, perMinute: row?.perMinute ?? 0, perHour: row?.perHour ?? 0, perDay: row?.perDay ?? 0, note: row?.note ?? '', version: row?.version ?? 0 });
  const confirm = useConfirm();
  const submit = async () => {
    const open = d.networks.filter((n) => wide(n) && !(row?.state === 'approved' && row.networks.map(short).includes(n)));
    if (d.state === 'approved' && open.length && !(await confirm({ title: t('clients.openTitle'), body: t('clients.openText'), list: open, listTitle: t('clients.openList'), confirmLabel: t('common.save'), danger: true, typed: t('clients.openWord') }))) return;
    save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/clients/${row.id}` : '/clients', { ...d, certText: undefined }), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  };
  const number = (key: 'perMinute' | 'perHour' | 'perDay') => <NumberInput label={t(`clients.${key}`)} min={0} max={10_000_000} allowDecimal={false} value={d[key]} error={error(key)} onChange={(v) => set({ [key]: Number(v) })} />;
  return (
    <EditorWindow title={d.name || t('clients.new')} dirty={dirty} saving={save.isPending} onSave={() => void submit()}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Input.Wrapper label={t('clients.state')} labelElement="div">
          <div><SegmentedControl aria-label={t('clients.state')} data={(['approved', 'denied', ...(row?.state === 'pending' ? ['pending' as const] : [])] as const).map((value) => ({ value, label: t(`clients.states.${value}`) }))} value={d.state} onChange={(v) => set({ state: v as Client['state'] })} /></div>
        </Input.Wrapper>
        <TagsInput label={t('clients.networks')} description={t('clients.networksHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} placeholder={d.networks.length ? undefined : t('clients.networksAdd')} splitChars={[',', ' ', ';']} value={d.networks} error={error('networks')} onChange={(networks) => set({ networks })} />
        <div>
          <TagsInput {...info(t('clients.macs'), t('clients.macsHint'))} splitChars={[',', ' ', ';']} value={d.macs} error={error('macs')} onChange={(macs) => set({ macs })} />
          {row?.near && !d.macs.includes(row.near) && <Group gap="xs" mt={4}><Text size="xs" c="dimmed">{t('clients.near', { mac: row.near })}</Text><Button size="compact-xs" variant="subtle" onClick={() => set({ macs: [...d.macs, row.near] })}>{t('clients.useMac')}</Button></Group>}
        </div>
        <TextInput label={t('clients.user')} autoComplete="off" description={t('clients.userHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} maxLength={100} value={d.username} error={error('username')} onChange={(e) => set({ username: e.currentTarget.value })} />
        {row?.username && <Passwords client={row} />}
        <Textarea {...info(t('clients.certificates'), t('clients.certificatesHint'))} autosize minRows={1} maxRows={6} spellCheck={false} value={d.certText} error={error('certificates')} onChange={(e) => set({ certText: e.currentTarget.value, certificates: prints(e.currentTarget.value) })} />
        <Switch label={t('clients.capture')} description={t('clients.captureHint')} checked={d.capture} onChange={(e) => set({ capture: e.currentTarget.checked })} />
        <Fieldset legend={t('clients.limits')}>
          <SimpleGrid cols={{ base: 1, xs: 3 }}>{number('perMinute')}{number('perHour')}{number('perDay')}</SimpleGrid>
          <Text size="xs" c="dimmed" mt={4}>{t('clients.limitsHint')}</Text>
        </Fieldset>
        <Textarea label={t('common.note')} autosize minRows={1} maxRows={5} maxLength={2000} value={d.note} error={error('note')} onChange={(e) => set({ note: e.currentTarget.value })} />
      </Stack>
    </EditorWindow>
  );
}

/** They work apart from Save: a password exists as soon as it is shown. */
function Passwords({ client }: { client: Client }) {
  const qc = useQueryClient(), confirm = useConfirm();
  const [label, setLabel] = useState('');
  const make = useMutation({
    mutationFn: () => api<{ password: string }>('POST', `/clients/${client.id}/passwords`, { label }),
    onSuccess: () => { setLabel(''); void qc.invalidateQueries(); },
  });
  const drop = async (p: Client['passwords'][number]) => {
    if (!(await confirm({ title: t('clients.passwordDelete', { name: p.label }), body: t('clients.passwordDeleteText'), confirmLabel: t('common.delete'), danger: true }))) return;
    await api('DELETE', `/clients/${client.id}/passwords/${p.id}`).catch(failed);
    void qc.invalidateQueries();
  };
  const wrong = make.error instanceof ApiError ? make.error.field('label') ?? make.error.message : undefined;
  return (
    <Fieldset legend={t('clients.passwords')}>
      <Stack gap="xs">
        {make.data && (
          <Alert color="green" title={t('clients.passwordOnce')}>
            <Group gap="xs"><Code fz="md">{make.data.password}</Code><CopyButton value={make.data.password}>{({ copied, copy }) => <Button size="compact-sm" variant="light" onClick={copy}>{t(copied ? 'common.copied' : 'common.copy')}</Button>}</CopyButton></Group>
          </Alert>
        )}
        {client.passwords.map((p) => (
          <Group key={p.id} justify="space-between" wrap="nowrap">
            <Text size="sm">{p.label}</Text>
            <Group gap="xs" wrap="nowrap"><Text size="sm" c="dimmed" component="div">{t('clients.passwordUsed')}: {seen(p.lastUsedAt)}</Text><ActionIcon variant="subtle" color="red" aria-label={t('clients.passwordDelete', { name: p.label })} onClick={() => void drop(p)}><IconX size={16} /></ActionIcon></Group>
          </Group>
        ))}
        <Group align="flex-start" wrap="nowrap">
          <TextInput style={{ flex: 1 }} aria-label={t('clients.passwordLabel')} placeholder={t('clients.passwordLabel')} description={t('clients.passwordLabelHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} maxLength={100} value={label} error={wrong} onChange={(e) => { setLabel(e.currentTarget.value); if (make.error) make.reset(); }} />
          <Button variant="light" disabled={!label.trim()} loading={make.isPending} onClick={() => make.mutate()}>{t('clients.passwordMake')}</Button>
        </Group>
      </Stack>
    </Fieldset>
  );
}
