import { useQueryClient } from '@tanstack/react-query';
import { api, useSession, type Session } from '../api/client';
import { failed } from '../kit/useForm';

/** What people choose for themselves. It counts at once, and Root puts it on the page. */
export function usePreferences() {
  const qc = useQueryClient();
  const preferences = useSession().data?.preferences ?? { theme: '', language: '' };
  const choose = (x: Partial<Session['preferences']>) => {
    const next = { ...preferences, ...x };
    qc.setQueryData<Session | null>(['session'], (s) => s && { ...s, preferences: next });
    api('PUT', '/preferences', next).catch((e: Error) => { failed(e); void qc.invalidateQueries({ queryKey: ['session'] }); });
  };
  return { preferences, choose };
}
