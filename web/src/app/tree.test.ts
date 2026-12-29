import { expect, it } from 'vitest';
import { known } from '../i18n';
import { editorKinds } from '../kit/EditorStack';
import { kinds } from './kinds';
import { tree } from './tree';

const code = Object.values(import.meta.glob('../pages/**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>).join('\n');
const inCode = [...new Set([...code.matchAll(/<Option id="([\w.-]+)"/g)].map((m) => m[1]))].sort();
const onMap = [...new Set([...tree.flatMap((g) => g.pages).flatMap((p) => p.tabs ?? []), ...kinds].flatMap((x) => x.options ?? []))].sort();

it('maps every option that is on a page or in an editor, and no other', () => expect(onMap).toEqual(inCode));
it('names every option by a text', () => expect(onMap.filter((id) => !known(id))).toEqual([]));
// Mail is found on its own page, and a test email is part of a provider.
it('maps every kind that has an editor', () => expect([...kinds.map((k) => k.id), 'mail', 'test-mail'].sort()).toEqual(editorKinds().sort()));
