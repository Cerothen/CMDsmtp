import { Alert, Button, Card, Group, Select, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { IconDownload } from '@tabler/icons-react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, type StatRow } from '../api/client';
import { t } from '../i18n';
import { DataTable, type Column } from '../kit/DataTable';
import { Bar } from '../kit/parts';
import { bytes } from '../lib/format';

const PERIODS = ['1', '7', '30', '90', '365'];
const DAY = 24 * 3600_000;
const number = new Intl.NumberFormat();
const day = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }), hour = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

function useStats(about: string) {
  const [days, setDays] = useState(localStorage.getItem('stats-days') ?? '30');
  const period = PERIODS.includes(days) ? days : '30', hours = period === '1' ? 1 : 24;
  // Whole days as the reader's clock counts them; the start moves only once an hour, so that the query stays the same.
  const now = Math.floor(Date.now() / 3600_000) * 3600_000, start = new Date(now);
  if (period !== '1') { start.setHours(0, 0, 0, 0); start.setDate(start.getDate() - Number(period) + 1); }
  const from = period === '1' ? now - DAY + 3600_000 : start.getTime();
  const query = new URLSearchParams({ about, from: String(from), hours: String(hours), shift: String(-new Date().getTimezoneOffset()) });
  const { data, error } = useQuery({ queryKey: ['stats', query.toString()], queryFn: () => api<{ rows: StatRow[] }>('GET', `/stats?${query}`).then((r) => r.rows), placeholderData: keepPreviousData });
  const bar = (
    <Group align="flex-end" justify="space-between">
      <Select label={t('stats.period')} allowDeselect={false} data={PERIODS.map((value) => ({ value, label: t(`stats.periods.${value}`) }))} value={period} onChange={(v) => { localStorage.setItem('stats-days', v!); setDays(v!); }} />
      <Button component="a" href={`/api/stats.csv?${query}`} download variant="default" leftSection={<IconDownload size={16} />}>{t('common.csv')}</Button>
    </Group>
  );
  return { data, error, bar, hours };
}

const n = (r: StatRow, key: string) => r.counts[key] ?? 0;
const total = (rows: StatRow[], key: string) => rows.reduce((sum, r) => sum + n(r, key), 0);
const count = (key: string): Column<StatRow> => ({ key, title: t(`stats.${key}`), card: 'line', value: (r) => n(r, key), render: (r) => number.format(n(r, key)) });
const result = (good: string, bad: string[]): Column<StatRow> => ({
  key: 'result', title: t('stats.result'), value: (r) => { const all = n(r, good) + bad.reduce((s, k) => s + n(r, k), 0); return all ? n(r, good) / all : 1; },
  render: (r) => { const wrong = bad.reduce((s, k) => s + n(r, k), 0), all = n(r, good) + wrong; return <div style={{ minWidth: 100 }}><Bar label={t('stats.ofAll', { n: n(r, good), total: all })} full={all} parts={[{ value: n(r, good), color: 'green' }, { value: wrong, color: 'red' }]} /></div>; },
});

function Report({ about, first, columns, empty }: { about: string; first?: string; columns: Column<StatRow>[]; empty?: string }) {
  const { data, error, bar, hours } = useStats(about);
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  const rows = data ?? [];
  const start: Column<StatRow> = about === 'time'
    ? { key: 'at', title: t(hours === 1 ? 'stats.hour' : 'stats.day'), card: 'title', value: (r) => r.at, render: (r) => (hours === 1 ? hour : day).format(r.at) }
    : { key: 'name', title: first!, card: 'title', filter: 'text', value: (r) => r.name };
  return (
    <Stack>
      {bar}
      {about === 'time' && (
        <SimpleGrid cols={{ base: 1, xs: 2, md: 4 }}>
          {(['received', 'delivered', 'failed'] as const).map((k) => <Sum key={k} label={t(`stats.${k}`)} value={number.format(total(rows, k))} />)}
          <Sum label={t('stats.bytes')} value={bytes(total(rows, 'bytes'))} />
        </SimpleGrid>
      )}
      <DataTable<StatRow> rows={rows} loading={!data} empty={empty ?? t('stats.empty')} id={(r) => `${r.name} ${r.at}`} columns={[start, ...columns]} />
    </Stack>
  );
}
const Sum = ({ label, value }: { label: string; value: string }) => <Card withBorder><Text size="sm" c="dimmed">{label}</Text><Title order={2}>{value}</Title></Card>;

const size: Column<StatRow> = { key: 'bytes', title: t('stats.bytes'), card: 'line', value: (r) => n(r, 'bytes'), render: (r) => bytes(n(r, 'bytes')) };
const mail = [count('received'), count('recipients'), count('delivered'), count('failed'), result('delivered', ['failed']), size];
export const Traffic = () => <Report about="time" columns={mail} />;
export const ClientStats = () => <Report about="client" first={t('mail.client')} columns={mail} />;
export const ProviderStats = () => <Report about="provider" first={t('mail.provider')} columns={[
  count('attempts'), { ...count('delivered'), title: t('stats.delivered') }, { ...count('deferred') }, { ...count('failed'), title: t('stats.refused') }, count('uncertain'), result('sent', ['deferred', 'failed', 'uncertain']),
  { key: 'ms', title: t('stats.duration'), card: 'line', value: (r) => n(r, 'ms') / Math.max(n(r, 'attempts'), 1), render: (r) => t('stats.seconds', { n: (n(r, 'ms') / Math.max(n(r, 'attempts'), 1) / 1000).toFixed(1) }) },
]} />;
export const RuleStats = () => (
  <Stack gap="xl">
    <div><Title order={4} mb="xs">{t('routes.title')}</Title><Report about="route" first={t('mail.route')} columns={[count('recipients')]} empty={t('stats.noRules')} /></div>
    <div><Title order={4} mb="xs">{t('transforms.title')}</Title><Report about="transform" first={t('stats.transform')} columns={[count('recipients')]} empty={t('stats.noRules')} /></div>
  </Stack>
);
