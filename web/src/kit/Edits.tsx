import { Alert, Stack, Text } from '@mantine/core';
import type { Edit } from '../api/client';
import { t } from '../i18n';

/** What the transform rules did, and what somebody should know about it. */
export function Edits({ edits, notes }: { edits: Edit[] | null; notes: string[] | null }) {
  return (
    <Stack gap="xs">
      {(notes ?? []).map((n) => <Alert key={n} color={n === 'no_provider' ? 'red' : 'orange'}>{t(`notes.${n}`)}</Alert>)}
      {(edits ?? []).map((e, i) => (
        <div key={i} style={{ overflowWrap: 'anywhere' }}>
          <Text size="sm">{t('edits.by', { kind: [t(`transforms.kinds.${e.kind}`), e.kind.startsWith('header_') ? e.header : ''].filter(Boolean).join(' '), rule: e.rule })}</Text>
          {e.same && <Text size="xs" c="dimmed">{t('edits.same')}</Text>}
          {e.before && <Text size="xs" c="dimmed">{t('edits.before', { text: short(e.before) })}</Text>}
          {e.after && <Text size="xs" c="dimmed">{t('edits.after', { text: short(e.after) })}</Text>}
        </div>
      ))}
    </Stack>
  );
}
const short = (s: string) => (s.length > 300 ? `${s.slice(0, 300)}…` : s);
