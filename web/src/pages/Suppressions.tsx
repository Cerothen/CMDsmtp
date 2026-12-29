import { NumberInput, Stack, Textarea, TextInput } from '@mantine/core';
import { api, type Suppression } from '../api/client';
import { t } from '../i18n';
import { EditorWindow, registerEditor, type EditorProps } from '../kit/EditorStack';
import { useForm } from '../kit/useForm';
import { info } from '../kit/parts';
import { ItemList, Moment } from '../kit/ItemList';
import { Option } from '../kit/Option';

export function Suppressions() {
  return (
    <ItemList<Suppression> kind="suppressions" editor="suppression" opens={false} nameOf={(x) => x.address} columns={[
      { key: 'address', title: t('suppressions.address'), card: 'title', filter: 'text', value: (x) => x.address },
      { key: 'reason', title: t('suppressions.reason'), card: 'line', filter: 'text', value: (x) => x.reason },
      { key: 'source', title: t('suppressions.source'), card: 'line', filter: 'select', value: (x) => t(`suppressions.sources.${x.source}`) },
      { key: 'created', title: t('suppressions.created'), card: 'line', value: (x) => x.createdAt, render: (x) => <Moment at={x.createdAt} /> },
      { key: 'expires', title: t('suppressions.expires'), card: 'line', value: (x) => x.expiresAt ?? Infinity, render: (x) => <Moment at={x.expiresAt} /> },
    ]} />
  );
}

function Add({ onClose }: EditorProps) {
  const { d, set, error, save, dirty } = useForm({ text: '', addresses: [] as string[], reason: '', days: 0 });
  const submit = () => save.mutate(() => api('POST', '/suppressions', { addresses: d.addresses, reason: d.reason, days: d.days }).then(() => ({ id: 0 })), { onSuccess: onClose });
  return (
    <EditorWindow title={t('suppressions.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <Option id="suppressions.addresses"><Textarea label={t('suppressions.addresses')} required data-autofocus autosize minRows={2} maxRows={10} description={t('suppressions.addressesHint')} value={d.text} error={error('addresses')} onChange={(e) => set({ text: e.currentTarget.value, addresses: e.currentTarget.value.split(/[\s,;]+/).filter(Boolean) })} /></Option>
        <Option id="suppressions.reason"><TextInput {...info(t('suppressions.reason'), t('suppressions.reasonHint'))} maxLength={500} value={d.reason} error={error('reason')} onChange={(e) => set({ reason: e.currentTarget.value })} /></Option>
        <Option id="suppressions.days"><NumberInput label={t('suppressions.days')} description={t('suppressions.daysHint')} min={0} max={3650} allowDecimal={false} suffix={t('common.days')} value={d.days} error={error('days')} onChange={(v) => set({ days: Number(v) })} /></Option>
      </Stack>
    </EditorWindow>
  );
}
registerEditor('suppression', Add);
