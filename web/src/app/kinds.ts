import { tk } from '../i18n';

/**
 * The kinds of items that have an editor: part of the map in tree.tsx. An option is the key of its
 * label, and `<Option id>` marks its place in the editor.
 */
export interface Kind { id: string; /** Their name in the API. */ rows: string; /** What somebody needs to see and change them. */ perm: string; label: string; add: string; /** Can only be made and deleted. */ closed?: boolean; options: string[] }
export const kinds: Kind[] = [
  { id: 'provider', rows: 'providers', perm: 'admin', label: tk('page.providers'), add: tk('providers.new'), options: ['providers.kind', 'providers.isDefault', 'providers.auth', 'providers.authUrl', 'providers.tokenUrl', 'providers.scope', 'providers.clientId', 'providers.secret', 'providers.tenant', 'providers.user', 'providers.password', 'providers.host', 'providers.port', 'providers.tls', 'providers.senders', 'providers.connections', 'providers.pin', 'providers.perMinute', 'providers.perDay', 'providers.certificate'] },
  { id: 'group', rows: 'groups', perm: 'admin', label: tk('groups.title'), add: tk('groups.new'), options: ['groups.default', 'groups.order', 'groups.switchAfter', 'groups.onPolicy'] },
  { id: 'dkim', rows: 'dkim', perm: 'admin', label: tk('dkim.title'), add: tk('dkim.new'), options: ['dkim.domain', 'dkim.selector', 'dkim.record', 'dkim.enabled', 'dkim.own'] },
  { id: 'route', rows: 'routes', perm: 'rules', label: tk('routes.title'), add: tk('routes.new'), options: ['rules.conditions', 'routes.send', 'routes.provider', 'routes.group', 'routes.uncertain'] },
  { id: 'transform', rows: 'transforms', perm: 'rules', label: tk('transforms.title'), add: tk('transforms.new'), options: ['rules.conditions', 'transforms.actions'] },
  { id: 'client', rows: 'clients', perm: 'clients', label: tk('page.clients'), add: tk('clients.new'), options: ['clients.state', 'clients.networks', 'clients.macs', 'clients.user', 'clients.passwords', 'clients.certificates', 'clients.capture', 'clients.perMinute', 'clients.perHour', 'clients.perDay', 'common.note'] },
  { id: 'suppression', rows: 'suppressions', perm: 'clients', label: tk('suppressions.title'), add: tk('suppressions.new'), closed: true, options: ['suppressions.addresses', 'suppressions.reason', 'suppressions.days'] },
  { id: 'listener', rows: 'listeners', perm: 'admin', label: tk('listeners.all'), add: tk('listeners.new'), options: ['listeners.bind', 'listeners.tls', 'listeners.certificate', 'listeners.auth', 'listeners.unknown', 'listeners.clientCerts', 'listeners.proxies', 'listeners.tag', 'listeners.size', 'listeners.recipients', 'listeners.connections', 'listeners.timeout'] },
  { id: 'certificate', rows: 'certificates', perm: 'admin', label: tk('listeners.certificates'), add: tk('certificates.new'), options: ['certificates.source', 'certificates.names', 'certificates.cert', 'certificates.key'] },
  { id: 'channel', rows: 'channels', perm: 'admin', label: tk('page.notifications'), add: tk('channels.new'), options: ['channels.kind', 'channels.to', 'channels.from', 'channels.url', 'channels.chat', 'channels.events'] },
  { id: 'token', rows: 'tokens', perm: 'own', label: tk('tokens.title'), add: tk('tokens.new'), closed: true, options: ['tokens.scopes', 'tokens.days', 'tokens.networks'] },
];
