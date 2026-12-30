import { useQuery, type QueryClient } from '@tanstack/react-query';
import { known, t } from '../i18n';

export interface Session { user: string; mustChangePassword: boolean; role: 'superuser' | 'admin' | 'operator' | 'viewer'; /** What the server allows. */ can: string[]; preferences: { theme: string; /** '' is the language of the browser. */ language: string }; version: string }
export interface Channel { id: number; name: string; kind: string; enabled: boolean; target: string; sender: string; events: string[]; secretSet: boolean; updatedAt: number; version: number }
export interface ApiToken { id: number; name: string; scopes: string[]; networks: string[]; createdBy: string; createdAt: number; expiresAt: number | null; lastUsedAt: number | null }
export interface Oidc { settings: { enabled: boolean; label: string; issuer: string; clientId: string; scopes: string; claim: string; admins: string[]; operators: string[]; viewers: string[]; passwordOff: boolean }; secretSet: boolean; proven: boolean; returnAddress: string }
export interface StatRow { name: string; at: number; counts: Record<string, number> }
export interface AuditEntry { id: number; at: number; actor: string; ip: string; action: string; summary: string }
export interface Listener { id: number; name: string; enabled: boolean; bind: string; tlsMode: 'none' | 'starttls' | 'starttls_required' | 'implicit'; authMode: 'none' | 'optional' | 'required'; unknownClients: 'refuse' | 'hold'; clientCerts: 'none' | 'optional' | 'required'; trustedProxies: string; tag: string; certificateId: number | null; maxSizeMb: number; maxRecipients: number; maxConnections: number; timeoutSeconds: number; updatedAt: number; version: number; problem: string }
export interface Certificate { id: number; name: string; certPem: string; selfMade: boolean; acmeNames: string; acmeIssued: boolean; acmeTriedAt: number; acmeProblem: string; subject: string; names: string[]; expiresAt: number; updatedAt: number; version: number }
export interface Provider { id: number; name: string; enabled: boolean; default: boolean; host: string; port: number; tlsMode: 'none' | 'starttls' | 'implicit'; certSha256: string; username: string; certificateId: number | null; perMinute: number; perDay: number; maxConnections: number; senders: string; updatedAt: number; version: number; passwordSet: boolean; kind: 'smtp' | 'google' | 'microsoft' | 'proton' | 'exchange'; auth: 'none' | 'password' | 'oauth' | 'oauth_app'; clientId: string; secretSet: boolean; tenant: string; authUrl: string; tokenUrl: string; scope: string; account: string; connectedAt: number; problem: string }
export interface Client { id: number; name: string; state: 'pending' | 'approved' | 'denied'; username: string; networks: string[]; certificates: string[]; macs: string[]; /** The MAC address that the device has now, if it is near. */ near: string; capture: boolean; perMinute: number; perHour: number; perDay: number; note: string; passwords: { id: number; label: string; createdAt: number; lastUsedAt: number | null }[]; lastSeenAt: number | null; updatedAt: number; version: number }
export type MailState = 'held' | 'queued' | 'sending' | 'deferred' | 'sent' | 'failed' | 'dead-letter' | 'captured';
export interface FailoverGroup { id: number; name: string; default: boolean; providers: number[]; switchAfter: number; onPolicy: boolean; updatedAt: number; version: number }
export interface Suppression { id: number; address: string; reason: string; source: 'auto' | 'manual'; createdAt: number; expiresAt: number | null }
export interface Mail { id: number; receivedAt: number; listenerName: string; clientId: number; clientName: string; clientIp: string; auth: string; helo: string; mailFrom: string; headerFrom: string; subject: string; messageId: string; size: number; state: MailState; recipients: string; provider: string; reply: string; nextAt: number }
export interface Delivery { id: number; state: MailState; provider: string; reply: string; nextAt: number; route: string; mailFrom: string; changed: boolean; edits: { edits: Edit[] | null; notes: string[] | null } | null }
export interface MailDetail extends Mail { deliveries: Delivery[]; to: { address: string; state: 'open' | 'sent' | 'failed'; reply: string; delivery: number }[]; attempts: { at: number; durationMs: number; provider: string; outcome: string; reply: string; tls: string; delivery: number }[]; hasBody: boolean }
/** Lines that stayed (''), went ('-') or came ('+'). */
export interface Change { op: '' | '-' | '+'; lines: string[]; skipped?: number }
/** A mail taken apart for looking at it. */
export interface MailView { from: string; to: string; replyTo: string; subject: string; html: string; text: string; cut: boolean; files: { name: string; type: string; size: number }[]; inline: Record<string, string> }
export interface Content extends MailView { changes: Change[]; original: string; originalCut: boolean; sent: string; sentCut: boolean }
export interface Condition { field: string; header?: string; op: string; value: string; not?: boolean }
export interface Conditions { any: boolean; list: Condition[] }
export interface Action { kind: string; header?: string; find?: string; regex?: boolean; value?: string; in?: string }
export interface Edit { rule: string; kind: string; header?: string; before?: string; after?: string; /** The rule matched, but there was nothing to change. */ same?: boolean }
export interface Route { id: number; name: string; enabled: boolean; conditions: Conditions; destination: 'default' | 'provider' | 'group' | 'capture'; providerId: number | null; groupId: number | null; uncertain: 'same' | 'fallback' | 'never'; updatedAt: number; version: number }
export interface Transform { id: number; name: string; enabled: boolean; conditions: Conditions; actions: Action[]; updatedAt: number; version: number }
export interface TestResult { to: string[]; route: string; state: MailState; provider: string; group: string; mailFrom: string; refused: Record<string, string>; edits: Edit[] | null; notes: string[] | null; raw: string; cut: boolean; changes: Change[]; view: MailView }
export interface Settings { hostname: string; autoApprove: boolean; bodyDays: number; logDays: number; maxBodyMb: number; autoSuppress: boolean; suppressDays: number; failedPerHour: number; metrics: boolean; metricsNetworks: string[]; acmeDirectory: string; acmeEmail: string; acmeBind: string }
export interface Release { version: string; url: string; notes: string; preview: boolean; published: string }
export interface UpdateData {
  settings: { mode: 'off' | 'notify' | 'auto'; previews: boolean };
  state: { current: string; latest: Release | null; available: boolean; checkedAt: number; noReleases: boolean; checkError: string; installing: string; installError: string; install: { how: 'self' | 'helper' | 'hand'; reason?: string }; releases: Release[] };
}
export interface DkimKey { id: number; name: string; selector: string; enabled: boolean; public: string; /** The name and text of the DNS record. */ record: string; text: string; updatedAt: number; version: number }
export interface DashboardData { counts: Partial<Record<MailState, number>>; waiting: Client[]; setup: { provider: boolean; client: boolean; mail: boolean }; warnings: { code: string; id?: number; name?: string; text?: string }[]; masterKey: string; version: string; startedAt: number; sizes: { core: number; mail: number }; recent: AuditEntry[] }

