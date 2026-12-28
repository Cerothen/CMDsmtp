import { ActionIcon, Alert, Badge, Button, Center, Checkbox, Fieldset, Group, Loader, Select, SimpleGrid, Stack, Switch, Text, Textarea, TextInput, NumberInput, SegmentedControl } from '@mantine/core';
import { IconPlus, IconTrash, IconX } from '@tabler/icons-react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, useRows, type Action, type Condition, type Conditions, type FailoverGroup, type Provider, type Route, type Transform } from '../api/client';
import { t } from '../i18n';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { info } from '../kit/parts';
import { Sortable } from '../kit/Sortable';
import { failed, useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';

const TEXTS = ['contains', 'is', 'wildcard', 'regex'];
const FIELDS: Record<string, string[]> = {
  recipient: TEXTS, sender: TEXTS, from: TEXTS, subject: TEXTS, body: ['contains', 'regex'], attachment: ['exists', ...TEXTS], header: ['exists', ...TEXTS], size: ['over', 'under'],
  client: TEXTS, ip: ['network'], auth: ['is'], listener: TEXTS, tag: TEXTS,
};
const AUTH = ['address', 'password', 'certificate'];
const KINDS = ['subject_prefix', 'subject_replace', 'body_append', 'body_replace', 'header_set', 'header_add', 'header_replace', 'header_remove', 'sender', 'bcc'];

const opText = (c: Condition) => t(`rules.${c.not ? 'notOps' : 'ops'}.${c.op}`);
export function describe(c: Conditions) {
  if (!c.list.length) return t('rules.everyMail');
  const one = (x: Condition) => {
    const value = x.op === 'exists' ? '' : x.field === 'auth' ? t(`rules.auth.${x.value}`) : x.field === 'size' ? `${x.value} KB` : x.value;
    return [x.field === 'header' ? x.header : t(`rules.fields.${x.field}`), opText(x), value].filter(Boolean).join(' ');
  };
  return c.list.map(one).join(` ${t(c.any ? 'rules.or' : 'rules.and')} `);
}

/** Both kinds of rules: an ordered list where the switch, the order and deleting work at once. */
function RuleList<T extends Route | Transform>({ kind, editor: name, result }: { kind: 'routes' | 'transforms'; editor: string; result: (row: T) => string }) {
  const { data, error } = useRows<T>(kind);
  const editor = useEditor(), remove = useRemove(kind), qc = useQueryClient();
  const show = (rows: T[]) => qc.setQueryData([kind], rows);
  const change = useMutation({ mutationFn: (f: () => Promise<unknown>) => f(), onError: failed, onSettled: () => qc.invalidateQueries() });
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  const order = (ids: number[]) => {
    show(ids.map((id) => data!.find((r) => r.id === id)!));
    change.mutate(() => api('PUT', `/${kind}-order`, { ids }));
  };
  const toggle = ({ updatedAt: _, ...r }: T) => {
    show(data!.map((x) => (x.id === r.id ? { ...x, enabled: !x.enabled } : x)));
    change.mutate(() => api('PUT', `/${kind}/${r.id}`, { ...r, enabled: !r.enabled }));
  };
  return (
    <Stack>
      <Group justify="space-between" align="flex-start" wrap="nowrap">
        <Text size="sm" c="dimmed">{t(`${kind}.how`)}</Text>
        <Button style={{ flexShrink: 0 }} leftSection={<IconPlus size={16} />} onClick={() => editor.open(name, null)}>{t(`${kind}.new`)}</Button>
      </Group>
      {!data && <Center py="md"><Loader size="sm" /></Center>}
      {data?.length === 0 && <Text size="sm" c="dimmed" ta="center" py="md">{t(`${kind}.empty`)}</Text>}
      {data && <div><Sortable onOrder={order} items={data.map((r) => ({
        id: r.id, name: r.name,
        content: (
          <Group gap="sm" wrap="nowrap">
            <Switch size="sm" aria-label={t('rules.enable', { name: r.name })} checked={r.enabled} onChange={() => toggle(r)} />
            <Stack gap={0} style={{ flex: 1, minWidth: 0, cursor: 'pointer' }} role="button" tabIndex={0} aria-label={t('rules.open', { name: r.name })} onClick={() => editor.open(name, String(r.id))} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); editor.open(name, String(r.id)); } }}>
              <Text size="sm" fw={600} truncate c={r.enabled ? undefined : 'dimmed'}>{r.name}</Text>
              <Text size="xs" c="dimmed" lineClamp={2}>{describe(r.conditions)}</Text>
              <Text size="xs" lineClamp={2}>{result(r)}</Text>
            </Stack>
          </Group>
        ),
        buttons: <ActionIcon variant="subtle" color="red" aria-label={t('rules.delete', { name: r.name })} onClick={() => void remove([r])}><IconTrash size={16} /></ActionIcon>,
      }))} /></div>}
    </Stack>
  );
}

