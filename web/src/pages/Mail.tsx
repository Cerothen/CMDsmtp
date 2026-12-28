import { Alert, Badge, Button, Card, Center, Code, Fieldset, Group, Loader, Menu, SegmentedControl, Select, Stack, Tabs, Text, TextInput, Tooltip } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconChevronDown } from '@tabler/icons-react';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo, useState } from 'react';
import { api, useCan, useRows, type Content, type Delivery, type Mail, type MailDetail, type Provider } from '../api/client';
import { t } from '../i18n';
import { useConfirm } from '../kit/Confirm';
import { Diff } from '../kit/Diff';
import { Edits } from '../kit/Edits';
import { EditorWindow, registerEditor, useEditor, WIDE, type EditorProps } from '../kit/EditorStack';
import { Line } from '../kit/parts';
import { ReportTable, useReportState } from '../kit/ReportTable';
import { failed } from '../kit/useForm';
import { bytes, exact, when } from '../lib/format';
import { cleanMail } from '../lib/mailHtml';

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

const TABS = ['summary', 'formatted', 'raw', 'changes', 'attempts', 'files'] as const;
type TabId = (typeof TABS)[number];

function MailWindow({ id }: EditorProps) {
  const { data: m, error } = useMail(id);
  const qc = useQueryClient(), confirm = useConfirm();
  const may = useCan()('mail');
  const [tab, setTab] = useState<TabId>('summary');
  const [chosen, setChosen] = useState<number | null>(null);
  const act = useMutation({
    mutationFn: ({ what, provider = 0 }: { what: 'retry' | 'stop'; provider?: number }) => api('POST', `/mail/${id}/${what}`, what === 'retry' ? { provider } : undefined),
    onError: failed,
    onSuccess: (_, { what }) => notifications.show({ message: t(`mail.${what}Done`), color: 'green' }),
    onSettled: () => qc.invalidateQueries(),
  });
  const delivery = m?.deliveries.find((x) => x.id === chosen) ?? m?.deliveries[0];
  const reads = tab !== 'summary' && tab !== 'attempts';
  // Each reading is noted in the audit log, so this is fetched once and not after every change.
  const content = useQuery({ queryKey: ['content', id, delivery?.id], queryFn: () => api<Content>('GET', `/mail/${id}/content?delivery=${delivery!.id}`), enabled: reads && !!delivery && !!m?.hasBody, staleTime: 'static', gcTime: 0, retry: false });
  const stop = async () => { if (await confirm({ title: t('mail.stopTitle'), body: t('mail.stopText'), confirmLabel: t('mail.stop'), danger: true })) act.mutate({ what: 'stop' }); };
  if (!m || !delivery) return <EditorWindow title={t('page.mail')} dirty={false}>{error ? <Alert color="red">{error.message}</Alert> : <Center py="md"><Loader size="sm" /></Center>}</EditorWindow>;
  const unsent = m.deliveries.some((x) => ['deferred', 'failed', 'dead-letter', 'captured'].includes(x.state));
  const again = t(m.state === 'captured' ? 'mail.release' : 'mail.retry');
  const several = m.deliveries.length > 1;
  const people = (x: number) => m.to.filter((r) => r.delivery === x).map((r) => r.address).join(', ');
  return (
    <EditorWindow title={m.subject || t('mail.noSubject')} dirty={false} footer={(
      <Group gap="xs">
        {may && unsent && m.hasBody && (
          <Button.Group>
            <Button variant="light" loading={act.isPending} onClick={() => act.mutate({ what: 'retry' })}>{again}</Button>
            <Menu position="top-start" withinPortal zIndex={1000}>
              <Menu.Target><Button variant="light" px={8} disabled={act.isPending} aria-label={t('mail.retryWith')}><IconChevronDown size={16} /></Button></Menu.Target>
              <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>
                <Menu.Label>{t('mail.retryWith')}</Menu.Label>
                <Others onPick={(provider) => act.mutate({ what: 'retry', provider })} />
              </Menu.Dropdown>
            </Menu>
          </Button.Group>
        )}
        {may && m.deliveries.some((x) => ['held', 'queued', 'deferred'].includes(x.state)) && <Button variant="light" color="red" disabled={act.isPending} onClick={() => void stop()}>{t('mail.stop')}</Button>}
      </Group>
    )}>
      <Tabs value={tab} onChange={(v) => v && setTab(v as TabId)}>
        <Tabs.List mb="md" style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>{TABS.filter((x) => may || x === 'summary' || x === 'attempts').map((x) => <Tabs.Tab key={x} value={x}>{t(`mail.tabs.${x}`)}</Tabs.Tab>)}</Tabs.List>
      </Tabs>
      <Stack gap="sm" role="tabpanel" aria-label={t(`mail.tabs.${tab}`)}>
        {several && reads && <Select label={t('mail.version')} maw={480} allowDeselect={false} data={m.deliveries.map((x) => ({ value: String(x.id), label: people(x.id) }))} value={String(delivery.id)} onChange={(v) => setChosen(Number(v))} />}
        {tab === 'summary' && <Summary m={m} unsent={unsent} />}
        {tab === 'attempts' && (
          <Stack gap="xs">
            {m.attempts.length === 0 && <Text size="sm" c="dimmed">{t('mail.noAttempts')}</Text>}
            {m.attempts.map((a, i) => <Entry key={i} title={`${exact(a.at)} · ${a.provider}`} state={a.outcome} text={a.reply} more={[t('mail.took', { n: (a.durationMs / 1000).toFixed(1) }), a.tls ? t('mail.encrypted', { v: a.tls }) : t('mail.plain'), several ? people(a.delivery) : ''].filter(Boolean).join(' · ')} />)}
          </Stack>
        )}
        {reads && !m.hasBody && <Text size="sm" c="dimmed">{t('mail.contentGone')}</Text>}
        {reads && content.error && <Alert color="red">{content.error.message}</Alert>}
        {reads && content.isLoading && <Center py="md"><Loader size="sm" /></Center>}
        {reads && content.data && <MailContent key={delivery.id} tab={tab} c={content.data} delivery={delivery} base={`/api/mail/${id}`} />}
      </Stack>
    </EditorWindow>
  );
}
registerEditor('mail', MailWindow, WIDE);

