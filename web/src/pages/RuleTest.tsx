import { Alert, Badge, Button, Card, SegmentedControl, Select, SimpleGrid, Stack, Text, Textarea, TextInput } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api, useCan, useRows, type Client, type Listener, type Mail, type MailDetail, type MailView, type TestResult } from '../api/client';
import { t } from '../i18n';
import { Diff } from '../kit/Diff';
import { Edits } from '../kit/Edits';
import { EditorWindow, registerEditor, WIDE, type EditorProps } from '../kit/EditorStack';
import { Formatted } from '../kit/Formatted';
import { info, Line } from '../kit/parts';
import { PickLink } from '../kit/Links';
import { TagsField } from '../kit/TagsField';
import { failed, useForm } from '../kit/useForm';
import { exact } from '../lib/format';

const SAMPLE = 'From: Printer <printer@example.com>\nTo: Office <office@example.com>\nSubject: Paper is low\n\nTray 2 needs paper.\n';
const START = { listenerId: 0, clientId: 0, ip: '', auth: 'address', mailFrom: 'printer@example.com', to: ['office@example.com'], raw: SAMPLE, mailId: 0 };

/** The mail as it came in: without the recipients that rules added. */
function envelopeOf(m: MailDetail, listeners: Listener[]): Partial<typeof START> {
  const added = m.deliveries.flatMap((x) => (x.edits?.edits ?? []).filter((e) => e.kind === 'bcc').map((e) => `${x.id} ${e.after}`));
  return {
    mailId: m.id, mailFrom: m.mailFrom, clientId: m.clientId, listenerId: listeners.find((l) => l.name === m.listenerName)?.id ?? 0, ip: m.clientIp,
    auth: ['address', 'password', 'certificate'].includes(m.auth) ? m.auth : 'address', to: [...new Set(m.to.filter((r) => !added.includes(`${r.delivery} ${r.address}`)).map((r) => r.address))],
  };
}
const nameOf = (m: Mail) => [m.subject || t('mail.noSubject'), m.headerFrom || m.mailFrom, exact(m.receivedAt)].filter(Boolean).join(' · ');

/** Runs a mail through the rules exactly as a real one, without storing or sending it. */
export function RuleTest({ mail }: { mail?: string }) {
  const listeners = useRows<Listener>('listeners').data, clients = useRows<Client>('clients').data ?? [], mayRead = useCan()('mail');
  const { d, set, error, refuse } = useForm(START);
  const [chosen, setChosen] = useState<Mail | null>(null);
  const test = useMutation({ mutationFn: (x: typeof START) => api<{ rows: TestResult[]; before: MailView }>('POST', '/rule-test', { ...x, raw: x.mailId ? '' : x.raw }), onError: refuse });
  const take = useMutation({
    mutationFn: (id: string) => api<MailDetail>('GET', `/mail/${id}`), onError: failed,
    onSuccess: (m) => { const x = { ...d, ...envelopeOf(m, listeners ?? []) }; setChosen(m); set(x); test.mutate(x); },
  });
  const first = useRef(mail), load = take.mutate;
  useEffect(() => { if (first.current && listeners) { load(first.current); first.current = undefined; } }, [listeners, load]);
  const choose = (id: string | null) => { test.reset(); if (id) load(id); else { setChosen(null); set({ ...START }); } };
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('ruleTest.how')}</Text>
      {mayRead && <PickMail chosen={chosen} onChange={choose} />}
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }}>
        <PickLink kind="client" noNew label={t('mail.client')} placeholder={t('ruleTest.none')} options={clients} value={d.clientId} onChange={(id) => set({ clientId: id ?? 0 })} />
        <PickLink kind="listener" noNew label={t('mail.listener')} placeholder={t('ruleTest.none')} options={listeners ?? []} value={d.listenerId} onChange={(id) => set({ listenerId: id ?? 0 })} />
        <Select {...info(t('mail.signIn'), t('mail.signInHint'))} allowDeselect={false} data={['address', 'password', 'certificate'].map((value) => ({ value, label: t(`rules.auth.${value}`) }))} value={d.auth} onChange={(v) => set({ auth: v! })} />
        <TextInput {...info(t('ruleTest.ip'), t('ruleTest.ipHint'))} placeholder="127.0.0.1" value={d.ip} error={error('ip')} onChange={(e) => set({ ip: e.currentTarget.value })} />
      </SimpleGrid>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <TextInput {...info(t('mail.sender'), t('mail.senderHint'))} value={d.mailFrom} error={error('mailFrom')} onChange={(e) => set({ mailFrom: e.currentTarget.value })} />
        <TagsField label={t('mail.recipients')} required value={d.to} error={error('to')} onChange={(to) => set({ to })} />
      </SimpleGrid>
      {!d.mailId && <Textarea {...info(t('ruleTest.raw'), t('ruleTest.rawHint'))} required autosize minRows={6} maxRows={18} spellCheck={false} styles={{ input: { fontFamily: 'var(--mantine-font-family-monospace)' } }} value={d.raw} error={error('raw')} onChange={(e) => set({ raw: e.currentTarget.value })} />}
      <div><Button loading={test.isPending || take.isPending} onClick={() => test.mutate(d)}>{t('ruleTest.run')}</Button></div>
      {test.data?.rows.map((o, i) => <Result key={`${test.submittedAt}-${i}`} o={o} n={i + 1} before={test.data.before} mayRead={mayRead} />)}
    </Stack>
  );
}

