import { Alert, Badge, Button, Card, Center, Fieldset, Group, Loader, Select, Stack, Text, TextInput, Tooltip } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, type Mail, type MailDetail } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from '../kit/Confirm';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { Line } from '../kit/parts';
import { ReportTable, useReportState } from '../kit/ReportTable';
import { failed } from '../kit/useForm';
import { bytes, exact, when } from '../lib/format';

const COLOR: Record<string, string> = { held: 'yellow', queued: 'blue', sending: 'blue', deferred: 'yellow', sent: 'green', failed: 'red', 'dead-letter': 'red', captured: 'blue', uncertain: 'orange', open: 'gray' };
const STATES = ['held', 'queued', 'sending', 'deferred', 'sent', 'failed', 'dead-letter', 'captured'];
const WAITING = ['held', 'queued', 'sending', 'deferred'];

export const StateBadge = ({ state }: { state: string }) => <Tooltip label={t(`mail.why.${state}`)} multiline maw={300}><Badge variant="light" color={COLOR[state]}>{t(`mail.states.${state}`)}</Badge></Tooltip>;
export const useMail = (id: string | null) => useQuery({ queryKey: ['mail', id], queryFn: () => api<MailDetail>('GET', `/mail/${id}`), enabled: !!id });

function MailList({ states }: { states: string[] }) {
  const editor = useEditor();
  const [state, setState] = useReportState('receivedAt');
  const [only, setOnly] = useState<string | null>(null);
  const [text, setText] = useState('');
  const [searched] = useDebouncedValue(text, 300);
  const filter = new URLSearchParams({ dir: state.dir, state: only ?? (states.length < STATES.length ? states.join() : ''), text: searched });
  const { data, error } = useQuery({
    queryKey: ['mail', 'list', filter.toString(), state.page, state.size],
    queryFn: () => api<{ rows: Mail[]; total: number }>('GET', `/mail?${filter}&page=${state.page}&size=${state.size}`),
    placeholderData: keepPreviousData,
  });
  return (
    <Stack>
      <Group align="flex-end">
        <TextInput label={t('mail.search')} placeholder={t('mail.searchHint')} value={text} onChange={(e) => { setText(e.currentTarget.value); setState({}); }} />
        {states.length > 1 && <Select label={t('mail.state')} placeholder={t('mail.any')} clearable data={states.map((value) => ({ value, label: t(`mail.states.${value}`) }))} value={only} onChange={(v) => { setOnly(v); setState({}); }} />}
      </Group>
      <ReportTable<Mail>
        rows={data?.rows} total={data?.total ?? 0} error={error} state={state} onState={setState} onOpen={(m) => editor.open('mail', String(m.id))}
        columns={[
          { key: 'receivedAt', title: t('mail.received'), sortable: true, width: 160, card: 'line', render: (m) => <span title={exact(m.receivedAt)}>{when(m.receivedAt)}</span> },
          { key: 'state', title: t('mail.state'), width: 130, card: 'line', render: (m) => <StateBadge state={m.state} /> },
          { key: 'subject', title: t('mail.subject'), card: 'title', render: (m) => m.subject || <Text span inherit c="dimmed">{t('mail.noSubject')}</Text> },
          { key: 'from', title: t('mail.from'), card: 'line', render: (m) => m.headerFrom || m.mailFrom },
          { key: 'to', title: t('mail.to'), card: 'line', render: (m) => <span title={m.recipients}>{m.recipients.length > 80 ? `${m.recipients.slice(0, 80)}…` : m.recipients}</span> },
          { key: 'client', title: t('mail.client'), width: 150, card: 'line', render: (m) => m.clientName },
        ]}
      />
    </Stack>
  );
}
export const AllMail = () => <MailList states={STATES} />;
export const Captured = () => <MailList states={['captured']} />;
export const Queue = () => <MailList states={WAITING} />;