function Others({ onPick }: { onPick: (id: number) => void }) {
  const providers = useRows<Provider>('providers').data ?? [];
  return providers.filter((p) => p.enabled).map((p) => <Menu.Item key={p.id} onClick={() => onPick(p.id)}>{p.name}</Menu.Item>);
}

function Summary({ m, unsent }: { m: MailDetail; unsent: boolean }) {
  return (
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
        </Stack>
      </Card>
      {m.deliveries.map((x) => (
        <Fieldset key={x.id} legend={x.route ? t('mail.byRoute', { name: x.route }) : t('mail.recipients')}>
          <Stack gap="xs">
            {m.to.filter((r) => r.delivery === x.id).map((r) => <Entry key={r.address} title={r.address} state={r.state === 'open' ? x.state : r.state} text={r.reply || (r.state === 'open' ? x.reply : '')} />)}
            {x.provider && <Line label={t('mail.provider')}>{x.provider}</Line>}
            {x.state === 'deferred' && <Line label={t('mail.next')}><span title={exact(x.nextAt)}>{when(x.nextAt)}</span></Line>}
            {x.mailFrom && <Line label={t('mail.newSender')}>{x.mailFrom}</Line>}
            {x.changed && <Text size="xs" c="dimmed">{t('mail.changedByRules')}</Text>}
          </Stack>
        </Fieldset>
      ))}
    </Stack>
  );
}

