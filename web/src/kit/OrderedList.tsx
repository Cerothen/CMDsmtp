import { ActionIcon, Button, Group, Input, Menu, Text } from '@mantine/core';
import { IconChevronDown, IconPlus, IconX } from '@tabler/icons-react';
import type { ReactNode } from 'react';
import { t } from '../i18n';
import { Sortable } from './Sortable';

interface Item { id: number; name: string; mark?: ReactNode }

/** Chosen things whose order matters. */
export function OrderedList({ label, hint, add, empty, options, value, error, onChange }: { label: string; hint?: string; add: string; empty: string; options: Item[]; value: number[]; error?: string; onChange: (ids: number[]) => void }) {
  const free = options.filter((o) => !value.includes(o.id));
  const items = value.map((id) => {
    const o: Item = options.find((x) => x.id === id) ?? { id, name: '…' };
    return {
      id, name: o.name,
      content: <Group gap="xs" wrap="nowrap"><Text size="sm" truncate style={{ flex: 1, minWidth: 0 }}>{o.name}</Text>{o.mark}</Group>,
      buttons: <ActionIcon variant="subtle" color="red" aria-label={t('order.remove', { name: o.name })} onClick={() => onChange(value.filter((x) => x !== id))}><IconX size={16} /></ActionIcon>,
    };
  });
  return (
    <Input.Wrapper label={label} labelElement="div" description={hint} error={error}>
      <Sortable items={items} onOrder={onChange} />
      {value.length === 0 && <Text size="sm" c="dimmed" mb="xs">{empty}</Text>}
      <Menu position="bottom-start" withinPortal>
        <Menu.Target><Button variant="default" size="compact-sm" mb={4} disabled={!free.length} leftSection={<IconPlus size={14} />} rightSection={<IconChevronDown size={14} />}>{add}</Button></Menu.Target>
        <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>{free.map((o) => <Menu.Item key={o.id} onClick={() => onChange([...value, o.id])}>{o.name}</Menu.Item>)}</Menu.Dropdown>
      </Menu>
    </Input.Wrapper>
  );
}