function MailWindow({ id }: EditorProps) {
  const { data: m, error } = useMail(id);
  const qc = useQueryClient(), confirm = useConfirm();
  const act = useMutation({
    mutationFn: (what: 'retry' | 'stop') => api('POST', `/mail/${id}/${what}`),
    onError: failed,
    onSuccess: (_, what) => notifications.show({ message: t(`mail.${what}Done`), color: 'green' }),
    onSettled: () => qc.invalidateQueries(),
  });
  const stop = async () => { if (await confirm({ title: t('mail.stopTitle'), body: t('mail.stopText'), confirmLabel: t('mail.stop'), danger: true })) act.mutate('stop'); };
  if (!m) return <EditorWindow title={t('page.mail')} dirty={false}>{error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>}</EditorWindow>;
  const unsent = ['deferred', 'failed', 'dead-letter', 'captured'].includes(m.state);
  return (
    <EditorWindow title={m.subject || t('mail.noSubject')} dirty={false} footer={(
      <Group gap="xs">
        {unsent && m.hasBody && <Button variant="light" loading={act.isPending} onClick={() => act.mutate('retry')}>{t(m.state === 'captured' ? 'mail.release' : 'mail.retry')}</Button>}
        {['held', 'queued', 'deferred'].includes(m.state) && <Button variant="light" color="red" disabled={act.isPending} onClick={() => void stop()}>{t('mail.stop')}</Button>}
      </Group>
    )}>
      <Stack gap="sm">
        <Group gap="xs"><StateBadge state={m.state} /><Text size="sm" c="dimmed">{t(`mail.why.${m.state}`)}</Text></Group>
        {unsent && !m.hasBody && <Alert color="blue">{t('mail.bodyGone')}</Alert>}
        <Card withBorder>
          <Stack gap={6}>
            <Line label={t('mail.received')}>{exact(m.receivedAt)}</Line>
            <Line label={t('mail.from')}>{m.headerFrom}</Line>
            <Line label={t('mail.sender')}>{m.mailFrom || t('mail.nobody')}</Line>
            <Line label={t('mail.client')}>{`${m.clientName} · ${m.clientIp}`}</Line>
            <Line label={t('mail.signIn')}>{t(`mail.auth.${m.auth}`)}</Line>
            {m.listenerName && <Line label={t('mail.listener')}>{m.listenerName}</Line>}
            <Line label={t('mail.size')}>{bytes(m.size)}</Line>
            <Line label={t('mail.messageId')}><span style={{ overflowWrap: 'anywhere' }}>{m.messageId}</span></Line>
            {m.state === 'deferred' && <Line label={t('mail.next')}><span title={exact(m.nextAt)}>{when(m.nextAt)}</span></Line>}
          </Stack>
        </Card>
        <Fieldset legend={t('mail.recipients')}>
          <Stack gap="xs">{m.to.map((r) => <Entry key={r.address} title={r.address} state={r.state} text={r.reply} />)}</Stack>
        </Fieldset>
        <Fieldset legend={t('mail.attempts')}>
          <Stack gap="xs">
            {m.attempts.length === 0 && <Text size="sm" c="dimmed">{t('mail.noAttempts')}</Text>}
            {m.attempts.map((a, i) => <Entry key={i} title={`${exact(a.at)} · ${a.provider}`} state={a.outcome} text={a.reply} more={`${t('mail.took', { n: (a.durationMs / 1000).toFixed(1) })} · ${a.tls ? t('mail.encrypted', { v: a.tls }) : t('mail.plain')}`} />)}
          </Stack>
        </Fieldset>
      </Stack>
    </EditorWindow>
  );
}
registerEditor('mail', MailWindow);

const Entry = ({ title, state, text, more }: { title: string; state: string; text: string; more?: string }) => (
  <Group justify="space-between" wrap="nowrap" align="flex-start">
    <div style={{ minWidth: 0, overflowWrap: 'anywhere' }}><Text size="sm">{title}</Text>{text && <Text size="xs" c="dimmed">{text}</Text>}{more && <Text size="xs" c="dimmed">{more}</Text>}</div>
    <StateBadge state={state} />
  </Group>
);
