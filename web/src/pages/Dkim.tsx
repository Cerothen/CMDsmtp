import { Alert, Button, Fieldset, SimpleGrid, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core';
import { useMutation } from '@tanstack/react-query';
import { api, type DkimKey, saveItem } from '../api/client';
import { t } from '../i18n';
import { EditorWindow, useEditor } from '../kit/EditorStack';
import { info } from '../kit/parts';
import { failed, useForm } from '../kit/useForm';
import { ItemList, onOffColumn, updatedColumn } from '../kit/ItemList';
import { registerItem, type ItemProps } from '../kit/ItemEditor';
import { CopyField } from './Connect';
import { Option } from '../kit/Option';

export function Dkim() {
  return (
    <ItemList<DkimKey> kind="dkim" editor="dkim" columns={[
      { key: 'name', title: t('dkim.domain'), card: 'title', filter: 'text', value: (k) => k.name },
      { key: 'selector', title: t('dkim.selector'), card: 'line', value: (k) => k.selector },
      onOffColumn(),
      updatedColumn(),
    ]} />
  );
}

registerItem<DkimKey>('dkim', 'dkim', Form);

const COLOR: Record<string, string> = { ok: 'green', missing: 'orange', different: 'orange', no_answer: 'red' };

function Form({ row, onClose, onSaved }: ItemProps<DkimKey>) {
  const editor = useEditor();
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', selector: row?.selector ?? 'cmdsmtp', enabled: row?.enabled ?? false, keyPem: '', version: row?.version ?? 0 });
  const check = useMutation({ mutationFn: () => api<{ result: string }>('POST', `/dkim/${row!.id}/check`), onError: failed });
  // After the key was made, the record to publish is what the person needs next.
  const submit = () => save.mutate(() => saveItem('dkim', row, d), { onSuccess: (r) => { onSaved?.(String(r.id)); if (row) onClose(); else editor.replace('dkim', String(r.id)); } });
  return (
    <EditorWindow title={d.name || t('dkim.new')} dirty={dirty} saving={save.isPending} saveLabel={row ? undefined : t('dkim.make')} onSave={submit}
      footer={row && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={check.isPending} onClick={() => check.mutate()}>{t('dkim.check')}</Button>}>
      <Stack gap="sm">
        {check.data && <Alert color={COLOR[check.data.result]}>{t(`dkim.result.${check.data.result}`)}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Option id="dkim.domain"><TextInput {...info(t('dkim.domain'), t('dkim.domainHint'))} required data-autofocus value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} /></Option>
          <Option id="dkim.selector"><TextInput {...info(t('dkim.selector'), t('dkim.selectorHint'))} required value={d.selector} error={error('selector')} onChange={(e) => set({ selector: e.currentTarget.value })} /></Option>
        </SimpleGrid>
        {row ? (
          <>
            <Option id="dkim.record"><Fieldset legend={t('dkim.record')}>
              <Stack gap="sm">
                <Text size="sm" c="dimmed">{t('dkim.recordHint')}</Text>
                <CopyField label={t('dkim.recordName')} hint={t('dkim.recordNameHint')} value={row.record} />
                <CopyField label={t('dkim.recordText')} hint={t('dkim.recordTextHint')} value={row.text} />
              </Stack>
            </Fieldset></Option>
            <Option id="dkim.enabled"><Switch label={t('dkim.enabled')} description={t('dkim.enabledHint')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} /></Option>
          </>
        ) : <Option id="dkim.own"><Textarea {...info(t('dkim.own'), t('dkim.ownHint'))} autosize minRows={2} maxRows={8} spellCheck={false} autoComplete="off" value={d.keyPem} error={error('keyPem')} onChange={(e) => set({ keyPem: e.currentTarget.value })} /></Option>}
      </Stack>
    </EditorWindow>
  );
}
