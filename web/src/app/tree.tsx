import { IconAntenna, IconBell, IconChartBar, IconDevices, IconHistory, IconLayoutDashboard, IconMail, IconRoute, IconSend, IconSettings } from '@tabler/icons-react';
import type { ComponentType } from 'react';
import { t } from '../i18n';
import { Backups, SignInSettings, Tokens } from '../pages/Access';
import { AuditLog } from '../pages/AuditLog';
import { Clients, WaitingClients } from '../pages/Clients';
import { Dashboard } from '../pages/Dashboard';
import { Certificates, Listeners } from '../pages/Listeners';
import { AllMail, Captured, Queue } from '../pages/Mail';
import { Dkim } from '../pages/Dkim';
import { Groups } from '../pages/Groups';
import { Notifications } from '../pages/Notifications';
import { Providers } from '../pages/Providers';
import { Routes, Transforms } from '../pages/Rules';
import { RuleTest } from '../pages/RuleTest';
import { General, Retention } from '../pages/Settings';
import { ClientStats, ProviderStats, RuleStats, Traffic } from '../pages/Statistics';
import { Updates } from '../pages/Updates';
import { Suppressions } from '../pages/Suppressions';

export interface Tab { id: string; label: string; render: ComponentType; perm?: string }
export interface Page { id: string; label: string; icon: ComponentType<{ size?: number }>; perm?: string; render?: ComponentType; tabs?: Tab[] }
export interface PageGroup { id: string; label?: string; pages: Page[] }

/** Sidebar, tabs, breadcrumbs and help are all built from this. */
export const tree: PageGroup[] = [
  { id: 'main', pages: [
    { id: 'dashboard', label: t('page.dashboard'), icon: IconLayoutDashboard, perm: 'view', render: Dashboard },
    { id: 'mail', label: t('page.mail'), icon: IconMail, perm: 'view', tabs: [{ id: 'all', label: t('mail.all'), render: AllMail }, { id: 'queue', label: t('mail.queue'), render: Queue }, { id: 'captured', label: t('mail.captured'), render: Captured }] },
  ] },
  { id: 'setup', label: t('group.setup'), pages: [
    { id: 'providers', label: t('page.providers'), icon: IconSend, perm: 'admin', tabs: [{ id: 'all', label: t('page.providers'), render: Providers }, { id: 'groups', label: t('groups.title'), render: Groups }, { id: 'dkim', label: t('dkim.title'), render: Dkim }] },
    { id: 'rules', label: t('page.rules'), icon: IconRoute, perm: 'rules', tabs: [{ id: 'routing', label: t('routes.title'), render: Routes }, { id: 'transform', label: t('transforms.title'), render: Transforms }, { id: 'test', label: t('ruleTest.title'), render: RuleTest }] },
    { id: 'clients', label: t('page.clients'), icon: IconDevices, perm: 'clients', tabs: [{ id: 'all', label: t('clients.all'), render: Clients }, { id: 'waiting', label: t('clients.waiting'), render: WaitingClients }, { id: 'suppressions', label: t('suppressions.title'), render: Suppressions }] },
    { id: 'listeners', label: t('page.listeners'), icon: IconAntenna, perm: 'admin', tabs: [{ id: 'all', label: t('listeners.all'), render: Listeners }, { id: 'certificates', label: t('listeners.certificates'), render: Certificates }] },
    { id: 'notifications', label: t('page.notifications'), icon: IconBell, perm: 'admin', render: Notifications },
    { id: 'settings', label: t('page.settings'), icon: IconSettings, perm: 'admin', tabs: [{ id: 'general', label: t('common.general'), render: General }, { id: 'sign-in', label: t('oidc.title'), perm: 'own', render: SignInSettings }, { id: 'tokens', label: t('tokens.title'), perm: 'own', render: Tokens }, { id: 'retention', label: t('settings.retention'), render: Retention }, { id: 'backups', label: t('backup.title'), render: Backups }, { id: 'updates', label: t('updates.title'), render: Updates }] },
  ] },
  { id: 'reports', label: t('group.reports'), pages: [
    { id: 'statistics', label: t('page.statistics'), icon: IconChartBar, perm: 'view', tabs: [{ id: 'traffic', label: t('stats.traffic'), render: Traffic }, { id: 'providers', label: t('page.providers'), render: ProviderStats }, { id: 'clients', label: t('page.clients'), render: ClientStats }, { id: 'rules', label: t('page.rules'), render: RuleStats }] },
    { id: 'audit', label: t('page.audit'), icon: IconHistory, perm: 'admin', render: AuditLog },
  ] },
];
export const pageById = (id: string) => tree.flatMap((g) => g.pages).find((p) => p.id === id);
