import { Alert, Badge, Button, Center, Fieldset, Group, Loader, SimpleGrid, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useMutation } from '@tanstack/react-query';
import { api, useRows, type DkimKey } from '../api/client';
import { t } from '../i18n';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { info } from '../kit/parts';
import { failed, useForm } from '../kit/useForm';
import { useRemove } from '../kit/useRemove';
import { exact, when } from '../lib/format';
import { CopyField } from './Connect';

export function Dkim() {
  const { data, error } = useRows<DkimKey>('dkim');
  const editor = useEditor(), remove = useRemove('dkim');
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('dkim', null)}>{t('dkim.new')}</Button></Group>
      <DataTable<DkimKey> rows={data ?? []} loading={!data} empty={t('dkim.empty')} id={(k) => String(k.id)} onOpen={(k) => editor.open('dkim', String(k.id))} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (k) => void remove([k]) }]}
        columns={[
          { key: 'name', title: t('dkim.domain'), card: 'title', filter: 'text', value: (k) => k.name },
          { key: 'selector', title: t('dkim.selector'), card: 'line', value: (k) => k.selector },
          { key: 'status', title: t('common.status'), card: 'badge', value: (k) => t(k.enabled ? 'common.on' : 'common.off'), render: (k) => <Badge variant="light" color={k.enabled ? 'green' : 'gray'}>{t(k.enabled ? 'common.on' : 'common.off')}</Badge> },
          { key: 'updated', title: t('common.updated'), value: (k) => k.updatedAt, render: (k) => <span title={exact(k.updatedAt)}>{when(k.updatedAt)}</span> },
        ]} />
    </Stack>
  );
}

function DkimEditor(p: EditorProps) {
  const row = useRows<DkimKey>('dkim').data?.find((x) => String(x.id) === p.id);
  if (p.id && !row) return <Center py="md"><Loader size="sm" /></Center>;
  return <Form {...p} row={row} />;
}
registerEditor('dkim', DkimEditor);

const COLOR: Record<string, string> = { ok: 'green', missing: 'orange', different: 'orange', no_answer: 'red' };

function Form({ row, onClose, onSaved }: EditorProps & { row?: DkimKey }) {
  const editor = useEditor();
  const { d, set, error, save, dirty } = useForm({ name: row?.name ?? '', selector: row?.selector ?? 'cmdsmtp', enabled: row?.enabled ?? false, keyPem: '', version: row?.version ?? 0 });
  const check = useMutation({ mutationFn: () => api<{ result: string }>('POST', `/dkim/${row!.id}/check`), onError: failed });
  // After the key was made, the record to publish is what the person needs next.
  const submit = () => save.mutate(() => api(row ? 'PUT' : 'POST', row ? `/dkim/${row.id}` : '/dkim', d), { onSuccess: (r) => { onSaved?.(String(r.id)); if (row) onClose(); else editor.replace('dkim', String(r.id)); } });
  return (
    <EditorWindow title={d.name || t('dkim.new')} dirty={dirty} saving={save.isPending} saveLabel={row ? undefined : t('dkim.make')} onSave={submit}
      footer={row && <Button variant="light" disabled={dirty} title={dirty ? t('providers.testSaveFirst') : undefined} loading={check.isPending} onClick={() => check.mutate()}>{t('dkim.check')}</Button>}>
      <Stack gap="sm">
        {check.data && <Alert color={COLOR[check.data.result]}>{t(`dkim.result.${check.data.result}`)}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput {...info(t('dkim.domain'), t('dkim.domainHint'))} required data-autofocus value={d.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
          <TextInput {...info(t('dkim.selector'), t('dkim.selectorHint'))} required value={d.selector} error={error('selector')} onChange={(e) => set({ selector: e.currentTarget.value })} />
        </SimpleGrid>
        {row ? (
          <>
            <Fieldset legend={t('dkim.record')}>
              <Stack gap="sm">
                <Text size="sm" c="dimmed">{t('dkim.recordHint')}</Text>
                <CopyField label={t('dkim.recordName')} hint={t('dkim.recordNameHint')} value={row.record} />
                <CopyField label={t('dkim.recordText')} hint={t('dkim.recordTextHint')} value={row.text} />
              </Stack>
            </Fieldset>
            <Switch label={t('dkim.enabled')} description={t('dkim.enabledHint')} checked={d.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
          </>
        ) : <Textarea {...info(t('dkim.own'), t('dkim.ownHint'))} autosize minRows={2} maxRows={8} spellCheck={false} autoComplete="off" value={d.keyPem} error={error('keyPem')} onChange={(e) => set({ keyPem: e.currentTarget.value })} />}
      </Stack>
    </EditorWindow>
  );
}
