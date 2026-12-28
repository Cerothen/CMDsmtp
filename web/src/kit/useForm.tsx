import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ApiError, fieldError } from '../api/client';
import { t } from '../i18n';

export const failed = (e: Error) => void notifications.show({ message: e.message, color: 'red' });

/** The state of an editor: its values, whether they changed, and what the server refused. */
export function useForm<T extends object>(first: T) {
  const qc = useQueryClient();
  const [start, setStart] = useState(first);
  const [d, setD] = useState(first);
  const [refused, setRefused] = useState<{ path: string; code: string }[]>([]);
  const set = (x: Partial<T>) => { setD((o) => ({ ...o, ...x })); setRefused((r) => r.filter((f) => !(f.path.split('.')[0] in x))); };
  /** Marks the fields that the server refused, and lists what to do. */
  const refuse = (e: Error) => {
    if (!(e instanceof ApiError) || !e.fields.length) return failed(e);
    setRefused(e.fields);
    notifications.show({ title: t('common.notSaved'), message: [...new Set(e.fields.map(fieldError))].slice(0, 5).map((x) => <div key={x}>{x}</div>), color: 'red', autoClose: 10_000 });
  };
  const save = useMutation({
    mutationFn: (f: () => Promise<{ id: number }>) => f(),
    onError: refuse,
    onSuccess: () => { notifications.show({ message: t('common.saved'), color: 'green' }); void qc.invalidateQueries(); },
  });
  /** Also for a value inside, such as conditions.0.value. */
  const error = (path: string) => { const f = refused.find((x) => x.path === path); return f && fieldError(f); };
  return { d, set, error, refuse, save, dirty: JSON.stringify(d) !== JSON.stringify(start), restart: (x: T) => { setStart(x); setD(x); } };
}
