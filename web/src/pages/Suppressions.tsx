import { Alert, Button, Group, NumberInput, Stack, Textarea, TextInput } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { api, useRows, type Suppression } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';

export function Suppressions() {
  const { data, error } = useRows<Suppression>('suppressions');
  const editor = useEditor(), remove = useRemove('suppressions');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  const drop = (rows: Suppression[]) => void remove(rows.map((x) => ({ id: x.id, name: x.address })));
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('suppression', null)}>{t('suppressions.new')}</Button></Group>
      <DataTable<Suppression> rows={data ?? []} loading={!data} empty={t('suppressions.empty')} id={(x) => String(x.id)} onBulkDelete={drop}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (x) => drop([x]) }]}
        columns={[
          { key: 'address', title: t('suppressions.address'), card: 'title', filter: 'text', value: (x) => x.address },
          { key: 'reason', title: t('suppressions.reason'), card: 'line', filter: 'text', value: (x) => x.reason },
          { key: 'source', title: t('suppressions.source'), card: 'line', filter: 'select', value: (x) => t(`suppressions.sources.${x.source}`) },
          { key: 'created', title: t('suppressions.created'), card: 'line', value: (x) => x.createdAt, render: (x) => <span title={exact(x.createdAt)}>{when(x.createdAt)}</span> },
          { key: 'expires', title: t('suppressions.expires'), card: 'line', value: (x) => x.expiresAt ?? Infinity, render: (x) => (x.expiresAt ? <span title={exact(x.expiresAt)}>{when(x.expiresAt)}</span> : t('common.never')) },
        ]} />
    </Stack>
  );
}

function Add({ onClose }: EditorProps) {
  const { d, set, error, save, dirty } = useForm({ text: '', addresses: [] as string[], reason: '', days: 0 });
  const submit = () => save.mutate(() => api('POST', '/suppressions', { addresses: d.addresses, reason: d.reason, days: d.days }).then(() => ({ id: 0 })), { onSuccess: onClose });
  return (
    <EditorWindow title={t('suppressions.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <Textarea label={t('suppressions.addresses')} required data-autofocus autosize minRows={2} maxRows={10} description={t('suppressions.addressesHint')} value={d.text} error={error('addresses')} onChange={(e) => set({ text: e.currentTarget.value, addresses: e.currentTarget.value.split(/[\s,;]+/).filter(Boolean) })} />
        <TextInput label={t('suppressions.reason')} maxLength={500} value={d.reason} error={error('reason')} onChange={(e) => set({ reason: e.currentTarget.value })} />
        <NumberInput label={t('suppressions.days')} description={t('suppressions.daysHint')} min={0} max={3650} allowDecimal={false} suffix={t('common.days')} value={d.days} error={error('days')} onChange={(v) => set({ days: Number(v) })} />
      </Stack>
    </EditorWindow>
  );
}
registerEditor('suppression', Add);
