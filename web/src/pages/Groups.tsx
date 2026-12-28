import { Alert, Badge, Button, Center, Group, Loader, NumberInput, Select, SimpleGrid, Stack, Switch, TextInput } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { api, useRows, type FailoverGroup, type Provider } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { OrderedList } from '../kit/OrderedList';
import { info } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';

export function Groups() {
  const { data, error } = useRows<FailoverGroup>('groups');
  const providers = useRows<Provider>('providers').data ?? [];
  const editor = useEditor(), remove = useRemove('groups');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('group', null)}>{t('groups.new')}</Button></Group>
      <DataTable<FailoverGroup> rows={data ?? []} loading={!data} empty={t('groups.empty')} id={(g) => String(g.id)} onOpen={(g) => editor.open('group', String(g.id))} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (g) => void remove([g]) }]}
        columns={[
          { key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (g) => g.name, render: (g) => <Group gap="xs" wrap="nowrap">{g.name}{g.default && <Badge variant="light" color="gray" size="sm" tt="none">{t('groups.inUse')}</Badge>}</Group> },
          { key: 'order', title: t('groups.order'), card: 'line', filter: 'text', value: (g) => g.providers.map((id) => providers.find((p) => p.id === id)?.name ?? '…').join(', ') },
          { key: 'uncertain', title: t('groups.uncertain'), card: 'line', filter: 'select', value: (g) => t(`groups.uncertainModes.${g.uncertain}`) },
          { key: 'updated', title: t('common.updated'), value: (g) => g.updatedAt, render: (g) => <span title={exact(g.updatedAt)}>{when(g.updatedAt)}</span> },
        ]} />
    </Stack>
  );
}

const blank = { name: '', default: true, providers: [] as number[], switchAfter: 3, onPolicy: true, uncertain: 'fallback' as FailoverGroup['uncertain'], version: 0 };

function GroupEditor(p: EditorProps) {
  const row = useRows<FailoverGroup>('groups').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <GroupForm {...p} row={row} />;
}
registerEditor('group', GroupEditor);

function GroupForm({ row, onClose, onSaved }: EditorProps & { row?: FailoverGroup }) {
  const providers = useRows<Provider>('providers').data ?? [];
  const { d, set, error, save, dirty } = useForm(row ? { name: row.name, default: row.default, providers: row.providers, switchAfter: row.switchAfter, onPolicy: row.onPolicy, uncertain: row.uncertain, version: row.version } : blank);
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/groups/${row.id}` : '/groups', d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  return (
    <EditorWindow title={d.name || t('groups.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Switch label={t('groups.default')} description={t('groups.defaultHint')} checked={d.default} onChange={(e) => set({ default: e.currentTarget.checked })} />
        <OrderedList label={t('groups.order')} hint={t('groups.orderHint')} add={t('groups.add')} empty={t('groups.none')} value={d.providers} error={error('providers')} onChange={(ids) => set({ providers: ids })}
          options={providers.map((p) => ({ id: p.id, name: p.name, mark: p.enabled ? undefined : <Badge variant="light" color="gray">{t('common.off')}</Badge> }))} />
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <NumberInput {...info(t('groups.switchAfter'), t('groups.switchAfterHint'))} min={1} max={20} allowDecimal={false} value={d.switchAfter} error={error('switchAfter')} onChange={(v) => set({ switchAfter: Number(v) })} />
          <Select {...info(t('groups.uncertain'), t('groups.uncertainHint'))} allowDeselect={false} data={(['fallback', 'same', 'never'] as const).map((value) => ({ value, label: t(`groups.uncertainModes.${value}`) }))} value={d.uncertain} onChange={(v) => set({ uncertain: v as FailoverGroup['uncertain'] })} />
        </SimpleGrid>
        <Switch label={t('groups.onPolicy')} description={t('groups.onPolicyHint')} checked={d.onPolicy} onChange={(e) => set({ onPolicy: e.currentTarget.checked })} />
      </Stack>
    </EditorWindow>
  );
}
