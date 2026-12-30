# Components

Look here before writing one, and open a source file only to change it. A test fails if something in `src/kit` is missing here. One line each: what it is for, then how it is used.

CMDsmtp's data comes from the server, so some parts differ from the guide's starter code: `useForm` does the work of `useDraft`, and ids are numbers.

| Need | Use |
| --- | --- |
| The list page of a kind of item | `ItemList` `<ItemList<Provider> kind="providers" editor="provider" columns only? actions? bulk? opens? />`: new, open, delete with a question; texts are `providers.new`, `.empty`, `.deleteTitle`, `.deleteText` |
| Columns that most lists have | `nameColumn`, `markedNameColumn`, `onOffColumn`, `updatedColumn`; all are functions |
| A moment: "3 minutes ago", with the exact time on pointing | `Moment` `<Moment at={ms} />`; "Never" without one |
| The editor of a kind of item | `registerItem` `registerItem<Provider>('provider', 'providers', ProviderForm)`; the form gets `ItemProps<Provider>` with `row`, and saves with `saveItem` from `api/client.ts` |
| Any other table of things that all fit on one page | `DataTable` `<DataTable rows id columns onOpen actions onBulkDelete />`. A column: `key, title, value, render?, filter?: 'text' \| 'select', card?: 'title' \| 'badge' \| 'line'` |
| Table that grows without end | `ReportTable` with `useReportState`; the server filters, sorts and pages |
| Form state, saving, and what the server refused | `useForm` `const { d, set, error, save, dirty } = useForm(start)`; `failed` shows an error that belongs to no field |
| Question, then delete | `useRemove` `const remove = useRemove('providers')` |
| Editor window with header, path, Save | `EditorWindow` `<EditorWindow title dirty saving onSave footer?>`; without `onSave` it only shows something |
| Make an editor known to all others | `registerEditor` `registerEditor('client', ClientEditor)`; `WIDE` as third argument for large windows |
| Open an editor from anywhere | `useEditor` `useEditor().open('client', id)`; `null` as id makes a new one, `replace` shows another item in the same window |
| Holds the open editors (once, in the shell) | `EditorStack` |
| The names of all editors, for tests | `editorKinds` |
| **?** that slides out an article | `HelpLink` in `src/help`; pages and editors have it by themselves, from `src/help/topics.ts` |
| Marks a setting or field on the map, so that Ctrl+K leads to it | `Option` `<Option id="providers.host">…</Option>`; the id is the key of the label, and is listed in `src/app/tree.tsx` or `src/app/kinds.ts` (a test checks). `WantedOption` tells an editor which one was looked for |
| Rows whose order matters | `Sortable` `<Sortable items onOrder />` |
| One linked item | `PickLink` `<PickLink kind="provider" label options value onChange required? noNew? />`: choose, open, make a new one. The buttons are only there for people who may use them |
| Several linked items in order | `LinkList` `<LinkList kind="provider" label add empty options value onChange />` |
| What links to an item | `usesOf` on `ItemList`, from `app/uses.ts`; the badge alone is `UsedBy` |
| Several typed words: addresses, networks, names | `TagsField` `<TagsField label value onChange />` |
| Question before deleting or losing something | `useConfirm` `if (await confirm({ title, body, list?, confirmLabel, danger?, typed? }))`; `ConfirmProvider` once, around the app |
| (i) on a field | `info` `<TextInput {...info(label, text, article?)} />`, with a link to an article only where there is more to say; `Info` alone for other labels |
| Input that is checked on leaving it | `CheckedInput` `<CheckedInput rule value onChange />` |
| Name with its colour dot | `Named`; the dot alone: `ColorDot` |
| Share of a whole | `Bar` `<Bar parts={[{ value, color }]} full label />` |
| Label left, value right, in a card | `Line` `<Line label={t('…')}>value</Line>` |
| What changed between two texts | `Diff` `<Diff changes />` |
| The text of a mail as in a mail program | `Formatted` `<Formatted c={view} />`; the server makes the `MailView` |
| What the transform rules did | `Edits` `<Edits edits notes />` |
| Logo and name | `Brand` |

**Straight from Mantine:** buttons, text fields, `Select`, `Switch`, `Checkbox`, `SegmentedControl`, `Card`, `Fieldset`, `Stack`, `Group`, `SimpleGrid`, `Alert`, `Badge`, `Tabs`, `Menu`. **Not in pages:** `Modal`, `Drawer`, `Table`, `MultiSelect`, `TagsInput`; ESLint refuses them there.