function MailContent({ tab, c, delivery, base }: { tab: TabId; c: Content; delivery: Delivery; base: string }) {
  const query = `?delivery=${delivery.id}`;
  const [which, setWhich] = useState<'sent' | 'original'>('sent');
  if (tab === 'formatted') return <Formatted c={c} />;
  if (tab === 'changes') return <Stack gap="md"><Edits edits={delivery.edits?.edits ?? null} notes={delivery.edits?.notes ?? null} /><Diff changes={c.changes} /></Stack>;
  if (tab === 'files') {
    if (!c.files.length) return <Text size="sm" c="dimmed">{t('mail.noFiles')}</Text>;
    return <Stack gap="xs">{c.files.map((f, i) => (
      <Group key={i} justify="space-between" wrap="nowrap">
        <div style={{ minWidth: 0, overflowWrap: 'anywhere' }}><Text size="sm">{f.name}</Text><Text size="xs" c="dimmed">{f.type} · {bytes(f.size)}</Text></div>
        <Button component="a" variant="default" size="compact-sm" href={`${base}/files/${i}${query}`} download aria-label={t('mail.downloadNamed', { name: f.name })}>{t('mail.download')}</Button>
      </Group>
    ))}<Text size="xs" c="dimmed">{t('mail.filesHint')}</Text></Stack>;
  }
  return (
    <Stack gap="xs">
      <Group>
        <SegmentedControl aria-label={t('mail.tabs.raw')} data={(['sent', 'original'] as const).map((value) => ({ value, label: t(`mail.raws.${value}`) }))} value={which} onChange={(v) => setWhich(v as 'sent')} />
        <Button component="a" variant="default" href={`${base}/raw${query}&which=${which}`} download>{t('mail.download')}</Button>
      </Group>
      {(which === 'sent' ? c.sentCut : c.originalCut) && <Alert color="blue">{t('mail.cut')}</Alert>}
      <Code block style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{which === 'sent' ? c.sent : c.original}</Code>
    </Stack>
  );
}

function Formatted({ c }: { c: Content }) {
  const [images, setImages] = useState(false);
  const [plain, setPlain] = useState(!c.html);
  const clean = useMemo(() => cleanMail(c.html, c.inline, images), [c, images]);
  const frame = useQuery({ queryKey: ['frame', clean.html, images], queryFn: () => api<{ key: string }>('POST', '/frame', { html: clean.html, images }), enabled: !plain, staleTime: 'static', gcTime: 0 });
  return (
    <Stack gap="xs">
      {c.html && c.text && <div><SegmentedControl aria-label={t('mail.tabs.formatted')} data={[{ value: 'html', label: t('mail.asHtml') }, { value: 'text', label: t('mail.asText') }]} value={plain ? 'text' : 'html'} onChange={(v) => setPlain(v === 'text')} /></div>}
      {c.cut && <Alert color="blue">{t('mail.cut')}</Alert>}
      {!plain && clean.blocked && <Alert color="blue"><Group justify="space-between">{t('mail.imagesBlocked')}<Button size="compact-sm" variant="default" onClick={() => setImages(true)}>{t('mail.loadImages')}</Button></Group></Alert>}
      {plain ? <Text size="sm" component="div" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{c.text || t('mail.noText')}</Text>
        : frame.error ? <Alert color="red">{frame.error.message}</Alert>
          : frame.data && <iframe title={t('mail.tabs.formatted')} sandbox="" referrerPolicy="no-referrer" src={`/api/frame/${frame.data.key}`} style={{ width: '100%', height: '55vh', border: '1px solid var(--mantine-color-default-border)', borderRadius: 'var(--mantine-radius-sm)', background: 'white', colorScheme: 'light' }} />}
    </Stack>
  );
}

const Entry = ({ title, state, text, more }: { title: string; state: string; text: string; more?: string }) => (
  <Group justify="space-between" wrap="nowrap" align="flex-start">
    <div style={{ minWidth: 0, overflowWrap: 'anywhere' }}><Text size="sm">{title}</Text>{text && <Text size="xs" c="dimmed">{text}</Text>}{more && <Text size="xs" c="dimmed">{more}</Text>}</div>
    <StateBadge state={state} />
  </Group>
);
