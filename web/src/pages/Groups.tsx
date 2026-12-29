import { NumberInput, SimpleGrid, Stack, Switch, TextInput } from '@mantine/core';
import { useRows, type FailoverGroup, type Provider, saveItem } from '../api/client';
import { t } from '../i18n';
import { EditorWindow } from '../kit/EditorStack';
import { useGroupUses } from '../app/uses';
import { Info, info } from '../kit/parts';
import { ItemList, markedNameColumn, updatedColumn } from '../kit/ItemList';
import { registerItem, type ItemProps } from '../kit/ItemEditor';
import { LinkList } from '../kit/Links';
import { useForm } from '../kit/useForm';
import { Option } from '../kit/Option';

export function Groups() {
  const providers = useRows<Provider>('providers').data ?? [];
  return (
    <ItemList<FailoverGroup> kind="groups" editor="group" usesOf={useGroupUses()} columns={[
      markedNameColumn((g) => g.default, t('groups.inUse')),
      { key: 'order', title: t('groups.order'), card: 'line', filter: 'text', value: (g) => g.providers.map((id) => providers.find((p) => p.id === id)?.name ?? '…').join(', ') },
      updatedColumn(),
    ]} />
  );
}

const blank = { name: '', default: true, providers: [] as number[], switchAfter: 3, onPolicy: true, version: 0 };

registerItem<FailoverGroup>('group', 'groups', GroupForm);

function GroupForm({ row, onClose, onSaved }: ItemProps<FailoverGroup>) {
  const providers = useRows<Provider>('providers').data ?? [];
  const { d, set, error, save, dirty } = useForm(row ? { name: row.name, default: row.default, providers: row.providers, switchAfter: row.switchAfter, onPolicy: row.onPolicy, version: row.version } : blank);
  const submit = () => save.mutate(() => saveItem('groups', row, d), { onSuccess: (r) => { onSaved?.(String(r.id)); onClose(); } });
  return (
    <EditorWindow title={d.name || t('groups.new')} dirty={dirty} saving={save.isPending} onSave={submit}>
      <Stack gap="sm">
        <TextInput label={t('common.name')} required data-autofocus maxLength={100} value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
        <Option id="groups.default"><Switch label={t('groups.default')} description={t('groups.defaultHint')} checked={d.default} onChange={(e) => set({ default: e.currentTarget.checked })} /></Option>
        <Option id="groups.order"><LinkList kind="provider" label={<>{t('groups.order')}<Info text={t('groups.orderHint')} more="failover-groups.md#when-the-next-one-sends" /></>} add={t('groups.add')} empty={t('groups.none')} value={d.providers} error={error('providers')} onChange={(ids) => set({ providers: ids })}
          options={providers.map((p) => ({ id: p.id, name: p.name, mark: p.enabled ? undefined : t('common.off') }))} /></Option>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Option id="groups.switchAfter"><NumberInput {...info(t('groups.switchAfter'), t('groups.switchAfterHint'))} min={1} max={20} allowDecimal={false} value={d.switchAfter} error={error('switchAfter')} onChange={(v) => set({ switchAfter: Number(v) })} /></Option>
        </SimpleGrid>
        <Option id="groups.onPolicy"><Switch label={t('groups.onPolicy')} description={t('groups.onPolicyHint')} checked={d.onPolicy} onChange={(e) => set({ onPolicy: e.currentTarget.checked })} /></Option>
      </Stack>
    </EditorWindow>
  );
}
