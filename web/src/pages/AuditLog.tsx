import { Badge, Group, Select, Stack, TextInput } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, type AuditEntry } from '../api/client';
import { known, t } from '../i18n';
import { ReportTable, useReportState } from '../kit/ReportTable';
import { exact } from '../lib/format';
import en from '../locales/en.json';

const name = (action: string) => (known(`audit.actions.${action}`) ? t(`audit.actions.${action}`) : action);

export function AuditLog() {
  const [state, setState] = useReportState('at');
  const [action, setAction] = useState<string | null>(null);
  const [text, setText] = useState('');
  const [searched] = useDebouncedValue(text, 300);
  const filter = new URLSearchParams({ sort: state.sort, dir: state.dir, action: action ?? '', text: searched });
  const { data, error } = useQuery({
    queryKey: ['audit', filter.toString(), state.page, state.size],
    queryFn: () => api<{ rows: AuditEntry[]; total: number }>('GET', `/audit?${filter}&page=${state.page}&size=${state.size}`),
    placeholderData: keepPreviousData,
  });
  return (
    <Stack>
      <Group align="flex-end">
        <TextInput label={t('audit.search')} placeholder={t('audit.searchHint')} value={text} onChange={(e) => { setText(e.currentTarget.value); setState({}); }} />
        <Select label={t('audit.action')} placeholder={t('audit.any')} clearable data={Object.keys(en.audit.actions).map((value) => ({ value, label: name(value) }))} value={action} onChange={(v) => { setAction(v); setState({}); }} />
      </Group>
      <ReportTable<AuditEntry>
        rows={data?.rows} total={data?.total ?? 0} error={error} state={state} onState={setState} csv={`/api/audit.csv?${filter}`}
        columns={[
          { key: 'at', title: t('audit.time'), sortable: true, width: 200, card: 'line', render: (e) => exact(e.at) },
          { key: 'actor', title: t('audit.actor'), sortable: true, width: 160, card: 'line', render: (e) => e.actor },
          { key: 'action', title: t('audit.action'), sortable: true, width: 170, card: 'line', render: (e) => <Badge variant="light" color={e.action === 'session.refused' ? 'red' : 'gray'} size="sm" tt="none">{name(e.action)}</Badge> },
          { key: 'summary', title: t('audit.summary'), card: 'title', render: (e) => e.summary },
          { key: 'ip', title: t('audit.ip'), sortable: true, width: 160, card: 'line', render: (e) => e.ip },
        ]}
      />
    </Stack>
  );
}