export function Routes() {
  const providers = useRows<Provider>('providers').data ?? [], groups = useRows<FailoverGroup>('groups').data ?? [];
  return <RuleList<Route> kind="routes" editor="route" result={(r) => {
    const name = r.destination === 'provider' ? providers.find((p) => p.id === r.providerId)?.name : groups.find((g) => g.id === r.groupId)?.name;
    return t(`routes.to.${r.destination}`, { name: name ?? '…' });
  }} />;
}
export const Transforms = () => <RuleList<Transform> kind="transforms" editor="transform" result={(r) => r.actions.map((a) => [t(`transforms.kinds.${a.kind}`), a.header].filter(Boolean).join(' ')).join(', ')} />;

function ConditionsEditor({ value, error, onChange }: { value: Conditions; error: (path: string) => string | undefined; onChange: (c: Conditions) => void }) {
  const put = (i: number, x: Partial<Condition>) => onChange({ ...value, list: value.list.map((c, k) => (k === i ? { ...c, ...x } : c)) });
  return (
    <Fieldset legend={t('rules.conditions')}>
      <Stack gap="sm">
        {value.list.length > 1 && <div><SegmentedControl aria-label={t('rules.conditions')} data={[{ value: 'all', label: t('rules.all') }, { value: 'any', label: t('rules.any') }]} value={value.any ? 'any' : 'all'} onChange={(v) => onChange({ ...value, any: v === 'any' })} /></div>}
        {value.list.length === 0 && <Text size="sm" c="dimmed">{t('rules.noConditions')}</Text>}
        {value.list.map((c, i) => {
          const e = (key: string) => error(`conditions.${i}.${key}`), n = { n: i + 1 };
          const ops = FIELDS[c.field].flatMap((op) => [{ value: op, label: t(`rules.ops.${op}`) }, ...(op === 'over' || op === 'under' ? [] : [{ value: `!${op}`, label: t(`rules.notOps.${op}`) }])]);
          return (
            <Group key={i} align="flex-start" gap="xs" role="group" aria-label={t('rules.condition', n)}>
              <Select flex="1 1 150px" aria-label={t('rules.field')} allowDeselect={false} maxDropdownHeight={320} data={Object.keys(FIELDS).map((f) => ({ value: f, label: t(`rules.fields.${f}`) }))} value={c.field} error={e('field')}
                onChange={(field) => put(i, { field: field!, op: FIELDS[field!].includes(c.op) ? c.op : FIELDS[field!][0], header: '', value: field === 'auth' ? 'address' : c.field === 'auth' ? '' : c.value, not: false })} />
              {c.field === 'header' && <TextInput flex="1 1 120px" aria-label={t('rules.header')} placeholder="X-Priority" value={c.header ?? ''} error={e('header')} onChange={(x) => put(i, { header: x.currentTarget.value })} />}
              <Select flex="1 1 150px" aria-label={t('rules.op')} allowDeselect={false} data={ops} value={(c.not ? '!' : '') + c.op} error={e('op')} onChange={(v) => put(i, { not: v!.startsWith('!'), op: v!.replace('!', '') })} />
              {c.op === 'exists' ? null : c.field === 'auth' ? <Select flex="2 1 180px" aria-label={t('rules.value')} allowDeselect={false} data={AUTH.map((value) => ({ value, label: t(`rules.auth.${value}`) }))} value={c.value} onChange={(v) => put(i, { value: v! })} />
                : c.field === 'size' ? <NumberInput flex="2 1 180px" aria-label={t('rules.value')} min={0} max={1 << 20} allowDecimal={false} suffix=" KB" value={c.value} error={e('value')} onChange={(v) => put(i, { value: String(v) })} />
                  : <TextInput flex="2 1 180px" aria-label={t('rules.value')} placeholder={c.op === 'wildcard' ? '*@example.com' : c.op === 'network' ? '192.168.1.0/24' : undefined} value={c.value} error={e('value')} onChange={(x) => put(i, { value: x.currentTarget.value })} />}
              <ActionIcon variant="subtle" color="red" size={36} aria-label={t('rules.removeCondition', n)} onClick={() => onChange({ ...value, list: value.list.filter((_, k) => k !== i) })}><IconX size={16} /></ActionIcon>
            </Group>
          );
        })}
        {error('conditions') && <Text size="sm" c="red">{error('conditions')}</Text>}
        <div><Button variant="default" size="compact-sm" leftSection={<IconPlus size={14} />} onClick={() => onChange({ ...value, list: [...value.list, { field: 'recipient', op: 'contains', value: '', not: false }] })}>{t('rules.addCondition')}</Button></div>
      </Stack>
    </Fieldset>
  );
}

