import { ActionIcon, Badge, Button, Group, Input, Menu, Popover, Select, Stack, Text, TextInput, UnstyledButton, type SelectProps } from '@mantine/core';
import { IconChevronDown, IconPencil, IconPlus, IconX } from '@tabler/icons-react';
import { useState, type ReactNode } from 'react';
import { useCan } from '../api/client';
import { locale, t } from '../i18n';
import { useEditor } from './EditorStack';
import { Sortable } from './Sortable';

interface Item { id: number; name: string }
const byName = (a: Item, b: Item) => a.name.localeCompare(b.name, locale(), { numeric: true });
/** What somebody needs to open these from an editor, or to make one. */
const NEEDS: Record<string, string> = { provider: 'admin', group: 'admin', listener: 'admin', certificate: 'admin', client: 'clients', route: 'rules' };
const useMay = (kind: string) => useCan()(NEEDS[kind] ?? 'admin');

/** One linked item: choose it, open it, or make a new one that is chosen after its Save. Without `required` it can be empty. */
export function PickLink({ kind, options, value, onChange, noNew, required, ...rest }: { kind: string; options: Item[]; value: number | null; onChange: (id: number | null) => void; noNew?: boolean } & Pick<SelectProps, 'label' | 'error' | 'placeholder' | 'aria-label' | 'required'>) {
  const editor = useEditor(), may = useMay(kind);
  return (
    <Group gap="xs" align="flex-end" wrap="nowrap">
      <Select {...rest} required={required} searchable clearable={!required} style={{ flex: 1, minWidth: 0 }} data={[...options].sort(byName).map((o) => ({ value: String(o.id), label: o.name }))} value={value ? String(value) : null} onChange={(v) => onChange(Number(v) || null)} />
      {may && !!value && <ActionIcon variant="default" size={36} aria-label={t('links.open', { name: options.find((o) => o.id === value)?.name ?? '…' })} onClick={() => editor.open(kind, String(value))}><IconPencil size={16} /></ActionIcon>}
      {may && !noNew && <Button variant="light" px="sm" style={{ flexShrink: 0 }} leftSection={<IconPlus size={14} />} onClick={() => editor.open(kind, null, (id) => onChange(Number(id)))}>{t('links.new')}</Button>}
    </Group>
  );
}

/** Several linked items in an order that counts. */
export function LinkList({ kind, label, add, empty, options, value, error, onChange }: { kind: string; label: ReactNode; add: string; empty: string; options: (Item & { mark?: string })[]; value: number[]; error?: string; onChange: (ids: number[]) => void }) {
  const editor = useEditor(), may = useMay(kind);
  const [find, setFind] = useState('');
  const free = options.filter((o) => !value.includes(o.id)).sort(byName);
  const items = value.map((id) => {
    const o: Item & { mark?: string } = options.find((x) => x.id === id) ?? { id, name: '…' };
    const text = <Text size="sm" truncate>{o.name}</Text>;
    return {
      id, name: o.name,
      content: <Group gap="xs" wrap="nowrap">{may ? <UnstyledButton style={{ flex: 1, minWidth: 0 }} aria-label={t('links.open', { name: o.name })} onClick={() => editor.open(kind, String(id))}>{text}</UnstyledButton> : text}{o.mark && <Badge variant="light" color="gray" tt="none">{o.mark}</Badge>}</Group>,
      buttons: <ActionIcon variant="subtle" color="red" aria-label={t('order.remove', { name: o.name })} onClick={() => onChange(value.filter((x) => x !== id))}><IconX size={16} /></ActionIcon>,
    };
  });
  return (
    <Input.Wrapper label={label} labelElement="div" error={error}>
      <Sortable items={items} onOrder={onChange} />
      {value.length === 0 && <Text size="sm" c="dimmed" mb="xs">{empty}</Text>}
      <Menu position="bottom-start" withinPortal onClose={() => setFind('')}>
        <Menu.Target><Button variant="default" size="compact-sm" mb={4} disabled={!free.length && !may} leftSection={<IconPlus size={14} />} rightSection={<IconChevronDown size={14} />}>{add}</Button></Menu.Target>
        <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>
          {free.length > 8 && <TextInput size="xs" m={4} placeholder={t('links.find')} aria-label={t('links.find')} value={find} onChange={(e) => setFind(e.currentTarget.value)} />}
          {free.filter((o) => o.name.toLowerCase().includes(find.trim().toLowerCase())).map((o) => <Menu.Item key={o.id} onClick={() => onChange([...value, o.id])}>{o.name}</Menu.Item>)}
          {may && <>{free.length > 0 && <Menu.Divider />}<Menu.Item leftSection={<IconPlus size={14} />} onClick={() => editor.open(kind, null, (id) => onChange([...value, Number(id)]))}>{t('links.createNew')}</Menu.Item></>}
        </Menu.Dropdown>
      </Menu>
    </Input.Wrapper>
  );
}

/** Something that links to an item. `group` says what it is, such as "Routing rules". */
export interface Use extends Item { kind: string; group: string }
/** How many items use this one. A click lists them, and each opens. */
export function UsedBy({ uses }: { uses: Use[] }) {
  const editor = useEditor();
  const [open, setOpen] = useState(false);
  if (!uses.length) return <Text size="sm" c="dimmed" span>0</Text>;
  return (
    <Popover opened={open} onChange={setOpen} position="bottom-start" withArrow shadow="md" withinPortal>
      <Popover.Target><Badge component="button" type="button" variant="light" style={{ cursor: 'pointer' }} aria-label={t('links.usedByCount', { count: uses.length })} onClick={(e) => { e.stopPropagation(); setOpen((x) => !x); }}>{uses.length}</Badge></Popover.Target>
      <Popover.Dropdown p="xs" onClick={(e) => e.stopPropagation()}>
        <Stack gap="xs">
          {[...new Set(uses.map((u) => u.group))].map((g) => (
            <Stack key={g} gap={2}>
              <Text size="xs" c="dimmed">{g}</Text>
              {uses.filter((u) => u.group === g).map((u) => <Button key={u.id} size="compact-sm" variant="subtle" justify="flex-start" onClick={() => { setOpen(false); editor.open(u.kind, String(u.id)); }}>{u.name}</Button>)}
            </Stack>
          ))}
        </Stack>
      </Popover.Dropdown>
    </Popover>
  );
}
