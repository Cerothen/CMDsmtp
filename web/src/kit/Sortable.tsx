import { closestCenter, DndContext, KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors } from '@dnd-kit/core';
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { ActionIcon, Badge, Group, Paper } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconGripVertical } from '@tabler/icons-react';
import type { ReactNode } from 'react';
import { t } from '../i18n';

export interface SortableItem { id: number; name: string; /** What stands between the number and the arrows. */ content: ReactNode; /** Buttons after the arrows. */ buttons?: ReactNode }

/** Rows whose order matters: drag them by mouse, touch or keyboard, or use the arrows. */
export function Sortable({ items, onOrder }: { items: SortableItem[]; onOrder: (ids: number[]) => void }) {
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const ids = items.map((x) => x.id);
  const move = (from: number, to: number) => onOrder(arrayMove(ids, from, to));
  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={(e) => { if (e.over && e.over.id !== e.active.id) move(ids.indexOf(Number(e.active.id)), ids.indexOf(Number(e.over.id))); }}>
      <SortableContext items={ids} strategy={verticalListSortingStrategy}>
        {items.map((x, i) => <Row key={x.id} item={x} index={i} last={i === items.length - 1} onMove={(to) => move(i, to)} />)}
      </SortableContext>
    </DndContext>
  );
}

function Row({ item, index, last, onMove }: { item: SortableItem; index: number; last: boolean; onMove: (to: number) => void }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: item.id });
  const name = item.name;
  return (
    <Paper ref={setNodeRef} withBorder p="xs" mb={6} style={{ transform: CSS.Transform.toString(transform), transition, opacity: isDragging ? 0.6 : 1 }}>
      <Group wrap="nowrap" gap="xs">
        <ActionIcon variant="subtle" color="gray" style={{ touchAction: 'none', cursor: 'grab' }} {...attributes} {...listeners} aria-label={t('order.drag', { name })}><IconGripVertical size={16} /></ActionIcon>
        <Badge variant="light" circle>{index + 1}</Badge>
        <div style={{ flex: 1, minWidth: 0 }}>{item.content}</div>
        <Group gap={4} wrap="nowrap">
          <ActionIcon variant="subtle" aria-label={t('order.up', { name })} disabled={index === 0} onClick={() => onMove(index - 1)}><IconArrowUp size={16} /></ActionIcon>
          <ActionIcon variant="subtle" aria-label={t('order.down', { name })} disabled={last} onClick={() => onMove(index + 1)}><IconArrowDown size={16} /></ActionIcon>
          {item.buttons}
        </Group>
      </Group>
    </Paper>
  );
}
