import { Badge, Button, Group, Kbd, Modal, NavLink, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useDebouncedValue, useHotkeys } from '@mantine/hooks';
import { IconAdjustments, IconArrowLeft, IconFile, IconHelpCircle, IconLayoutSidebar, IconPlus } from '@tabler/icons-react';
import { useQueries, useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useRef, useState, type ComponentType } from 'react';
import { api, useCan } from '../api/client';
import { searchIndex } from '../help/docs';
import { useHelp } from '../help/help';
import { useEditor } from '../kit/EditorStack';
import { useEscape } from '../help/escape';
import { known, t } from '../i18n';
import { kinds, type Kind } from './kinds';
import { shown, tabsFor, tree } from './tree';

interface Hit { id: string; label: string; /** Where it is: Settings › Personal. */ path?: string; /** Also searched, not shown. */ words?: string; icon: ComponentType<{ size?: number }>; go: () => void; /** The palette stays open for a second question. */ stays?: boolean }
interface Item { id: number; name?: string; address?: string }
/** Without accents and capitals, so that "tache" finds "Tâche". */
const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
/** 0: starts with it, 1: a word does, 2: in the name, 3: in its place or explanation, 9: not at all. */
function rank(h: Hit, words: string[]) {
  const name = fold(h.label), rest = fold(`${h.label} ${h.path ?? ''} ${h.words ?? ''}`);
  if (!words.every((w) => rest.includes(w))) return 9;
  if (!words.every((w) => name.includes(w))) return 3;
  return name.startsWith(words[0]) ? 0 : name.split(/\s/).some((n) => n.startsWith(words[0])) ? 1 : 2;
}

/** Ctrl+K: every page, tab, option, item and help article, and what can be made. Only what the person may open. */
export function Palette({ opened, setOpened }: { opened: boolean; setOpened: (v: boolean) => void }) {
  useHotkeys([['mod+K', () => setOpened(true)]], [], true);
  return opened && <Box onLeave={() => setOpened(false)} />;
}

