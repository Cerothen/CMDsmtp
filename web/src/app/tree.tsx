import { IconAntenna, IconDevices, IconHistory, IconLayoutDashboard, IconMail, IconRoute, IconSend, IconSettings } from '@tabler/icons-react';
import type { ComponentType } from 'react';
import { t } from '../i18n';
import { AuditLog } from '../pages/AuditLog';
import { Clients, WaitingClients } from '../pages/Clients';
import { Dashboard } from '../pages/Dashboard';
import { Certificates, Listeners } from '../pages/Listeners';
import { AllMail, Captured, Queue } from '../pages/Mail';
import { Groups } from '../pages/Groups';
import { Providers } from '../pages/Providers';
import { Routes, Transforms } from '../pages/Rules';
import { RuleTest } from '../pages/RuleTest';
import { SettingsPage } from '../pages/Settings';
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
    { id: 'providers', label: t('page.providers'), icon: IconSend, perm: 'admin', tabs: [{ id: 'all', label: t('page.providers'), render: Providers }, { id: 'groups', label: t('groups.title'), render: Groups }] },
    { id: 'rules', label: t('page.rules'), icon: IconRoute, perm: 'rules', tabs: [{ id: 'routing', label: t('routes.title'), render: Routes }, { id: 'transform', label: t('transforms.title'), render: Transforms }, { id: 'test', label: t('ruleTest.title'), render: RuleTest }] },
    { id: 'clients', label: t('page.clients'), icon: IconDevices, perm: 'admin', tabs: [{ id: 'all', label: t('clients.all'), render: Clients }, { id: 'waiting', label: t('clients.waiting'), render: WaitingClients }, { id: 'suppressions', label: t('suppressions.title'), render: Suppressions }] },
    { id: 'listeners', label: t('page.listeners'), icon: IconAntenna, perm: 'admin', tabs: [{ id: 'all', label: t('listeners.all'), render: Listeners }, { id: 'certificates', label: t('listeners.certificates'), render: Certificates }] },
    { id: 'settings', label: t('page.settings'), icon: IconSettings, perm: 'admin', render: SettingsPage },
  ] },
  { id: 'reports', label: t('group.reports'), pages: [{ id: 'audit', label: t('page.audit'), icon: IconHistory, perm: 'admin', render: AuditLog }] },
];
export const pageById = (id: string) => tree.flatMap((g) => g.pages).find((p) => p.id === id);
/** The superuser may do everything. Other roles arrive with OIDC. */
export const can = (_perm?: string) => true;
