import { closestCenter, DndContext, KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors } from '@dnd-kit/core';
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { ActionIcon, Badge, Button, Group, Input, Menu, Paper, Text } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconChevronDown, IconGripVertical, IconPlus, IconX } from '@tabler/icons-react';
import type { ReactNode } from 'react';
import { t } from '../i18n';

interface Item { id: number; name: string; mark?: ReactNode }

/** Chosen things whose order matters: drag them by mouse, touch or keyboard, or use the arrows. */
export function OrderedList({ label, hint, add, empty, options, value, error, onChange }: { label: string; hint?: string; add: string; empty: string; options: Item[]; value: number[]; error?: string; onChange: (ids: number[]) => void }) {
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const free = options.filter((o) => !value.includes(o.id));
  const move = (from: number, to: number) => onChange(arrayMove(value, from, to));
  return (
    <Input.Wrapper label={label} labelElement="div" description={hint} error={error}>
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={(e) => { if (e.over && e.over.id !== e.active.id) move(value.indexOf(Number(e.active.id)), value.indexOf(Number(e.over.id))); }}>
        <SortableContext items={value} strategy={verticalListSortingStrategy}>
          {value.map((id, i) => <Row key={id} item={options.find((o) => o.id === id) ?? { id, name: '…' }} index={i} last={i === value.length - 1} onMove={(to) => move(i, to)} onRemove={() => onChange(value.filter((x) => x !== id))} />)}
        </SortableContext>
      </DndContext>
      {value.length === 0 && <Text size="sm" c="dimmed" mb="xs">{empty}</Text>}
      <Menu position="bottom-start" withinPortal>
        <Menu.Target><Button variant="default" size="compact-sm" mb={4} disabled={!free.length} leftSection={<IconPlus size={14} />} rightSection={<IconChevronDown size={14} />}>{add}</Button></Menu.Target>
        <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>{free.map((o) => <Menu.Item key={o.id} onClick={() => onChange([...value, o.id])}>{o.name}</Menu.Item>)}</Menu.Dropdown>
      </Menu>
    </Input.Wrapper>
  );
}

function Row({ item, index, last, onMove, onRemove }: { item: Item; index: number; last: boolean; onMove: (to: number) => void; onRemove: () => void }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: item.id });
  const name = item.name;
  return (
    <Paper ref={setNodeRef} withBorder p="xs" mb={6} style={{ transform: CSS.Transform.toString(transform), transition, opacity: isDragging ? 0.6 : 1 }}>
      <Group wrap="nowrap" gap="xs">
        <ActionIcon variant="subtle" color="gray" style={{ touchAction: 'none', cursor: 'grab' }} {...attributes} {...listeners} aria-label={t('order.drag', { name })}><IconGripVertical size={16} /></ActionIcon>
        <Badge variant="light" circle>{index + 1}</Badge>
        <Text size="sm" truncate style={{ flex: 1, minWidth: 0 }}>{name}</Text>
        {item.mark}
        <Group gap={4} wrap="nowrap">
          <ActionIcon variant="subtle" aria-label={t('order.up', { name })} disabled={index === 0} onClick={() => onMove(index - 1)}><IconArrowUp size={16} /></ActionIcon>
          <ActionIcon variant="subtle" aria-label={t('order.down', { name })} disabled={last} onClick={() => onMove(index + 1)}><IconArrowDown size={16} /></ActionIcon>
          <ActionIcon variant="subtle" color="red" aria-label={t('order.remove', { name })} onClick={onRemove}><IconX size={16} /></ActionIcon>
        </Group>
      </Group>
    </Paper>
  );
}
