import { ActionIcon, Alert, Badge, Button, Center, Checkbox, Fieldset, Group, Loader, Select, SimpleGrid, Stack, Switch, Text, Textarea, TextInput, NumberInput, SegmentedControl } from '@mantine/core';
import { IconPlus, IconTrash, IconX } from '@tabler/icons-react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, useRows, type Action, type Condition, type Conditions, type FailoverGroup, type Provider, type Route, type Transform, saveItem } from '../api/client';
import { t } from '../i18n';
import { EditorWindow, useEditor } from '../kit/EditorStack';
import { info } from '../kit/parts';
import { Sortable } from '../kit/Sortable';
import { failed, useForm } from '../kit/useForm';
import { registerItem, type ItemProps } from '../kit/ItemEditor';
import { PickLink } from '../kit/Links';
import { useRemove } from '../kit/useRemove';
import { Option } from '../kit/Option';

const TEXTS = ['contains', 'is', 'wildcard', 'regex'];
const FIELDS: Record<string, string[]> = {
  recipient: TEXTS, sender: TEXTS, from: TEXTS, subject: TEXTS, body: ['contains', 'regex'], attachment: ['exists', ...TEXTS], header: ['exists', ...TEXTS], size: ['over', 'under'],
  client: TEXTS, ip: ['network'], auth: ['is'], listener: TEXTS, tag: TEXTS,
};
const AUTH = ['address', 'password', 'certificate'];
const KINDS = {
  subject: ['subject_prefix', 'subject_append', 'subject_set', 'subject_replace'], body: ['body_prepend', 'body_append', 'body_set', 'body_replace'],
  people: ['sender', 'sender_name', 'envelope', 'reply_to', 'bcc'], header: ['header_set', 'header_add', 'header_replace', 'header_remove'],
};
const ADDRESS = ['sender', 'envelope', 'reply_to', 'bcc'];
const described = (a: Action) => {
  const what = [t(`transforms.kinds.${a.kind}`), a.header].filter(Boolean).join(' '), value = [a.find, a.value].filter(Boolean).join(' → ');
  return value ? `${what}: ${value.length > 60 ? `${value.slice(0, 60)}…` : value}` : what;
};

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
            <Stack gap={0} style={{ flex: 1, minWidth: 0, cursor: 'pointer' }} role="button" tabIndex={0} onClick={() => editor.open(name, String(r.id))} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); editor.open(name, String(r.id)); } }}>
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
export const Transforms = () => <RuleList<Transform> kind="transforms" editor="transform" result={(r) => r.actions.map(described).join(' · ')} />;

function ConditionsEditor({ value, error, onChange }: { value: Conditions; error: (path: string) => string | undefined; onChange: (c: Conditions) => void }) {
  const put = (i: number, x: Partial<Condition>) => onChange({ ...value, list: value.list.map((c, k) => (k === i ? { ...c, ...x } : c)) });
  return (
    <Option id="rules.conditions"><Fieldset legend={t('rules.conditions')}>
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
    </Fieldset></Option>
  );
}

const NONE: Conditions = { any: false, list: [] };
const blankRoute = { name: '', enabled: true, conditions: NONE, destination: 'provider' as Route['destination'], providerId: null as number | null, groupId: null as number | null, uncertain: 'same' as Route['uncertain'], version: 0 };
const blankTransform = { name: '', enabled: true, conditions: NONE, actions: [] as Action[], version: 0 };
const pick = <T extends object>(blank: T, row?: object) => (row ? Object.fromEntries(Object.keys(blank).map((k) => [k, row[k as keyof typeof row]])) as T : blank);

registerItem<Route>('route', 'routes', RouteForm);