function PickMail({ chosen, onChange }: { chosen: Mail | null; onChange: (id: string | null) => void }) {
  const [text, setText] = useState('');
  const label = chosen ? nameOf(chosen) : '';
  const [searched] = useDebouncedValue(text === label ? '' : text, 300);
  const { data } = useQuery({ queryKey: ['mail', 'pick', searched], queryFn: () => api<{ rows: Mail[] }>('GET', `/mail?${new URLSearchParams({ dir: 'desc', text: searched, page: '0', size: '25' })}`), placeholderData: keepPreviousData });
  const rows = [...(chosen ? [chosen] : []), ...(data?.rows ?? []).filter((m) => m.id !== chosen?.id && m.auth !== 'web')];
  return (
    <Select {...info(t('ruleTest.mail'), t('ruleTest.mailHint'))} placeholder={t('ruleTest.mailFind')} searchable clearable maxDropdownHeight={320} nothingFoundMessage={t('ruleTest.noMail')}
      filter={({ options }) => options} data={rows.map((m) => ({ value: String(m.id), label: nameOf(m) }))} value={chosen ? String(chosen.id) : null} searchValue={text} onSearchChange={setText} onChange={onChange} />
  );
}

function Result({ o, n, before, mayRead }: { o: TestResult; n: number; before: MailView; mayRead: boolean }) {
  const [view, setView] = useState<'after' | 'before' | 'changes'>('after');
  const v = view === 'before' ? before : o.view;
  return (
    <Card withBorder role="region" aria-label={t('ruleTest.result', { n })}>
      <Stack gap="sm">
        <Stack gap={6}>
          <Line label={t('mail.recipients')}><span style={{ overflowWrap: 'anywhere' }}>{o.to.join(', ')}</span></Line>
          <Line label={t('ruleTest.way')}>{o.state === 'captured' ? t('ruleTest.captured') : o.group ? t('ruleTest.group', { group: o.group, provider: o.provider || '…' }) : o.provider || <Badge variant="light" color="red">{t('ruleTest.nobody')}</Badge>}</Line>
          <Line label={t('mail.route')}>{o.route || t('mail.noRoute')}</Line>
          <Line label={t('mail.sender')}>{o.mailFrom || t('mail.nobody')}</Line>
        </Stack>
        {Object.entries(o.refused).map(([to, why]) => <Alert key={to} color="orange">{t('ruleTest.refused', { to })} {why}</Alert>)}
        <div>
          <Text size="sm" fw={600}>{t('edits.title')}</Text>
          {!o.edits?.length && <Text size="sm" c="dimmed">{t('edits.none')}</Text>}
          <Edits edits={o.edits} notes={o.notes} />
        </div>
        <div><SegmentedControl aria-label={t('diff.view')} data={(['after', 'before', 'changes'] as const).map((value) => ({ value, label: t(`ruleTest.views.${value}`) }))} value={view} onChange={(x) => setView(x as typeof view)} /></div>
        {view === 'changes' ? <Diff changes={o.changes} /> : (
          <Stack gap="xs">
            {([['mail.subject', v.subject], ['mail.from', v.from], ['mail.to', v.to], ['transforms.kinds.reply_to', v.replyTo]] as const).map(([k, x]) => x && <Line key={k} label={t(k)}><span style={{ overflowWrap: 'anywhere' }}>{x}</span></Line>)}
            {mayRead ? <Formatted key={view} c={v} /> : <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{v.text}</Text>}
          </Stack>
        )}
      </Stack>
    </Card>
  );
}

const TestWindow = ({ id }: EditorProps) => <EditorWindow title={t('ruleTest.title')} dirty={false}><RuleTest mail={id ?? undefined} /></EditorWindow>;
registerEditor('rule-test', TestWindow, WIDE);