/** Says what to do: the text for exactly this field, or the general one for the kind of mistake. */
export const fieldError = (f: { path: string; code: string }) => (known(`error.field.${f.path}.${f.code}`) ? t(`error.field.${f.path}.${f.code}`) : t(`error.code.${f.code}`));

export class ApiError extends Error {
  constructor(readonly status: number, readonly code: string, readonly fields: { path: string; code: string }[] = []) {
    super(known(`error.${code}`) ? t(`error.${code}`) : t('error.other'));
  }
  /** What to do about one field, or undefined if it is fine. */
  field(path: string) {
    const f = this.fields.find((x) => x.path === path);
    return f && fieldError(f);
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
/** Asks what the person who is signed in may do. */
export function useCan() {
  const all = useSession().data?.can ?? [];
  return (perm?: string) => !perm || all.includes(perm);
}
/** All of one kind of thing: '/providers', '/clients', ... */
export const useRows = <T>(kind: string) => useQuery({ queryKey: [kind], queryFn: () => api<{ rows: T[] }>('GET', `/${kind}`).then((r) => r.rows) });
/** Changes `row`, or makes a new item without one. */
export const saveItem = (kind: string, row: { id: number } | undefined, d: object) => api<{ id: number }>(row ? 'PUT' : 'POST', row ? `/${kind}/${row.id}` : `/${kind}`, d);
export const useDashboard = () => useQuery({ queryKey: ['dashboard'], queryFn: () => api<DashboardData>('GET', '/dashboard') });