const NONE: Conditions = { any: false, list: [] };
const blankRoute = { name: '', enabled: true, conditions: NONE, destination: 'provider' as Route['destination'], providerId: null as number | null, groupId: null as number | null, uncertain: 'same' as Route['uncertain'], version: 0 };
const blankTransform = { name: '', enabled: true, conditions: NONE, actions: [] as Action[], version: 0 };
const pick = <T extends object>(blank: T, row?: object) => (row ? Object.fromEntries(Object.keys(blank).map((k) => [k, row[k as keyof typeof row]])) as T : blank);

function RouteEditor(p: EditorProps) {
  const row = useRows<Route>('routes').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <RouteForm {...p} row={row} />;
}
registerEditor('route', RouteEditor);

function RouteForm({ row, onClose, onSaved }: EditorProps & { row?: Route }) {
  const providers = useRows<Provider>('providers').data ?? [], groups = useRows<FailoverGroup>('groups').data ?? [];
  const { d, set, error, save, dirty } = useForm(pick(blankRoute, row));
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/routes/${row.id}` : '/routes', d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const options = (rows: { id: number; name: string }[]) => rows.map((x) => ({ value: String(x.id), label: x.name }));
  // Another provider only comes into play where there is one.
  const chain = d.destination === 'group' || (d.destination === 'default' && groups.some((g) => g.default));
  return (
    <EditorWindow title={d.name || t('routes.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Switch label={t('rules.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        <ConditionsEditor value={d.conditions} error={error} onChange={(conditions) => set({ conditions })} />
        <Fieldset legend={t('routes.destination')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <Select label={t('routes.send')} allowDeselect={false} data={(['provider', 'group', 'default', 'capture'] as const).map((value) => ({ value, label: t(`routes.destinations.${value}`) }))} value={d.destination} error={error('destination')} onChange={(v) => set({ destination: v as Route['destination'] })} />
            {d.destination === 'provider' && <Select label={t('routes.provider')} required data={options(providers)} value={d.providerId ? String(d.providerId) : null} error={error('providerId')} onChange={(v) => set({ providerId: Number(v) || null })} />}
            {d.destination === 'group' && <Select label={t('routes.group')} required data={options(groups)} value={d.groupId ? String(d.groupId) : null} error={error('groupId')} onChange={(v) => set({ groupId: Number(v) || null })} />}
          </SimpleGrid>
          {d.destination !== 'capture' && <Select mt="sm" {...info(t('routes.uncertain'), t('routes.uncertainHint'))} allowDeselect={false} data={(['same', 'fallback', 'never'] as const).filter((x) => x !== 'fallback' || chain || d.uncertain === x).map((value) => ({ value, label: t(`routes.uncertainModes.${value}`) }))} value={d.uncertain} onChange={(v) => set({ uncertain: v as Route['uncertain'] })} />}
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}

function TransformEditor(p: EditorProps) {
  const row = useRows<Transform>('transforms').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <TransformForm {...p} row={row} />;
}
registerEditor('transform', TransformEditor);

function TransformForm({ row, onClose, onSaved }: EditorProps & { row?: Transform }) {
  const { d, set, error, save, dirty } = useForm(pick(blankTransform, row));
  const [adding, setAdding] = useState<string | null>(null);
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/transforms/${row.id}` : '/transforms', d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const put = (i: number, x: Partial<Action>) => set({ actions: d.actions.map((a, k) => (k === i ? { ...a, ...x } : a)) });
  return (
    <EditorWindow title={d.name || t('transforms.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Switch label={t('rules.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        <ConditionsEditor value={d.conditions} error={error} onChange={(conditions) => set({ conditions })} />
        <Fieldset legend={t('transforms.actions')}>
          <Stack gap="md">
            {d.actions.map((a, i) => {
              const e = (key: string) => error(`actions.${i}.${key}`), kind = t(`transforms.kinds.${a.kind}`);
              const header = a.kind.startsWith('header_'), replace = a.kind.endsWith('_replace'), body = a.kind.startsWith('body_');
              return (
                <Stack key={i} gap="xs" role="group" aria-label={kind}>
                  <Group justify="space-between" wrap="nowrap"><Group gap="xs"><Badge variant="light" circle>{i + 1}</Badge><Text size="sm" fw={600}>{kind}</Text></Group><ActionIcon variant="subtle" color="red" aria-label={t('order.remove', { name: kind })} onClick={() => set({ actions: d.actions.filter((_, k) => k !== i) })}><IconX size={16} /></ActionIcon></Group>
                  <SimpleGrid cols={{ base: 1, sm: 2 }}>
                    {header && <TextInput label={t('rules.header')} required placeholder="Reply-To" value={a.header ?? ''} error={e('header')} onChange={(x) => put(i, { header: x.currentTarget.value })} />}
                    {replace && <TextInput label={t('transforms.find')} required value={a.find ?? ''} error={e('find')} onChange={(x) => put(i, { find: x.currentTarget.value })} />}
                    {a.kind !== 'header_remove' && !body && <TextInput label={t(replace ? 'transforms.with' : a.kind === 'sender' || a.kind === 'bcc' ? 'transforms.address' : 'transforms.text')} required={!replace} value={a.value ?? ''} error={e('value')} onChange={(x) => put(i, { value: x.currentTarget.value })} />}
                    {body && <Select label={t('transforms.in')} allowDeselect={false} data={['', 'text', 'html'].map((v) => ({ value: v || 'both', label: t(`transforms.parts.${v || 'both'}`) }))} value={a.in || 'both'} onChange={(v) => put(i, { in: v === 'both' ? '' : v! })} />}
                  </SimpleGrid>
                  {body && <Textarea label={t(replace ? 'transforms.with' : 'transforms.text')} required={!replace} autosize minRows={2} maxRows={10} value={a.value ?? ''} error={e('value')} onChange={(x) => put(i, { value: x.currentTarget.value })} />}
                  {replace && <Checkbox label={t('transforms.regex')} checked={a.regex ?? false} onChange={(x) => put(i, { regex: x.currentTarget.checked })} />}
                </Stack>
              );
            })}
            {error('actions') && <Text size="sm" c="red">{error('actions')}</Text>}
            <Select aria-label={t('transforms.add')} placeholder={t('transforms.add')} leftSection={<IconPlus size={14} />} maw={320} maxDropdownHeight={320} data={KINDS.map((value) => ({ value, label: t(`transforms.kinds.${value}`) }))} value={adding}
              onChange={(v) => { if (v) set({ actions: [...d.actions, { kind: v }] }); setAdding(null); }} />
          </Stack>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}
