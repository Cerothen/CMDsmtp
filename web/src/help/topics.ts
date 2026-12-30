/** The article and heading for every page and tab (`page` or `page/tab`). */
export const PAGE_HELP: Record<string, string> = {
  dashboard: 'getting-started.md#the-dashboard',
  'mail/all': 'mail.md#all-mail', 'mail/queue': 'mail.md#the-queue', 'mail/captured': 'mail.md#captured-mail',
  'providers/all': 'providers.md', 'providers/groups': 'failover-groups.md', 'providers/dkim': 'dkim.md',
  'rules/routing': 'routing-rules.md', 'rules/transform': 'transform-rules.md', 'rules/test': 'testing-rules.md',
  'clients/all': 'clients.md', 'clients/waiting': 'clients.md#approve-a-new-device', 'clients/suppressions': 'suppressions.md',
  'listeners/all': 'listeners.md', 'listeners/certificates': 'certificates.md',
  notifications: 'notifications.md',
  'settings/personal': 'personal-settings.md', 'settings/general': 'settings.md#relay', 'settings/sign-in': 'sign-in.md#single-sign-on', 'settings/tokens': 'sign-in.md#api-tokens',
  'settings/retention': 'settings.md#keeping-mail', 'settings/backups': 'backups.md', 'settings/updates': 'updates.md',
  'statistics/traffic': 'statistics.md#traffic', 'statistics/providers': 'statistics.md#by-provider', 'statistics/clients': 'statistics.md#by-client', 'statistics/rules': 'statistics.md#by-rule',
  audit: 'audit-log.md',
};
/** For every editor by kind. */
export const EDITOR_HELP: Record<string, string> = {
  mail: 'mail.md#read-a-mail', 'rule-test': 'testing-rules.md', provider: 'providers.md#add-a-provider', 'test-mail': 'providers.md#add-a-provider', group: 'failover-groups.md#make-a-group', dkim: 'dkim.md#add-a-key',
  route: 'routing-rules.md#add-a-rule', transform: 'transform-rules.md#add-a-rule', client: 'clients.md#how-a-client-is-recognized', suppression: 'suppressions.md#add-addresses',
  listener: 'listeners.md#address-and-port', certificate: 'certificates.md', channel: 'notifications.md#add-a-channel', token: 'sign-in.md#api-tokens',
};
export const pageHelp = (page: string, tab?: string) => PAGE_HELP[tab ? `${page}/${tab}` : page] ?? 'index.md';
export const editorHelp = (kind: string) => EDITOR_HELP[kind] ?? 'index.md';
