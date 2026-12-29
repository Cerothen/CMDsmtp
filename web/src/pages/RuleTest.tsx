import { Alert, Badge, Button, Card, Select, SimpleGrid, Stack, Text, Textarea, TextInput } from '@mantine/core';
import { useMutation } from '@tanstack/react-query';
import { api, useRows, type Client, type Listener, type TestResult } from '../api/client';
import { t } from '../i18n';
import { Diff } from '../kit/Diff';
import { Edits } from '../kit/Edits';
import { info, Line } from '../kit/parts';
import { useForm } from '../kit/useForm';
import { TagsField } from '../kit/TagsField';

const SAMPLE = 'From: Printer <printer@example.com>\nTo: Office <office@example.com>\nSubject: Paper is low\n\nTray 2 needs paper.\n';

/** Runs a mail through the rules exactly as a real one, without storing or sending it. */
export function RuleTest() {
  const listeners = useRows<Listener>('listeners').data ?? [], clients = useRows<Client>('clients').data ?? [];
  const { d, set, error, refuse } = useForm({ listenerId: 0, clientId: 0, ip: '', auth: 'address', mailFrom: 'printer@example.com', to: ['office@example.com'], raw: SAMPLE });
  const test = useMutation({ mutationFn: () => api<{ rows: TestResult[] }>('POST', '/rule-test', d).then((r) => r.rows), onError: refuse });
  const options = (rows: { id: number; name: string }[]) => rows.map((x) => ({ value: String(x.id), label: x.name }));
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('ruleTest.how')}</Text>
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }}>
        <Select label={t('mail.client')} placeholder={t('ruleTest.none')} clearable searchable data={options(clients)} value={d.clientId ? String(d.clientId) : null} onChange={(v) => set({ clientId: Number(v) })} />
        <Select label={t('mail.listener')} placeholder={t('ruleTest.none')} clearable data={options(listeners)} value={d.listenerId ? String(d.listenerId) : null} onChange={(v) => set({ listenerId: Number(v) })} />
        <Select label={t('mail.signIn')} allowDeselect={false} data={['address', 'password', 'certificate'].map((value) => ({ value, label: t(`rules.auth.${value}`) }))} value={d.auth} onChange={(v) => set({ auth: v! })} />
        <TextInput label={t('ruleTest.ip')} placeholder="127.0.0.1" value={d.ip} error={error('ip')} onChange={(e) => set({ ip: e.currentTarget.value })} />
      </SimpleGrid>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <TextInput label={t('mail.sender')} value={d.mailFrom} error={error('mailFrom')} onChange={(e) => set({ mailFrom: e.currentTarget.value })} />
        <TagsField label={t('mail.recipients')} required value={d.to} error={error('to')} onChange={(to) => set({ to })} />
      </SimpleGrid>
      <Textarea {...info(t('ruleTest.raw'), t('ruleTest.rawHint'))} required autosize minRows={6} maxRows={18} spellCheck={false} styles={{ input: { fontFamily: 'var(--mantine-font-family-monospace)' } }} value={d.raw} error={error('raw')} onChange={(e) => set({ raw: e.currentTarget.value })} />
      <div><Button loading={test.isPending} onClick={() => test.mutate()}>{t('ruleTest.run')}</Button></div>
      {test.data?.map((o, i) => (
        <Card key={i} withBorder role="region" aria-label={t('ruleTest.result', { n: i + 1 })}>
          <Stack gap="sm">
            <Stack gap={6}>
              <Line label={t('mail.recipients')}><span style={{ overflowWrap: 'anywhere' }}>{o.to.join(', ')}</span></Line>
              <Line label={t('ruleTest.way')}>{o.state === 'captured' ? t('ruleTest.captured') : o.group ? t('ruleTest.group', { group: o.group, provider: o.provider || '…' }) : o.provider || <Badge variant="light" color="red">{t('ruleTest.nobody')}</Badge>}</Line>
              <Line label={t('mail.route')}>{o.route || t('mail.noRoute')}</Line>
              <Line label={t('mail.sender')}>{o.mailFrom || t('mail.nobody')}</Line>
            </Stack>
            {Object.entries(o.refused).map(([to, why]) => <Alert key={to} color="orange">{t('ruleTest.refused', { to })} {why}</Alert>)}
            <Edits edits={o.edits} notes={o.notes} />
            <Diff changes={o.changes} />
          </Stack>
        </Card>
      ))}
    </Stack>
  );
}
