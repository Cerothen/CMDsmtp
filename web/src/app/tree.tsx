import { IconHistory, IconLayoutDashboard } from '@tabler/icons-react';
import type { ComponentType } from 'react';
import { t } from '../i18n';
import { AuditLog } from '../pages/AuditLog';
import { Dashboard } from '../pages/Dashboard';

export interface Tab { id: string; label: string; render: ComponentType; perm?: string }
export interface Page { id: string; label: string; icon: ComponentType<{ size?: number }>; perm?: string; render?: ComponentType; tabs?: Tab[] }
export interface PageGroup { id: string; label?: string; pages: Page[] }

/** Sidebar, tabs, breadcrumbs and help are all built from this. */
export const tree: PageGroup[] = [
  { id: 'main', pages: [{ id: 'dashboard', label: t('page.dashboard'), icon: IconLayoutDashboard, perm: 'view', render: Dashboard }] },
  { id: 'reports', label: t('group.reports'), pages: [{ id: 'audit', label: t('page.audit'), icon: IconHistory, perm: 'admin', render: AuditLog }] },
];
export const pageById = (id: string) => tree.flatMap((g) => g.pages).find((p) => p.id === id);
/** The superuser may do everything. Other roles arrive with OIDC. */
export const can = (_perm?: string) => true;
