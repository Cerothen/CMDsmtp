import { IconAntenna, IconBell, IconChartBar, IconDevices, IconHelpCircle, IconHistory, IconLayoutDashboard, IconMail, IconRoute, IconSend, IconSettings } from '@tabler/icons-react';
import type { ComponentType } from 'react';
import { HelpPage } from '../help/HelpPage';
import { tk } from '../i18n';
import { Backups, SignInSettings, Tokens } from '../pages/Access';
import { AuditLog } from '../pages/AuditLog';
import { Clients, WaitingClients } from '../pages/Clients';
import { Dashboard } from '../pages/Dashboard';
import { Certificates, Listeners } from '../pages/Listeners';
import { AllMail, Captured, Queue } from '../pages/Mail';
import { Dkim } from '../pages/Dkim';
import { Groups } from '../pages/Groups';
import { Notifications } from '../pages/Notifications';
import { Personal } from '../pages/Personal';
import { Providers } from '../pages/Providers';
import { Routes, Transforms } from '../pages/Rules';
import { RuleTest } from '../pages/RuleTest';
import { General, Retention } from '../pages/Settings';
import { ClientStats, ProviderStats, RuleStats, Traffic } from '../pages/Statistics';
import { Updates } from '../pages/Updates';
import { Suppressions } from '../pages/Suppressions';

/** Labels are keys, because this is read before the language is known. */
export interface Tab { id: string; label: string; render: ComponentType; perm?: string; /** The settings on it: the key of the label, which `<Option id>` repeats at its place. */ options?: string[] }
export interface Page { id: string; label: string; icon: ComponentType<{ size?: number }>; perm?: string; render?: ComponentType; tabs?: Tab[] }
export interface PageGroup { id: string; label?: string; pages: Page[] }

/** The map of the app: sidebar, tabs, breadcrumbs, help and the search (Ctrl+K) are all built from this and from kinds.ts. */
export const tree: PageGroup[] = [
  { id: 'main', pages: [
    { id: 'dashboard', label: tk('page.dashboard'), icon: IconLayoutDashboard, perm: 'view', render: Dashboard },
    { id: 'mail', label: tk('page.mail'), icon: IconMail, perm: 'view', tabs: [{ id: 'all', label: tk('mail.all'), render: AllMail }, { id: 'queue', label: tk('mail.queue'), render: Queue }, { id: 'captured', label: tk('mail.captured'), render: Captured }] },
  ] },
  { id: 'setup', label: tk('group.setup'), pages: [
    { id: 'providers', label: tk('page.providers'), icon: IconSend, perm: 'admin', tabs: [{ id: 'all', label: tk('page.providers'), render: Providers }, { id: 'groups', label: tk('groups.title'), render: Groups }, { id: 'dkim', label: tk('dkim.title'), render: Dkim }] },
    { id: 'rules', label: tk('page.rules'), icon: IconRoute, perm: 'rules', tabs: [{ id: 'routing', label: tk('routes.title'), render: Routes }, { id: 'transform', label: tk('transforms.title'), render: Transforms }, { id: 'test', label: tk('ruleTest.title'), render: RuleTest }] },
    { id: 'clients', label: tk('page.clients'), icon: IconDevices, perm: 'clients', tabs: [{ id: 'all', label: tk('clients.all'), render: Clients }, { id: 'waiting', label: tk('clients.waiting'), render: WaitingClients }, { id: 'suppressions', label: tk('suppressions.title'), render: Suppressions }] },
    { id: 'listeners', label: tk('page.listeners'), icon: IconAntenna, perm: 'admin', tabs: [{ id: 'all', label: tk('listeners.all'), render: Listeners }, { id: 'certificates', label: tk('listeners.certificates'), render: Certificates }] },
    { id: 'notifications', label: tk('page.notifications'), icon: IconBell, perm: 'admin', render: Notifications },
    { id: 'settings', label: tk('page.settings'), icon: IconSettings, tabs: [
      { id: 'personal', label: tk('account.title'), render: Personal, options: ['account.language', 'account.theme', 'password.title'] },
      { id: 'general', label: tk('common.general'), perm: 'admin', render: General, options: ['settings.hostname', 'settings.autoApprove', 'settings.autoSuppress', 'settings.suppressDays', 'settings.failedPerHour', 'settings.metricsOn', 'settings.metricsNetworks', 'settings.acmeEmail', 'settings.acmeBind', 'settings.acmeDirectory'] },
      { id: 'sign-in', label: tk('oidc.title'), perm: 'own', render: SignInSettings, options: ['oidc.enabled', 'oidc.label', 'oidc.issuer', 'oidc.clientId', 'oidc.secret', 'oidc.roles', 'oidc.claim', 'oidc.scopes', 'oidc.passwordOff'] },
      { id: 'tokens', label: tk('tokens.title'), perm: 'own', render: Tokens },
      { id: 'retention', label: tk('settings.retention'), perm: 'admin', render: Retention, options: ['settings.bodyDays', 'settings.logDays', 'settings.maxBody'] },
      { id: 'backups', label: tk('backup.title'), perm: 'admin', render: Backups, options: ['backup.mail', 'backup.key', 'backup.passphrase', 'backup.password', 'backup.restore'] },
      { id: 'updates', label: tk('updates.title'), perm: 'admin', render: Updates, options: ['updates.mode', 'updates.previews'] },
    ] },
  ] },
  { id: 'reports', label: tk('group.reports'), pages: [
    { id: 'statistics', label: tk('page.statistics'), icon: IconChartBar, perm: 'view', tabs: [{ id: 'traffic', label: tk('stats.traffic'), render: Traffic }, { id: 'providers', label: tk('page.providers'), render: ProviderStats }, { id: 'clients', label: tk('page.clients'), render: ClientStats }, { id: 'rules', label: tk('page.rules'), render: RuleStats }] },
    { id: 'audit', label: tk('page.audit'), icon: IconHistory, perm: 'admin', render: AuditLog },
  ] },
  { id: 'end', pages: [{ id: 'help', label: tk('common.help'), icon: IconHelpCircle, render: HelpPage }] },
];
/** A page whose tabs all need something else isn't there for this person. */
export const tabsFor = (p: Page, can: (perm?: string) => boolean) => (p.tabs ?? []).filter((x) => can(x.perm));
export const shown = (p: Page, can: (perm?: string) => boolean) => can(p.perm) && (!p.tabs || tabsFor(p, can).length > 0);
export const pageById = (id: string) => tree.flatMap((g) => g.pages).find((p) => p.id === id);