function RouteForm({ row, onClose, onSaved }: ItemProps<Route>) {
  const providers = useRows<Provider>('providers').data ?? [], groups = useRows<FailoverGroup>('groups').data ?? [];
  const { d, set, error, save, dirty } = useForm(pick(blankRoute, row));
  const submit = () => save.mutate(() => saveItem('routes', row, d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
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
            <Option id="routes.send"><Select label={t('routes.send')} allowDeselect={false} data={(['provider', 'group', 'default', 'capture'] as const).map((value) => ({ value, label: t(`routes.destinations.${value}`) }))} value={d.destination} error={error('destination')} onChange={(v) => set({ destination: v as Route['destination'] })} /></Option>
            {d.destination === 'provider' && <Option id="routes.provider"><PickLink kind="provider" label={t('routes.provider')} required options={providers} value={d.providerId} error={error('providerId')} onChange={(providerId) => set({ providerId })} /></Option>}
            {d.destination === 'group' && <Option id="routes.group"><PickLink kind="group" label={t('routes.group')} required options={groups} value={d.groupId} error={error('groupId')} onChange={(groupId) => set({ groupId })} /></Option>}
          </SimpleGrid>
          {d.destination !== 'capture' && <Option id="routes.uncertain"><Select mt="sm" {...info(t('routes.uncertain'), t('routes.uncertainHint'), 'routing-rules.md#when-a-provider-goes-silent')} allowDeselect={false} data={(['same', 'fallback', 'never'] as const).filter((x) => x !== 'fallback' || chain || d.uncertain === x).map((value) => ({ value, label: t(`routes.uncertainModes.${value}`) }))} value={d.uncertain} onChange={(v) => set({ uncertain: v as Route['uncertain'] })} /></Option>}
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}

registerItem<Transform>('transform', 'transforms', TransformForm);

function TransformForm({ row, onClose, onSaved }: ItemProps<Transform>) {
  const { d, set, error, save, dirty } = useForm(pick(blankTransform, row));
  const [adding, setAdding] = useState<string | null>(null);
  const submit = () => save.mutate(() => saveItem('transforms', row, d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  const put = (i: number, x: Partial<Action>) => set({ actions: d.actions.map((a, k) => (k === i ? { ...a, ...x } : a)) });
  return (
    <EditorWindow title={d.name || t('transforms.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Switch label={t('rules.enabled')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
        <ConditionsEditor value={d.conditions} error={error} onChange={(conditions) => set({ conditions })} />
        <Option id="transforms.actions"><Fieldset legend={t('transforms.actions')}>
          <Stack gap="md">
            {d.actions.map((a, i) => {
              const e = (key: string) => error(`actions.${i}.${key}`), kind = t(`transforms.kinds.${a.kind}`);
              const header = a.kind.startsWith('header_'), replace = a.kind.endsWith('_replace'), body = a.kind.startsWith('body_');
              return (
                <Stack key={i} gap="xs" role="group" aria-label={kind}>
                  <Group justify="space-between" wrap="nowrap"><Group gap="xs"><Badge variant="light" circle>{i + 1}</Badge><Text size="sm" fw={600}>{kind}</Text></Group><ActionIcon variant="subtle" color="red" aria-label={t('order.remove', { name: kind })} onClick={() => set({ actions: d.actions.filter((_, k) => k !== i) })}><IconX size={16} /></ActionIcon></Group>
                  <Text size="xs" c="dimmed">{t(`transforms.hints.${a.kind}`)}</Text>
                  <SimpleGrid cols={{ base: 1, sm: 2 }}>
                    {header && <TextInput {...info(t('rules.header'), t('transforms.headerHint'))} required placeholder="Reply-To" value={a.header ?? ''} error={e('header')} onChange={(x) => put(i, { header: x.currentTarget.value })} />}
                    {replace && <TextInput label={t('transforms.find')} required value={a.find ?? ''} error={e('find')} onChange={(x) => put(i, { find: x.currentTarget.value })} />}
                    {a.kind !== 'header_remove' && !body && <TextInput label={t(replace ? 'transforms.with' : ADDRESS.includes(a.kind) ? 'transforms.address' : a.kind === 'sender_name' ? 'transforms.name' : 'transforms.text')} required={!replace} value={a.value ?? ''} error={e('value')} onChange={(x) => put(i, { value: x.currentTarget.value })} />}
                    {body && <Select {...info(t('transforms.in'), t('transforms.inHint'))} allowDeselect={false} data={['', 'text', 'html'].map((v) => ({ value: v || 'both', label: t(`transforms.parts.${v || 'both'}`) }))} value={a.in || 'both'} onChange={(v) => put(i, { in: v === 'both' ? '' : v! })} />}
                  </SimpleGrid>
                  {body && <Textarea label={t(replace ? 'transforms.with' : 'transforms.text')} required={!replace} autosize minRows={2} maxRows={10} value={a.value ?? ''} error={e('value')} onChange={(x) => put(i, { value: x.currentTarget.value })} />}
                  {replace && <Checkbox label={t('transforms.regex')} checked={a.regex ?? false} onChange={(x) => put(i, { regex: x.currentTarget.checked })} />}
                </Stack>
              );
            })}
            {error('actions') && <Text size="sm" c="red">{error('actions')}</Text>}
            <Select aria-label={t('transforms.add')} placeholder={t('transforms.add')} leftSection={<IconPlus size={14} />} maw={320} maxDropdownHeight={320} data={Object.entries(KINDS).map(([group, kinds]) => ({ group: t(`transforms.groups.${group}`), items: kinds.map((value) => ({ value, label: t(`transforms.kinds.${value}`) })) }))} value={adding}
              onChange={(v) => { if (v) set({ actions: [...d.actions, { kind: v }] }); setAdding(null); }} />
          </Stack>
        </Fieldset></Option>
      </Stack>
    </EditorWindow>
  );
}
