import { Alert, Center, Loader } from '@mantine/core';
import type { ComponentType } from 'react';
import { useRows } from '../api/client';
import { t } from '../i18n';
import { EditorWindow, registerEditor, type EditorProps } from './EditorStack';

export type ItemProps<T> = EditorProps & { /** Nothing for a new item. */ row?: T };

/** Registers the editor of a kind of item, and hands it the item once that has arrived. */
export function registerItem<T extends { id: number }>(name: string, kind: string, Form: ComponentType<ItemProps<T>>, width?: number) {
  registerEditor(name, function Item(p) {
    const { data, isFetching, error } = useRows<T>(kind);
    const row = data?.find((x) => String(x.id) === p.id);
    if (!p.id || row) return <Form {...p} row={row} />;
    return <EditorWindow title="" dirty={false}>{isFetching ? <Center py="md"><Loader size="sm" /></Center> : <Alert color="red">{error?.message ?? t('error.code.not_found')}</Alert>}</EditorWindow>;
  }, width);
}
