import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from './Confirm';
import { failed } from './useForm';

/** Asks, then deletes. `kind` names the texts and the address of the API. */
export function useRemove(kind: string) {
  const confirm = useConfirm(), qc = useQueryClient();
  return async (rows: { id: number; name: string }[]) => {
    if (!(await confirm({ title: t(`${kind}.deleteTitle`, { count: rows.length }), body: `${rows.map((r) => r.name).join(', ')}. ${t(`${kind}.deleteText`)}`, confirmLabel: t('common.delete'), danger: true }))) return;
    try {
      for (const r of rows) await api('DELETE', `/${kind}/${r.id}`);
      notifications.show({ message: t('common.deleted'), color: 'green' });
    } catch (e) {
      failed(e as Error);
    }
    void qc.invalidateQueries();
  };
}
