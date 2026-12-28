import { Alert, Button, Card, Center, Group, Loader, Pagination, Select, Stack, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { DataTable as Table } from 'mantine-datatable';
import { useState, type ReactNode } from 'react';
import { t } from '../i18n';

export interface ReportColumn<T> { key: string; title: string; render: (row: T) => ReactNode; sortable?: boolean; width?: number; /** What it becomes in the cards of a small screen. */ card?: 'title' | 'line' }
export interface ReportState { page: number; size: number; sort: string; dir: 'asc' | 'desc' }

const SIZES = ['10', '25', '50', '100', '250'];
const SIZE_KEY = 'report-rows';

/** Page, size and order of a report table. Go back to page 1 when a filter changes. */
export function useReportState(sort: string) {
  const [state, set] = useState<ReportState>(() => {
    const kept = localStorage.getItem(SIZE_KEY) ?? '';
    return { page: 1, size: Number(SIZES.includes(kept) ? kept : 25), sort, dir: 'desc' };
  });
  return [state, (x: Partial<ReportState>) => { if (x.size) localStorage.setItem(SIZE_KEY, String(x.size)); set((o) => ({ ...o, page: 1, ...x })); }] as const;
}

/** The table for lists that grow without end: the server filters, sorts and pages. */
export function ReportTable<T extends { id: number }>(p: { rows?: T[]; total: number; error?: Error | null; columns: ReportColumn<T>[]; state: ReportState; onState: (x: Partial<ReportState>) => void; csv?: string; onOpen?: (row: T) => void }) {
  const small = useMediaQuery('(max-width: 62em)', undefined, { getInitialValueInEffect: false });
  const { page, size, sort, dir } = p.state;
  const nothing = <Text size="sm" c="dimmed" ta="center" py="md">{t('empty')}</Text>;
  if (p.error && !p.rows) return <Alert color="red">{p.error.message}</Alert>;
  const title = p.columns.find((c) => c.card === 'title') ?? p.columns[0];
  return (
    <Stack gap="xs">
      {small ? (
        <>
          {!p.rows && <Center py="md"><Loader size="sm" /></Center>}
          {p.rows?.length === 0 && nothing}
          {p.rows?.map((r) => (
            <Card key={r.id} withBorder padding="sm" onClick={() => p.onOpen?.(r)} style={{ cursor: p.onOpen && 'pointer' }}>
              <Text fw={600} component="div">{title.render(r)}</Text>
              {p.columns.filter((c) => c.card === 'line').map((c) => <Text key={c.key} size="sm" c="dimmed" component="div" style={{ overflowWrap: 'anywhere' }}>{c.title}: {c.render(r)}</Text>)}
            </Card>
          ))}
        </>
      ) : (
        <Table<T>
          withTableBorder borderRadius="md" striped highlightOnHover minHeight={p.rows?.length ? undefined : 150}
          fetching={!p.rows} customLoader={<Loader size="sm" />} emptyState={p.rows ? nothing : <span />}
          records={p.rows ?? []} sortStatus={{ columnAccessor: sort, direction: dir }} onSortStatusChange={(s) => p.onState({ sort: String(s.columnAccessor), dir: s.direction })}
          onRowClick={p.onOpen ? ({ record }) => p.onOpen!(record) : undefined}
          columns={[
            ...p.columns.map((c) => ({ accessor: c.key, title: c.title, sortable: c.sortable, width: c.width, render: c.render })),
            // So that the keyboard can open a row too.
            ...(p.onOpen ? [{ accessor: '__open', title: '', width: 90, textAlign: 'right' as const, render: (r: T) => <Button size="compact-sm" variant="light" onClick={(e) => { e.stopPropagation(); p.onOpen!(r); }}>{t('common.open')}</Button> }] : []),
          ]}
        />
      )}
      <Group justify="space-between">
        <Group gap="xs">
          <Select size="xs" w={80} data={SIZES} value={String(size)} allowDeselect={false} onChange={(v) => v && p.onState({ size: Number(v) })} aria-label={t('common.rows')} />
          <Text size="sm" c="dimmed">{t('common.of', { from: p.total ? (page - 1) * size + 1 : 0, to: Math.min(page * size, p.total), total: p.total })}</Text>
          {p.csv && <Button component="a" href={p.csv} download size="compact-sm" variant="light">{t('common.csv')}</Button>}
        </Group>
        <Pagination size="sm" value={page} total={Math.max(1, Math.ceil(p.total / size))} onChange={(n) => p.onState({ page: n })} getControlProps={(c) => ({ 'aria-label': t(`common.${c}`) })} />
      </Group>
    </Stack>
  );
}
