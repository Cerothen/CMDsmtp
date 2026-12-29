import { useRows, type FailoverGroup, type Listener, type Provider, type Route } from '../api/client';
import { t } from '../i18n';
import type { Use } from '../kit/Links';

const as = (kind: string, group: string) => (x: { id: number; name: string }): Use => ({ kind, group, id: x.id, name: x.name });

/** What links to a provider, a failover group or a certificate. */
export function useProviderUses() {
  const groups = useRows<FailoverGroup>('groups').data ?? [], routes = useRows<Route>('routes').data ?? [];
  return (id: number) => [...groups.filter((g) => g.providers.includes(id)).map(as('group', t('groups.title'))), ...routes.filter((r) => r.destination === 'provider' && r.providerId === id).map(as('route', t('routes.title')))];
}
export function useGroupUses() {
  const routes = useRows<Route>('routes').data ?? [];
  return (id: number) => routes.filter((r) => r.destination === 'group' && r.groupId === id).map(as('route', t('routes.title')));
}
export function useCertificateUses() {
  const listeners = useRows<Listener>('listeners').data ?? [], providers = useRows<Provider>('providers').data ?? [];
  return (id: number) => [...listeners.filter((l) => l.certificateId === id).map(as('listener', t('listeners.all'))), ...providers.filter((p) => p.certificateId === id).map(as('provider', t('page.providers')))];
}
