import { Alert, Badge, Button, Group, Stack } from '@mantine/core';
import { IconPlus } from '@tabler/icons-react';
import { useRows } from '../api/client';
import { known, t } from '../i18n';
import { exact, when } from '../lib/format';
import { DataTable, type Column, type RowAction } from './DataTable';
import { useEditor } from './EditorStack';
import { UsedBy, type Use } from './Links';
import { useRemove } from './useRemove';

interface Props<T> {
  /** Names the address of the API and the texts: `providers` has providers.new, .empty, .deleteTitle and .deleteText. */
  kind: string; editor: string; columns: Column<T>[];
  /** Only these rows, with their own text for none and without a button for a new one. */
  only?: { keep: (row: T) => boolean; empty?: string; noNew?: boolean };
  /** Items that can only be made and deleted don't open. */
  opens?: boolean; actions?: RowAction<T>[]; bulk?: { label: string; onClick: (rows: T[]) => void }[];
  /** How the question before deleting calls an item that has no name. */
  nameOf?: (row: T) => string;
  /** What links to an item: a column, and part of the question before deleting. */
  usesOf?: (id: number) => Use[];
}

/** The list page of a kind of item: new, open, and delete with a question. */
export function ItemList<T extends { id: number }>({ kind, editor: name, columns, only, opens = true, actions = [], bulk, nameOf = (r) => (r as { name?: string }).name ?? '', usesOf }: Props<T>) {
  const { data, error } = useRows<T>(kind);
  const editor = useEditor(), remove = useRemove(kind, usesOf);
  if (error && !data) return <Alert color="red">{error.message}</Alert>;
  const drop = (rows: T[]) => void remove(rows.map((r) => ({ id: r.id, name: nameOf(r) })));
  const used: Column<T>[] = usesOf ? [{ key: 'used', title: t('links.usedBy'), card: 'line', value: (r) => usesOf(r.id).length, render: (r) => <UsedBy uses={usesOf(r.id)} /> }] : [];
  const empty = only?.empty ?? `${kind}.empty`;
  return (
    <Stack>
      {!only?.noNew && <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open(name, null)}>{t(`${kind}.new`)}</Button></Group>}
      <DataTable<T> rows={only ? (data ?? []).filter(only.keep) : data ?? []} loading={!data} empty={known(empty) ? t(empty) : undefined} id={(r) => String(r.id)} columns={[...columns, ...used]}
        onOpen={opens ? (r) => editor.open(name, String(r.id)) : undefined} bulk={bulk} onBulkDelete={drop}
        actions={[...actions, { label: t('common.delete'), color: 'red', onClick: (r) => drop([r]) }]} />
    </Stack>
  );
}

/** Columns that most lists have. */
export const nameColumn = <T extends { name: string }>(): Column<T> => ({ key: 'name', title: t('common.name'), card: 'title', filter: 'text', value: (r) => r.name });
/** A name with a small mark behind it, such as "Default". */
export const markedNameColumn = <T extends { name: string }>(marked: (r: T) => boolean, mark: string): Column<T> => ({ ...nameColumn<T>(), render: (r) => <Group gap="xs" wrap="nowrap">{r.name}{marked(r) && <Badge variant="light" color="gray" size="sm" tt="none">{mark}</Badge>}</Group> });
export const onOffColumn = <T extends { enabled: boolean }>(): Column<T> => ({ key: 'status', title: t('common.status'), card: 'badge', value: (r) => t(r.enabled ? 'common.on' : 'common.off'), render: (r) => <Badge variant="light" color={r.enabled ? 'green' : 'gray'}>{t(r.enabled ? 'common.on' : 'common.off')}</Badge> });
export const Moment = ({ at }: { at: number | null }) => (at ? <span title={exact(at)}>{when(at)}</span> : t('common.never'));
export const updatedColumn = <T extends { updatedAt: number }>(): Column<T> => ({ key: 'updated', title: t('common.updated'), value: (r) => r.updatedAt, render: (r) => <Moment at={r.updatedAt} /> });
