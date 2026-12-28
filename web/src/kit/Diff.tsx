import { Box, SegmentedControl, Stack, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { useState, type CSSProperties } from 'react';
import type { Change } from '../api/client';
import { t } from '../i18n';

const cell = (op: string): CSSProperties => ({
  whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', padding: '0 8px', minHeight: '1.55em',
  background: op === '-' ? 'var(--mantine-color-red-light)' : op === '+' ? 'var(--mantine-color-green-light)' : undefined,
});
const Skipped = ({ n }: { n: number }) => <Text size="xs" c="dimmed" ta="center" py={4} style={{ gridColumn: '1 / -1' }}>{t('diff.skipped', { count: n })}</Text>;
/** A word for screen readers and a sign for everybody, so that the colour isn't the only mark. */
const Mark = ({ op }: { op: string }) => (op ? <span aria-label={t(op === '-' ? 'diff.removed' : 'diff.added')}>{op} </span> : <span aria-hidden>{'  '}</span>);

/** What changed between two texts: side by side, or below each other on a small screen. */
export function Diff({ changes }: { changes: Change[] }) {
  const small = useMediaQuery('(max-width: 62em)', undefined, { getInitialValueInEffect: false });
  const [way, setWay] = useState<'side' | 'one'>('side');
  if (!changes.some((c) => c.op)) return <Text size="sm" c="dimmed">{t('diff.same')}</Text>;
  const side = way === 'side' && !small;
  const rows: { left?: string; right?: string; op: boolean; skipped?: number }[] = [];
  if (side) {
    for (let i = 0; i < changes.length; i++) {
      const c = changes[i];
      if (c.skipped) rows.push({ op: false, skipped: c.skipped });
      if (!c.op) c.lines.forEach((x) => rows.push({ left: x, right: x, op: false }));
      else {
        const next = changes[i + 1], left = c.op === '-' ? c.lines : [], right = c.op === '+' ? c.lines : next?.op === '+' ? (i++, next.lines) : [];
        for (let k = 0; k < Math.max(left.length, right.length); k++) rows.push({ left: left[k], right: right[k], op: true });
      }
    }
  }
  return (
    <Stack gap="xs">
      {!small && <div><SegmentedControl size="xs" aria-label={t('diff.view')} data={(['side', 'one'] as const).map((value) => ({ value, label: t(`diff.${value}`) }))} value={way} onChange={(v) => setWay(v as 'side')} /></div>}
      <Box ff="monospace" fz="xs" style={{ border: '1px solid var(--mantine-color-default-border)', borderRadius: 'var(--mantine-radius-sm)', display: 'grid', gridTemplateColumns: side ? 'minmax(0, 1fr) minmax(0, 1fr)' : 'minmax(0, 1fr)', padding: '4px 0' }}>
        {side ? rows.map((r, i) => (r.skipped ? <Skipped key={i} n={r.skipped} /> : [
          <div key={`${i}l`} style={cell(r.op && r.left !== undefined ? '-' : '')}>{r.left !== undefined && <><Mark op={r.op ? '-' : ''} />{r.left}</>}</div>,
          <div key={`${i}r`} style={cell(r.op && r.right !== undefined ? '+' : '')}>{r.right !== undefined && <><Mark op={r.op ? '+' : ''} />{r.right}</>}</div>,
        ])) : changes.flatMap((c, i) => [
          ...(c.skipped ? [<Skipped key={i} n={c.skipped} />] : []),
          ...c.lines.map((x, k) => <div key={`${i}-${k}`} style={cell(c.op)}><Mark op={c.op} />{x}</div>),
        ])}
      </Box>
    </Stack>
  );
}
