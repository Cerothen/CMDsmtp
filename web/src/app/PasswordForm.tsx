import { Alert, Button, Group, PasswordInput, Stack } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import { t } from '../i18n';

export function PasswordForm({ onDone, onCancel }: { onDone: () => void; onCancel?: () => void }) {
  const [d, setD] = useState({ current: '', next: '', repeat: '' });
  const [error, setError] = useState<ApiError | null>(null);
  const [differs, setDiffers] = useState(false);
  const [busy, setBusy] = useState(false);
  const set = (x: Partial<typeof d>) => { setD((o) => ({ ...o, ...x })); setError(null); setDiffers(false); };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (d.next !== d.repeat) return setDiffers(true);
    setBusy(true);
    try {
      await api('PUT', '/password', { current: d.current, new: d.next });
      notifications.show({ message: t('password.done'), color: 'green' });
      onDone();
    } catch (x) {
      setError(x as ApiError);
    }
    setBusy(false);
  };
  return (
    <form onSubmit={(e) => void submit(e)}>
      <Stack gap="sm">
        {error && !error.fields.length && <Alert color="red" role="alert">{error.message}</Alert>}
        <PasswordInput label={t('password.current')} value={d.current} onChange={(e) => set({ current: e.currentTarget.value })} error={error?.field('current')} autoComplete="current-password" required withAsterisk={false} data-autofocus />
        <PasswordInput label={t('password.new')} description={t('password.newHint')} value={d.next} onChange={(e) => set({ next: e.currentTarget.value })} error={error?.field('new')} autoComplete="new-password" required withAsterisk={false} />
        <PasswordInput label={t('password.repeat')} value={d.repeat} onChange={(e) => set({ repeat: e.currentTarget.value })} error={differs && t('password.mismatch')} autoComplete="new-password" required withAsterisk={false} />
        <Group justify="flex-end" mt="xs">
          {onCancel && <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>}
          <Button type="submit" loading={busy}>{t('password.submit')}</Button>
        </Group>
      </Stack>
    </form>
  );
}