function Box({ onLeave }: { onLeave: () => void }) {
  const nav = useNavigate(), editor = useEditor(), help = useHelp(), can = useCan();
  const mine = kinds.filter((k) => can(k.perm));
  const lists = useQueries({ queries: mine.map((k) => ({ queryKey: [k.rows], queryFn: () => api<{ rows: Item[] }>('GET', `/${k.rows}`).then((r) => r.rows) })) });
  const items = (k: Kind) => (lists[mine.indexOf(k)].data ?? []).map((x) => ({ id: String(x.id), name: x.name ?? x.address ?? '' }));
  const [q, setQ] = useState(''), [at, setAt] = useState(0);
  /** An option of a kind was chosen: now the question is of which item. */
  const [of, setOf] = useState<{ kind: Kind; opt: string } | null>(null);
  useEscape(true, onLeave);
  const text = q.trim(), [late] = useDebouncedValue(text, 150);
  const articles = useQuery({ queryKey: ['help-search', late], enabled: late.length > 1, queryFn: async () => (await searchIndex()).find(late) }).data;
  const row = useRef<HTMLAnchorElement>(null);
  useEffect(() => row.current?.scrollIntoView({ block: 'nearest' }), [at]);

  const why = (id: string) => (known(`${id}Hint`) ? t(`${id}Hint`) : '');
  const all: Hit[] = [];
  if (of) {
    for (const x of items(of.kind)) all.push({ id: x.id, label: x.name, icon: IconFile, go: () => editor.open(of.kind.id, x.id, undefined, of.opt) });
  } else {
    for (const p of tree.flatMap((g) => g.pages).filter((x) => shown(x, can))) {
      const page = t(p.label);
      all.push({ id: p.id, label: page, icon: p.icon, go: () => void nav({ to: '/$page', params: { page: p.id } }) });
      for (const b of tabsFor(p, can)) {
        const to = { to: '/$page/$tab', params: { page: p.id, tab: b.id } } as const;
        all.push({ id: `${p.id}/${b.id}`, label: t(b.label), path: page, icon: IconLayoutSidebar, go: () => void nav(to) });
        for (const o of b.options ?? []) all.push({ id: `${p.id}/${b.id}#${o}`, label: t(o), path: `${page} › ${t(b.label)}`, words: why(o), icon: IconAdjustments, go: () => void nav({ ...to, hash: o }) });
      }
    }
    for (const k of mine) {
      const many = t(k.label);
      all.push({ id: `new:${k.id}`, label: t(k.add), icon: IconPlus, go: () => editor.open(k.id, null) });
      if (!k.closed) for (const x of items(k)) all.push({ id: `${k.id}:${x.id}`, label: x.name, path: many, icon: IconFile, go: () => editor.open(k.id, x.id) });
      for (const o of k.options) {
        const hit = { id: `${k.id}#${o}`, label: t(o), words: why(o), icon: IconAdjustments };
        // What can't be opened later has its fields only while it is made.
        if (k.closed) all.push({ ...hit, path: t(k.add), go: () => editor.open(k.id, null, undefined, o) });
        else all.push({ ...hit, path: t('search.inEach', { what: many }), stays: true, go: () => { setOf({ kind: k, opt: o }); setQ(''); setAt(0); } });
      }
    }
  }
  const words = fold(text).split(/\s+/).filter(Boolean);
  // With nothing typed: the pages and what can be made. In the second question: all items.
  const hits = words.length === 0 ? all.filter((h) => of || !/[:#/]/.test(h.id) || h.id.startsWith('new:'))
    : all.map((h) => ({ h, r: rank(h, words) })).filter((x) => x.r < 9).sort((a, b) => a.r - b.r).map((x) => x.h).slice(0, 30);
  if (!of && words.length) for (const s of articles?.slice(0, 6) ?? []) hits.push({ id: `help:${s.id}`, label: s.heading, path: s.heading === s.title ? t('common.help') : `${t('common.help')} › ${s.title}`, icon: IconHelpCircle, go: () => help.show(s.id) });

  
  const go = (h?: Hit) => { if (!h) return; if (!h.stays) onLeave(); h.go(); };
  const keys = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') setAt((n) => Math.min(n + 1, hits.length - 1));
    else if (e.key === 'ArrowUp') setAt((n) => Math.max(n - 1, 0));
    else if (e.key === 'Enter') go(hits[at]);
    else if (e.key === 'Backspace' && !q && of) setOf(null);
    else return;
    e.preventDefault();
  };
  return (
    <Modal opened onClose={onLeave} closeOnEscape={false} withCloseButton={false} padding="xs" size="lg" yOffset="10vh" zIndex={500} aria-label={t('search.open')}>
      <Stack gap="xs">
        {of && <Group gap="xs"><Button size="compact-sm" variant="subtle" leftSection={<IconArrowLeft size={14} />} onClick={() => setOf(null)}>{t('common.back')}</Button><Badge variant="light" tt="none">{t(of.opt)}</Badge><Text size="sm">{t('search.which')}</Text></Group>}
        <TextInput data-autofocus role="combobox" aria-expanded aria-controls="palette" aria-activedescendant={hits[at] && `hit-${at}`} aria-label={t('search.open')} placeholder={of ? t('search.item') : t('search.placeholder')} value={q} onChange={(e) => { setQ(e.currentTarget.value); setAt(0); }} onKeyDown={keys} rightSectionWidth={60} rightSection={<Kbd size="xs">Enter</Kbd>} />
        <ScrollArea.Autosize mah="50vh" type="auto">
          <div role="listbox" id="palette" aria-label={t('search.open')}>
            {hits.map((h, i) => <NavLink key={h.id} ref={i === at ? row : undefined} id={`hit-${i}`} role="option" aria-selected={i === at} tabIndex={-1} active={i === at} label={h.label} description={h.path} leftSection={<h.icon size={18} />} onClick={() => go(h)} />)}
          </div>
          {hits.length === 0 && <Text size="sm" c="dimmed" p="sm">{t('search.none')}</Text>}
        </ScrollArea.Autosize>
      </Stack>
    </Modal>
  );
}
