import { useQuery, type QueryClient } from '@tanstack/react-query';
import { known, t } from '../i18n';

export interface Session { user: string; mustChangePassword: boolean; preferences: { theme: string }; version: string }
export interface AuditEntry { id: number; at: number; actor: string; ip: string; action: string; summary: string }
export interface DashboardData { warnings: { code: string }[]; masterKey: string; version: string; startedAt: number; sizes: { core: number; mail: number }; recent: AuditEntry[] }

export class ApiError extends Error {
  constructor(readonly status: number, readonly code: string, readonly fields: { path: string; code: string }[] = []) {
    super(known(`error.${code}`) ? t(`error.${code}`) : t('error.other'));
  }
  /** What to do about one field, or undefined if it is fine. */
  field(path: string) {
    const f = this.fields.find((x) => x.path === path);
    return f && t(`error.field.${path}.${f.code}`);
  }
}

export async function api<T = void>(method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api${path}`, { method, headers: { 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError(0, 'offline');
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok || data === null) throw new ApiError(res.status, data?.error?.code ?? 'other', data?.error?.fields);
  return data as T;
}

/** Changes who is signed in, and forgets what the page knew before. */
export function setSession(qc: QueryClient, s: Session | null) {
  qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' });
  qc.setQueryData(['session'], s);
}

/** null: signed out. */
export const useSession = () => useQuery({
  queryKey: ['session'],
  queryFn: () => api<Session>('GET', '/session').catch((e: ApiError) => { if (e.status === 401) return null; throw e; }),
});
export const useDashboard = () => useQuery({ queryKey: ['dashboard'], queryFn: () => api<DashboardData>('GET', '/dashboard') });
