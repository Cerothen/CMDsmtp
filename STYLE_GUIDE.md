# UI style guide

The look, components and general behaviour of the Themis web app, written so another project can use them. It covers the shell, lists, editors, forms, feedback and wording. It says nothing about what the app is for: replace the examples (`project`, `task`) with your own things.

**How to use it.** Put this file in the new repository and add one line to its `CLAUDE.md` or `README`: *"Read STYLE_GUIDE.md before any UI work. Use its tokens, components and rules; don't invent new ones."* Start with the code in [section 12](#12-starter-code), then build pages from the [recipes](#11-recipes).

**Contents:** [1 Character](#1-character) · [2 Stack](#2-stack) · [3 Colour](#3-colour) · [4 Type, space, shape](#4-type-space-and-shape) · [5 App shell](#5-app-shell-and-navigation) · [6 Buttons and badges](#6-buttons-badges-and-icons) · [7 Lists](#7-lists) · [8 Editors and forms](#8-editors-and-forms) · [9 Feedback](#9-feedback) · [10 Behaviour and wording](#10-behaviour-and-wording) · [11 Recipes](#11-recipes) · [12 Starter code](#12-starter-code) · [13 Checklist](#13-checklist)

---

## 1. Character

Warm, calm and plain. Cream pages, white-ish cards, one deep teal, very little decoration. It should feel like a well-kept household tool, not a corporate dashboard.

Five ideas carry it:

1. **Everything is a list and an editor.** Each kind of thing has one list and one editor that opens over the page. Learn one and you know them all.
2. **You never lose your place.** Editors, help and search open on top of what you were doing. Whatever an item links to can be opened or created from inside its editor.
3. **The app explains itself.** Fields that need it have an (i), each page has Help, unavailable things say why.
4. **Nothing is lost by accident.** Unsaved changes, deletes and the browser's back button all ask first.
5. **Phone first, same functions.** Tables turn into cards and editors fill the screen. No feature is missing on a phone.

## 2. Stack

| Job | Library |
| --- | --- |
| Build, language | Vite, TypeScript (strict), React 19 |
| Components | Mantine 9 (`@mantine/core`, `hooks`, `notifications`) |
| Tables | `mantine-datatable` 9 |
| Icons | `@tabler/icons-react`, outline style only |
| Server data | `@tanstack/react-query` |
| Routing | `@tanstack/react-router` |
| Drag to reorder | `@dnd-kit/core`, `sortable`, `utilities` |
| Heading font | Outfit SemiBold (`@fontsource/outfit`, SIL Open Font License) |
| Text rules, translations, installable app | `validator`, `i18next`, `vite-plugin-pwa` |

Wrap Mantine once in a `kit/` folder and build pages from the kit. Styling comes from the theme and Mantine's props; the whole app needs only a few small CSS files.

On another framework, keep sections 3 to 11 and rebuild the components from their descriptions.

## 3. Colour

### Main palette

| Step | Teal (`main`) | Clay (`clay`) |
| --- | --- | --- |
| 0 | `#e6f4f2` | `#fff0ea` |
| 1 | `#c8e6e1` | `#ffdccf` |
| 2 | `#9dd2ca` | `#ffbba3` |
| 3 | `#6dbab0` | `#ff9c78` |
| 4 | `#3fa196` | `#f77f52` |
| 5 | `#14827a` (filled, dark themes) | `#d8602f` |
| 6 | **`#0a6b63`** (filled, light themes) | `#b84a24` |
| 7 | `#08584f` | `#9a3c1b` |
| 8 | `#07493f` | `#7e3116` |
| 9 | `#073f3b` | `#652711` |

The accent is coral `#ff8a5c`. It is for small marks in the logo and illustrations. Never use it for text on a light ground (2.3:1).

### Themes

A theme is only a page colour, a surface colour, a scheme and a main colour. The page is slightly darker than the surface, so cards stand out without shadows. Header, sidebar, cards and windows all use the surface.

| Theme | Scheme | Page | Surface | Main |
| --- | --- | --- | --- | --- |
| **Temple** (default, light) | light | `#f8f4e9` | `#fffdf7` | main |
| **Nightfall** (default, dark) | dark | `#052522` | `#0a312e` | main |
| Marble | light | `#edf4f2` | `#ffffff` | main |
| Terracotta | light | `#faeee6` | `#fffaf6` | clay |
| Dark | dark | `#1a1b1e` | `#25262b` | main |
| Light | light | `#f8f9fa` | `#ffffff` | main |
| Midnight | dark | `#0b1020` | `#131a2e` | indigo |
| Graphite | dark | `#161616` | `#202020` | gray |
| Forest | dark | `#0f1a14` | `#16261d` | green |
| Plum | dark | `#1a1020` | `#25182d` | grape |
| Ember | dark | `#1c1210` | `#2a1b17` | orange |
| Paper | light | `#f4f1ea` | `#fffdf8` | dark |
| Sky | light | `#eef6fb` | `#ffffff` | cyan |
| Sage | light | `#eef3ee` | `#fbfdfb` | teal |
| Sand | light | `#f6f0e4` | `#fffcf5` | yellow |
| Rose | light | `#fbeff1` | `#fffafb` | pink |

- Without a choice, a person gets Temple or Nightfall, whichever fits their device's setting.
- In the theme list the whole app wears a theme while it is pointed at, and goes back when the list closes.
- Nightfall replaces Mantine's greys with teal ones (`NIGHT` in the code). Without that, dark teal pages get grey fields that look foreign.

### Meaning

Colour always means the same thing, and a word or icon always says it too.

| Colour | Means | Examples |
| --- | --- | --- |
| Main | What this page is for, what is selected | Primary button, active menu entry, changed tab |
| Green | Worked, on, healthy | "Saved" notification, online |
| Yellow | Careful, partly used, waiting | Someone else is editing, time used |
| Orange | Something needs attention | No answer, expired, low battery |
| Red | Failed, wrong, destructive | Field errors, Delete, nothing left |
| Blue | Information, resting | Neutral notes, asleep |
| Gray | New, unknown, extra detail | Hints in badges |

Use Mantine's variables (`--mantine-color-error`, `--mantine-color-default-border`, `--mantine-color-dimmed`, `--mantine-primary-color-light`) and the theme's `--app-page`. A hex value in a component is a mistake, except for a colour that a person picked.

### Colours people pick

Items can have a colour, shown as a 10 px dot before the name and nowhere loud. Offer swatches instead of a free picker:

`#e03131` `#f08c00` `#fab005` `#2f9e44` `#12b886` `#1c7ed6` `#4263eb` `#7048e8` `#ae3ec9` `#d6336c` `#495057`

On a badge filled with such a colour, choose black or white text by contrast.

### Changing the hue for the new project

To keep the feel with another colour, change `main` (ten steps, light to dark), `NIGHT`, and the page and surface of the first two themes. Keep the page a pale warm tint in light and a very dark shade of the main colour in dark. Nothing else has colours of its own.

## 4. Type, space and shape

| Element | Setting |
| --- | --- |
| Headings, window titles | Outfit 600 |
| Everything else | System font: `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif` |
| Page title | `Title order={2}` |
| Window title | `Title order={4}` |
| Card title | `Title order={5}`, `mb="xs"` |
| Body, table, form text | `size="sm"` (14 px) |
| Hints, details, captions | `size="xs"` (12 px), `c="dimmed"` |
| Button labels | weight 600 |
| Names of things in cards | weight 600 |
| Field labels | weight 500 |

**Space** uses Mantine's scale: `xs` 10, `sm` 12, `md` 16, `lg` 20, `xl` 32 px.

- Between cards and sections: `md` (the default of `Stack`).
- Inside a form: `sm`. Between buttons and chips in a row: `xs`.
- A label and its value lines in a card: 4 to 6 px.
- Page padding `md`, card padding `md`, cards in a phone list `sm`, sign-in card `xl`.

**Shape**

- Corners: 10 px on controls, 16 px on cards and windows.
- Cards have a 1 px border and no shadow. Only things that float (menus, popovers, windows, the sign-in card) have one.
- No gradients, no full-page pictures behind work. A background illustration belongs only behind pages with almost nothing on them, such as sign-in.
- Leave out decoration that says nothing. Whitespace and borders do the grouping.

**Widths**

| What | Width |
| --- | --- |
| Editor window | 780 px; up to 1440 px if it has many tabs; at least 1040 px with a wide table inside |
| Forms inside a wide window | stay at 716 px |
| Sign-in card | 400 px |
| Help text | 860 px at most |
| Tooltip / (i) bubble | 320 px at most / 300 px |

**Breakpoints:** below 48em (768 px) the menu becomes a burger and editors fill the screen. Below 62em (992 px) tables become cards.

## 5. App shell and navigation

```
┌──────────────────────────────────────────────────────────┐
│ logo + name      Page › Tab                    🔍  (A)   │ 52 px
├────────────┬─────────────────────────────────────────────┤
│ Dashboard  │ Page title                          ? Help  │
│ Projects   │ Tab  Tab  Tab                               │
│ RULES      │ ┌─────────────────────────────────────────┐ │
│ Templates  │ │ cards, or one table                     │ │
│ Settings   │ └─────────────────────────────────────────┘ │
│ Help       │                                             │
└────────────┴─────────────────────────────────────────────┘
   230 px
```

- **Three levels only:** sidebar page, tab, card. Anything deeper is an editor window.
- **One tree declares it all.** Pages, tabs, icons, labels and the permission each needs live in one list. Sidebar, tabs, breadcrumbs and search are built from it.
- **Sidebar:** groups of pages, some with a small uppercase dimmed heading. Icon 18 px, active entry tinted, corners 10 px. Order: daily work first, rules and setup next, reports, settings and help last.
- **Header:** logo and name (hidden on phones), breadcrumbs, then search and the account menu. Nothing else.
- **Account menu:** the person's initial. Holds personal settings (name, language, theme, time zone, notifications, password, sessions), "Install app" and "Sign out".
- **Every tab has an address** (`/page/tab`). A link such as `?open=project:ID` opens that item's editor, for use in notifications.
- **What a person may not see isn't shown.** Hide pages, tabs and buttons they have no permission for instead of disabling them.
- **Search (Ctrl+K)** opens a window 10vh from the top. It finds pages, tabs, every item by name, and help. Names that start with the text come first; Enter opens the first hit.
- **Browser title:** tab, page, app name, joined with " · ".

**Dashboard**, top to bottom: warnings that need action, quick actions, count tiles that open their page, getting started (only while the app is empty), what waits for an answer (only if there is something), what is going on right now. A card without content isn't shown.

## 6. Buttons, badges and icons

| Kind | Mantine | Use for |
| --- | --- | --- |
| Filled | `<Button>` | The one thing this page or window is for: New…, Save, Approve |
| Tonal | `variant="light"` | Other useful actions: Open, Edit, Add row, bulk actions |
| Outlined | `variant="default"` | The way out or the neutral choice: Cancel, Deny |
| Text | `variant="subtle"` | Quiet actions on cards, Help, Clear |
| Danger | `color="red"` | Filled in a confirmation, `light` or `subtle` elsewhere |

- One filled button per area. If two compete, one of them is tonal.
- Sizes: normal at the top of a page and in window footers, `compact-sm` in tables and rows, `compact-xs` on cards.
- An icon on the left (14 or 16 px) helps on *New* and on row actions. *Save* and *Cancel* have none.
- Icon-only buttons are `ActionIcon variant="subtle"` with an `aria-label`. Use them only for well-known signs: close, back, search, more (⋮), help, remove, up, down.
- Icon sizes: 14 in small buttons and menus, 16 in buttons and rows, 18 in the sidebar and header.
- A button that is working shows `loading`. A button that can't work now is disabled, and its `title` or a line below says why.

**Badges** state a condition: `variant="light"` in a colour from [Meaning](#meaning). One word if possible. If the word needs explaining, the badge has a tooltip. Use gray, `size="sm"`, `tt="none"` for small facts such as a type.

**Bars:** an 8 px bar under a number shows a share of a whole. It always has the same fact in words, as text or label. Don't use charts where a number with a bar does the job.

## 7. Lists

All lists use one table component (`DataTable` in section 12).

**On a wide screen**

- Border, rounded corners, stripes and hover. First and last columns stay in place when scrolling sideways.
- First column: colour dot and name. Then what tells items apart, then **Used by** (a count that opens a list of where), then **Updated**.
- Sorted by name at first. Every header sorts.
- Filters sit in the column headers: free text, or a pick list of the values that occur. Active filters appear above as badges that can be removed, with **Clear all**.
- A click anywhere on the row opens it. The last column has a tonal **Edit** (or **Open** for people who may only look) and a ⋮ menu. Delete is the menu's last entry, in red.
- Ticking rows shows a bar with the count, bulk actions, a red **Delete** and **Clear selection**.
- **New project** is top right, above the table. Extras such as Import are top left.

**On a small screen** each row is a card: name in bold, up to a few `Label: value` lines, a badge and the actions on the right. Each column says what it becomes: title, badge, line, or nothing. Filters and tick boxes stay.

**Report tables** differ: filters in a labelled row above the table, pages of 10, 25, 50, 100 or 250 rows (25 at first, the choice is remembered), a row of totals, and a **CSV** button. Totals and CSV cover all filtered rows, not just the page. No tick boxes.

**Empty:** the logo, small and faded, with "Nothing here yet." below. **Loading:** a small loader in the same place, never the empty text.

**Ordered lists of links** (for example steps, or rules where the first match wins):

- Each row is a bordered box: drag handle, position number, colour dot, name, options, up, down, remove.
- Dragging works by mouse, touch (after 180 ms) and keyboard. The arrows do the same for everyone else.
- The **Link ▾** menu above the list adds existing items and ends with **Create new…**, which opens that editor on top and links the result. More than 8 choices get a search box.
- Show handles and numbers only if the order matters. Otherwise sort by name.
- The button that adds rows stays above the list, so it doesn't move away as the list grows.

## 8. Editors and forms

### The window

- Opens over the page, 80vh high (the full screen on a phone). Header and footer stay; only the middle scrolls.
- **Header:** back arrow if it lies on another editor, the path of open editors, the title (the item's name), help, close.
- **Footer:** extra actions on the left, **Cancel** and **Save** on the right. Save is disabled until something changed.
- A click outside doesn't close it. Escape, ✕, Cancel and the browser's back button do, and all of them ask when there are unsaved changes.
- Editors stack, up to eight deep. Each has an entry in the browser's history, so Back closes the top one.

### Tabs

- A short form is one page. A longer one has tabs; the first is **General** with name, colour, note and what hardly changes.
- A new item opens on General. A saved item opens on the tab after it, because that is what people come back for.
- A tab with unsaved changes is tinted in the main colour. A tab with an error is red with an icon. Both also say so to screen readers.
- Too many tabs: put related ones behind one main tab, which shows a second, underlined row inside. Tab rows scroll sideways and never wrap.

### Fields

- Label above, then the field, then the hint, then the error. A hint above the field would push it out of line with its neighbours.
- Two columns from 48em (`SimpleGrid cols={{ base: 1, sm: 2 }}`), one below.
- Group related fields in a `Fieldset` with its title on the border.
- **(i)** after a label opens a bubble with one or two sentences and a link to the help. Give one to every field whose effect isn't obvious. Hints that matter before typing are shown all the time.
- Choose the control by the question:

| Question | Control |
| --- | --- |
| On or off, takes effect as a setting | `Switch` |
| Part of a form, or several of many | `Checkbox` |
| 2 to 4 short choices | `SegmentedControl` |
| More choices | `Select`, searchable |
| Which of these people or things, on a dashboard | `Chip` |
| A number | `NumberInput` with its unit as suffix; for percentages a slider beside it |
| An existing item | `Select` with buttons to open the chosen one and to make a new one |

- **A setting that can be left to a default** has `Unset | Set` beside its name. While unset, the field is greyed out and a line says which value applies.

### Checking

1. While typing, nothing is marked.
2. On leaving a field, what is wrong shows at that field. Empty required fields are not marked yet.
3. On Save, everything is checked. The window goes to the first tab with an error, and a red notification titled "Not saved yet" lists up to five things to do.
4. An error goes away as soon as its field changes.
5. The server checks again. Its field errors (path and code) appear at the same fields in the same way.

Error text says what to do: "Enter an email address such as name@example.com."

### Two people at once (optional)

An editor takes a lock. If somebody else has it, the form is read-only with a yellow note: "Alex is editing this until 14:20. You can read it but not change it." If your own lock runs out, an orange note offers to take it again. Lists show who is editing.

## 9. Feedback

| What happened | Show |
| --- | --- |
| Saved, done | Green notification top right, one word: "Saved" |
| An action failed | Red notification with the reason |
| Failed or refused fields | At the fields, and the list in a notification for 10 seconds |
| A state that lasts | `Alert` in the page or window, coloured by meaning, with the button that fixes it |
| Needs a decision | Confirmation window |
| Long work | `loading` on the button, then the result as a notification |

**Confirmation:** a small centred window.

- The title is the question with the number and kind: "Delete 2 projects?"
- The body names the items. If other things are affected, list them under "It will be removed from".
- The button repeats the verb ("Delete", not "OK"), red if it destroys something.
- For what can't be undone at all, the person types a given word or the item's name first.
- Ask only for deletes, lost work and actions with a wide effect. Everything else just happens.

**Tooltips** open under the mouse, on keyboard focus and by touch, where they stay for 10 seconds or until something else is touched. Text that ends in "…" always shows in full the same way.

**Motion** is rare: loaders, and the waiting logo while the app starts or connects. Stop all of it under `prefers-reduced-motion`.

**Layers** (`z-index`): editors 300 and up in steps of 10, search 500, help drawer 900, confirmation 1000, menus and tooltips 1100, notifications 1200. Escape closes only the top one.

## 10. Behaviour and wording

**Data**

- Pages update by themselves. One WebSocket tells the app that something changed, and it fetches what is on screen again, at most every 2 seconds. Without a WebSocket, fetch again when the window gets focus.
- Show the last known data while fetching. No full-page spinners after the first load.
- Choices about how a table looks are kept in the browser; personal settings are kept on the server.
- Dates, numbers and durations go through one formatter that uses the person's language and time zone. Recent times are relative ("3 minutes ago"), older ones a date.
- The app can be installed. After an update it reloads by itself when nobody is in the middle of something; otherwise a notification offers **Update now**.

**Help**

- Every page and window has a Help link to its own section. It opens in a drawer on the right, over the work, so nothing typed is lost. Ctrl+click opens it in a tab.

**Wording**

- Sentence case everywhere: "New project", not "New Project".
- Short, plain sentences to "you". No exclamation marks, no "Oops", no "please".
- Buttons are verbs: Open, Edit, Save, Approve. Use the same word for the same thing on every page.
- Hints say what a setting does, then its limit: "Shown as a dot beside the name wherever this is listed. It changes nothing else."
- Empty and refused states say what to do next.
- Never show codes, ids or a raw server message if a sentence is known.
- Keep all visible text in one catalogue file per language, from the first day.

**Accessibility**

- Everything works by keyboard. Dragging always has up and down buttons.
- Icon buttons have an `aria-label`; bars and coloured dots have words or are hidden from screen readers.
- Touch targets in lists come with a menu, so nothing depends on hover.
- One known weak spot: Mantine's dimmed grey on the cream surface is about 3.0 to 3.3:1, below the 4.5:1 that WCAG asks for. The starter CSS darkens it a little. This differs from the original on purpose.

## 11. Recipes

**List page.** `Stack` › row with extras left and *New* right › table. No card around the table.

**Settings page.** One card per topic, or one card with fieldsets. A dimmed sentence at the top says what the page is for. *Save* is at the bottom right of the card and disabled until something changed.

**Report page.** Row with who and from/to dates (the last 7 days at first) › fieldset per table › report table.

**Status card.** Name with colour dot, one tonal action at the top right, then lines with the label dimmed on the left and the value on the right, bars where a share matters, and a row of `compact-xs` text buttons at the bottom.

**Waiting for an answer.** One card, one line per request with its facts joined by " · ", *Approve* filled and *Deny* outlined at the end. One press answers it.

**Sign-in.** Illustration or plain page, a 400 px card in the middle with logo, name, title and fields. Errors in a red `Alert` above the fields.

**First run.** While there is nothing, the dashboard shows three numbered steps, each with an *Open* button.

**A new kind of thing**

1. Give it a name for one and for many, columns, a form (or tabs) and its checks.
2. Add its list to the page tree.
3. Add help text and (i) texts.
4. Let other editors link to it with *Link ▾* and *Create new…*.

## 12. Starter code

These files work together as they are. Text is written into them to keep them short; move it to your catalogue. The Search, Help and account menu entries are placeholders without a function, and the example keeps its data in memory.

```sh
npm i react react-dom @mantine/core @mantine/hooks @mantine/notifications mantine-datatable \
  @tabler/icons-react @fontsource/outfit @tanstack/react-query @tanstack/react-router
```

### Theme

```ts
// src/app/themes.ts
import { Button, Card, createTheme, InputWrapper, Modal, NavLink, Popover, Tooltip, type MantineColorsTuple } from '@mantine/core';

export interface ThemeDef { id: string; name: string; scheme: 'light' | 'dark'; primary: string; page: string; surface: string }

const own: Record<'main' | 'clay', MantineColorsTuple> = {
  main: ['#e6f4f2', '#c8e6e1', '#9dd2ca', '#6dbab0', '#3fa196', '#14827a', '#0a6b63', '#08584f', '#07493f', '#073f3b'],
  clay: ['#fff0ea', '#ffdccf', '#ffbba3', '#ff9c78', '#f77f52', '#d8602f', '#b84a24', '#9a3c1b', '#7e3116', '#652711'],
};
/** Greys of the dark theme in the main hue: text, borders, fields and cards. */
const NIGHT: MantineColorsTuple = ['#e3efec', '#c6d9d5', '#96b2ad', '#6f8f8a', '#1f514c', '#174641', '#0f3a36', '#0a312e', '#062824', '#041d1a'];

/** The first is the light default, the second the dark one. Add more from section 3. */
export const THEMES: ThemeDef[] = [
  { id: 'temple', name: 'Temple', scheme: 'light', primary: 'main', page: '#f8f4e9', surface: '#fffdf7' },
  { id: 'nightfall', name: 'Nightfall', scheme: 'dark', primary: 'main', page: '#052522', surface: '#0a312e' },
  { id: 'marble', name: 'Marble', scheme: 'light', primary: 'main', page: '#edf4f2', surface: '#ffffff' },
  { id: 'terracotta', name: 'Terracotta', scheme: 'light', primary: 'clay', page: '#faeee6', surface: '#fffaf6' },
];
export const themeById = (id: string | undefined, dark: boolean) => THEMES.find((t) => t.id === id) ?? THEMES[dark ? 1 : 0];

const SYSTEM = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
const HEADING = `"Outfit", ${SYSTEM}`;
/** Windows go up to 1000. Lists, menus and hints open from them, so they lie above. */
export const ABOVE_WINDOWS = 1100;
export const PALETTE = ['#e03131', '#f08c00', '#fab005', '#2f9e44', '#12b886', '#1c7ed6', '#4263eb', '#7048e8', '#ae3ec9', '#d6336c', '#495057'];

export const mantineTheme = (t: ThemeDef) => createTheme({
  colors: t.id === 'nightfall' ? { ...own, dark: NIGHT } : own,
  primaryColor: t.primary,
  ...(t.primary in own ? { primaryShade: { light: 6, dark: 5 } as const } : {}),
  defaultRadius: 'md',
  radius: { md: '10px', lg: '16px' },
  fontFamily: SYSTEM,
  headings: { fontFamily: HEADING, fontWeight: '600' },
  components: {
    Button: Button.extend({ styles: { label: { fontWeight: 600 } } }),
    Card: Card.extend({ defaultProps: { radius: 'lg' } }),
    Modal: Modal.extend({ defaultProps: { radius: 'lg' }, styles: { title: { fontFamily: HEADING, fontWeight: 600 } } }),
    NavLink: NavLink.extend({ styles: { root: { borderRadius: 'var(--mantine-radius-md)' } } }),
    InputWrapper: InputWrapper.extend({ defaultProps: { inputWrapperOrder: ['label', 'input', 'description', 'error'] } }),
    Popover: Popover.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }), // selects, menus and date pickers too
    Tooltip: Tooltip.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }),
  },
});

/** Mantine paints cards, header, sidebar and windows with --mantine-color-body. */
export function applyThemeVars(t: ThemeDef, root = document.documentElement) {
  root.style.setProperty('--mantine-color-body', t.surface);
  root.style.setProperty('--app-page', t.page);
  // Mantine's tonal colours are nearly black for a colour this deep on a dark ground.
  const tint = t.scheme === 'dark' ? { '': 'rgba(63, 161, 150, .2)', '-hover': 'rgba(63, 161, 150, .3)', '-color': own.main[1] } : { '': '', '-hover': '', '-color': '' };
  for (const [k, v] of Object.entries(tint)) root.style.setProperty(`--mantine-color-main-light${k}`, v);
}
```

### Global CSS

```css
/* src/app.css */
:root[data-mantine-color-scheme='light'] { --mantine-color-dimmed: #666d75; }

/* Fields and buttons in one row start at the same height, whether or not they have a label. */
.ui-row { --ui-label: calc(var(--mantine-font-size-md) * var(--mantine-line-height)); }
.ui-row:has(.mantine-InputWrapper-label) > :not(:has(.mantine-InputWrapper-label)) { margin-top: var(--ui-label); }

/* The (i) sits in the label. */
.ui-info { vertical-align: middle; margin-inline-start: 4px; margin-top: -2px; }

/* The colour of a ticked row must not cover the text of the pinned cells. */
.mantine-datatable tr[data-selected] td[data-pinned]::before,
.mantine-datatable tr[data-selected] .mantine-datatable-row-selector-cell::before { z-index: -1; }

@media (prefers-reduced-motion: reduce) {
  *, ::before, ::after { animation-duration: .01ms !important; animation-iteration-count: 1 !important; transition-duration: .01ms !important; }
}
```

### Start

```tsx
// src/main.tsx
import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import '@fontsource/outfit/600.css';
import './app.css';
import { MantineProvider } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { Notifications } from '@mantine/notifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { useEffect, useMemo } from 'react';
import { createRoot } from 'react-dom/client';
import { router } from './app/router';
import { ABOVE_WINDOWS, applyThemeVars, mantineTheme, themeById } from './app/themes';
import { ConfirmProvider } from './kit/Confirm';

const queries = new QueryClient({ defaultOptions: { queries: { staleTime: 10_000 } } });

function App() {
  const dark = useMediaQuery('(prefers-color-scheme: dark)', undefined, { getInitialValueInEffect: false });
  const th = themeById(localStorage.getItem('theme') ?? undefined, !!dark); // or from the person's settings
  const theme = useMemo(() => mantineTheme(th), [th]);
  useEffect(() => applyThemeVars(th), [th]);
  return (
    <MantineProvider theme={theme} forceColorScheme={th.scheme}>
      <Notifications position="top-right" zIndex={ABOVE_WINDOWS + 100} />
      <ConfirmProvider><RouterProvider router={router} /></ConfirmProvider>
    </MantineProvider>
  );
}

createRoot(document.getElementById('root')!).render(<QueryClientProvider client={queries}><App /></QueryClientProvider>);
```

### Page tree, routes and shell

```tsx
// src/app/tree.tsx
import { IconFolder, IconLayoutDashboard } from '@tabler/icons-react';
import type { ComponentType } from 'react';
import { Dashboard } from '../pages/Dashboard';
import { ProjectList } from '../pages/Projects';

export interface Tab { id: string; label: string; render: ComponentType; perm?: string }
export interface Page { id: string; label: string; icon: ComponentType<{ size?: number }>; perm?: string; render?: ComponentType; tabs?: Tab[] }
export interface PageGroup { id: string; label?: string; pages: Page[] }

export const tree: PageGroup[] = [
  { id: 'main', pages: [{ id: 'dashboard', label: 'Dashboard', icon: IconLayoutDashboard, render: Dashboard }] },
  { id: 'work', label: 'Work', pages: [{ id: 'projects', label: 'Projects', icon: IconFolder, tabs: [{ id: 'active', label: 'Active', render: ProjectList }, { id: 'archive', label: 'Archive', render: ProjectList }] }] },
];
export const pageById = (id: string) => tree.flatMap((g) => g.pages).find((p) => p.id === id);
/** Replace with the signed-in person's permissions. */
export const can = (_perm?: string) => true;
```

```tsx
// src/app/router.tsx
import { createRootRoute, createRoute, createRouter, redirect } from '@tanstack/react-router';
import { PageView, Shell } from './Shell';

const root = createRootRoute({ component: Shell });
const index = createRoute({ getParentRoute: () => root, path: '/', beforeLoad: () => { throw redirect({ to: '/$page', params: { page: 'dashboard' } }); } });
const page = createRoute({ getParentRoute: () => root, path: '/$page', component: PageView });
const tab = createRoute({ getParentRoute: () => root, path: '/$page/$tab', component: PageView });
export const router = createRouter({ routeTree: root.addChildren([index, page, tab]) });
declare module '@tanstack/react-router' { interface Register { router: typeof router } }
```

```tsx
// src/app/Shell.tsx
import { ActionIcon, AppShell, Avatar, Breadcrumbs, Burger, Button, Group, Menu, NavLink, ScrollArea, Stack, Tabs, Text, Title } from '@mantine/core';
import { useDisclosure, useDocumentTitle } from '@mantine/hooks';
import { IconHelpCircle, IconLogout, IconSearch, IconUserCog } from '@tabler/icons-react';
import { Outlet, useNavigate, useParams } from '@tanstack/react-router';
import { EditorStack } from '../kit/EditorStack';
import { can, pageById, tree } from './tree';

const APP = 'My app';

export function Shell() {
  const [open, { toggle, close }] = useDisclosure(false);
  const nav = useNavigate();
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const page = pageById(at.page ?? 'dashboard');
  const crumbs = [page?.label, page?.tabs?.find((x) => x.id === at.tab)?.label].filter((x) => !!x);
  useDocumentTitle([...crumbs].reverse().concat(APP).join(' · '));
  return (
    <AppShell header={{ height: 52 }} navbar={{ width: 230, breakpoint: 'sm', collapsed: { mobile: !open } }} padding="md" styles={{ main: { background: 'var(--app-page)' } }}>
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
            <Burger opened={open} onClick={toggle} hiddenFrom="sm" size="sm" aria-label="Menu" />
            <Text visibleFrom="sm" w={206} fw={600} ff="heading" fz={22}>{APP}</Text>
            <Breadcrumbs>{crumbs.map((c, i) => <Text key={c} size="sm" fw={i === crumbs.length - 1 ? 600 : undefined}>{c}</Text>)}</Breadcrumbs>
          </Group>
          <Group gap="xs" wrap="nowrap">
            <ActionIcon variant="subtle" aria-label="Search" title="Ctrl+K"><IconSearch size={18} /></ActionIcon>
            <Menu position="bottom-end">
              <Menu.Target><ActionIcon variant="subtle" aria-label="Account"><Avatar size="sm" radius="xl">A</Avatar></ActionIcon></Menu.Target>
              <Menu.Dropdown>
                <Menu.Label>Alex</Menu.Label>
                <Menu.Item leftSection={<IconUserCog size={14} />}>Personal settings</Menu.Item>
                <Menu.Item leftSection={<IconLogout size={14} />}>Sign out</Menu.Item>
              </Menu.Dropdown>
            </Menu>
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <ScrollArea>
          {tree.map((g) => {
            const pages = g.pages.filter((p) => can(p.perm));
            return pages.length > 0 && (
              <div key={g.id}>
                {g.label && <Text size="xs" c="dimmed" tt="uppercase" px="sm" pt="sm" pb={4}>{g.label}</Text>}
                {pages.map((p) => <NavLink key={p.id} component="button" label={p.label} leftSection={<p.icon size={18} />} active={page?.id === p.id} onClick={() => { close(); void nav({ to: '/$page', params: { page: p.id } }); }} />)}
              </div>
            );
          })}
        </ScrollArea>
      </AppShell.Navbar>
      <AppShell.Main><EditorStack><Outlet /></EditorStack></AppShell.Main>
    </AppShell>
  );
}

/** A page of the tree: title, help and tabs. */
export function PageView() {
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const nav = useNavigate();
  const page = pageById(at.page ?? '');
  if (!page || !can(page.perm)) return <Title order={3}>Page not found</Title>;
  const tabs = (page.tabs ?? []).filter((x) => can(x.perm));
  const tab = tabs.find((x) => x.id === at.tab) ?? tabs[0];
  const Body = tab?.render ?? page.render;
  return (
    <Stack>
      <Group justify="space-between" wrap="nowrap">
        <Title order={2}>{page.label}</Title>
        <Button variant="subtle" size="compact-sm" leftSection={<IconHelpCircle size={16} />}>Help</Button>
      </Group>
      {tab && (
        <Tabs value={tab.id} onChange={(v) => v && void nav({ to: '/$page/$tab', params: { page: page.id, tab: v } })}>
          <Tabs.List style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>{tabs.map((x) => <Tabs.Tab key={x.id} value={x.id}>{x.label}</Tabs.Tab>)}</Tabs.List>
        </Tabs>
      )}
      {Body && <Body key={tab?.id} />}
    </Stack>
  );
}
```

### Confirmation

```tsx
// src/kit/Confirm.tsx
import { Button, Code, Group, List, Modal, Stack, Text, TextInput } from '@mantine/core';
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';

export interface ConfirmOptions {
  title: string;
  body?: ReactNode;
  /** What the action also touches. */
  list?: string[];
  listTitle?: string;
  confirmLabel?: string;
  danger?: boolean;
  /** Must be typed to confirm; for what can't be undone. */
  typed?: string;
}
const Ctx = createContext<(o: ConfirmOptions) => Promise<boolean>>(() => Promise.resolve(false));
/** const ok = await confirm({ title: 'Delete 2 projects?', confirmLabel: 'Delete', danger: true }) */
export const useConfirm = () => useContext(Ctx);

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<{ o: ConfirmOptions; done: (v: boolean) => void } | null>(null);
  const [typed, setTyped] = useState('');
  const ask = useCallback((o: ConfirmOptions) => new Promise<boolean>((done) => { setTyped(''); setState({ o, done }); }), []);
  const close = (v: boolean) => { state?.done(v); setState(null); };
  const o = state?.o;
  return (
    <Ctx.Provider value={ask}>
      {children}
      <Modal opened={!!state} onClose={() => close(false)} title={o?.title} centered zIndex={1000}>
        <Stack>
          {o?.body && <Text size="sm" component="div">{o.body}</Text>}
          {!!o?.list?.length && <div><Text size="sm" fw={600} mb={4}>{o.listTitle ?? 'This also affects'}</Text><List size="sm" spacing={2}>{o.list.map((x) => <List.Item key={x}>{x}</List.Item>)}</List></div>}
          {o?.typed && <TextInput label={<>Type to confirm: <Code>{o.typed}</Code></>} value={typed} onChange={(e) => setTyped(e.currentTarget.value)} data-autofocus />}
          <Group justify="flex-end">
            <Button variant="default" onClick={() => close(false)}>Cancel</Button>
            <Button color={o?.danger ? 'red' : undefined} disabled={!!o?.typed && typed !== o.typed} onClick={() => close(true)}>{o?.confirmLabel ?? 'Confirm'}</Button>
          </Group>
        </Stack>
      </Modal>
    </Ctx.Provider>
  );
}
```

### Editors: the stack and the window

```tsx
// src/kit/EditorStack.tsx
import { ActionIcon, Anchor, Breadcrumbs, Button, Group, Modal, ScrollArea, Text, Title } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconArrowLeft, IconX } from '@tabler/icons-react';
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react';
import { useConfirm } from './Confirm';

const MAX_DEPTH = 8, WIDTH = 780;
export interface EditorProps { /** null: a new item. */ id: string | null; onClose: () => void; /** Lets the editor below link the new item. */ onSaved?: (id: string) => void }
interface Level { kind: string; id: string | null; title: string; onSaved?: (id: string) => void }

const registry = new Map<string, ComponentType<EditorProps>>();
/** One editor for each kind of item, registered where the kind is declared. */
export const registerEditor = (kind: string, c: ComponentType<EditorProps>) => void registry.set(kind, c);

const Stack = createContext<{ open: (kind: string, id: string | null, onSaved?: (id: string) => void) => void }>({ open: () => {} });
/** useEditor().open('project', id), or null for a new one. */
export const useEditor = () => useContext(Stack);
const LevelCtx = createContext<{ depth: number; titles: string[]; close: () => void; setTitle: (t: string) => void; setGuard: (g: (() => Promise<boolean>) | null) => void } | null>(null);

export function EditorStack({ children }: { children: ReactNode }) {
  const [levels, setLevels] = useState<Level[]>([]);
  const full = useMediaQuery('(max-width: 48em)');
  const now = useRef(levels);
  now.current = levels;
  const guards = useRef(new Map<number, () => Promise<boolean>>());
  const allowed = useRef(false), asking = useRef(false);

  const open = useCallback((kind: string, id: string | null, onSaved?: (id: string) => void) => {
    if (now.current.length >= MAX_DEPTH || !registry.has(kind)) return;
    history.pushState({ editor: now.current.length + 1 }, '');
    setLevels((l) => [...l, { kind, id, title: '', onSaved }]);
  }, []);
  // Closing goes through the history, so that the browser's back button stays in step.
  const close = useCallback(() => {
    if (history.state?.editor) { allowed.current = true; history.back(); } else setLevels((l) => l.slice(0, -1));
  }, []);
  const tryClose = useCallback(async () => {
    if (asking.current) return;
    asking.current = true;
    const ok = (await guards.current.get(now.current.length - 1)?.()) ?? true;
    asking.current = false;
    if (ok) close();
  }, [close]);

  useEffect(() => {
    const onPop = () => {
      const keep = history.state?.editor ?? 0, top = now.current.length;
      if (!allowed.current && top > keep && guards.current.has(top - 1)) {
        history.pushState({ editor: top }, ''); // the back button: stay and ask first
        void tryClose();
        return;
      }
      allowed.current = false;
      setLevels((l) => (l.length > keep ? l.slice(0, keep) : l));
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, [tryClose]);

  const api = useMemo(() => ({ open }), [open]);
  const titles = levels.map((l) => l.title);
  return (
    <Stack.Provider value={api}>
      {children}
      <Modal.Stack>
        {levels.map((l, i) => {
          const Editor = registry.get(l.kind)!, top = i === levels.length - 1;
          return (
            <Modal key={`${i}-${l.kind}-${l.id}`} opened onClose={() => void tryClose()} fullScreen={full} size={WIDTH} padding={0} withCloseButton={false}
              closeOnClickOutside={false} closeOnEscape={top} trapFocus={top} zIndex={300 + i * 10}
              styles={{ body: { display: 'flex', flexDirection: 'column', height: full ? '100dvh' : '80vh' } }}>
              <LevelCtx.Provider value={{
                depth: i, titles, close: () => void tryClose(),
                setTitle: (title) => setLevels((ls) => (ls[i] && ls[i].title !== title ? ls.map((x, j) => (j === i ? { ...x, title } : x)) : ls)),
                setGuard: (g) => void (g ? guards.current.set(i, g) : guards.current.delete(i)),
              }}>
                <Editor id={l.id} onClose={close} onSaved={l.onSaved} />
              </LevelCtx.Provider>
            </Modal>
          );
        })}
      </Modal.Stack>
    </Stack.Provider>
  );
}

/** The inside of an editor: header and footer stay, the body scrolls, unsaved changes are guarded. */
export function EditorWindow({ title, dirty, saving, readOnly, onSave, footer, children }: { title: string; dirty: boolean; saving?: boolean; readOnly?: boolean; onSave: () => void; footer?: ReactNode; children: ReactNode }) {
  const level = useContext(LevelCtx)!;
  const confirm = useConfirm();
  const live = useRef(level);
  live.current = level;
  useEffect(() => live.current.setTitle(title), [title]);
  useEffect(() => {
    if (!dirty) return;
    live.current.setGuard(() => confirm({ title: 'Discard changes?', body: 'You have unsaved changes. They will be lost.', confirmLabel: 'Discard changes', danger: true }));
    const leave = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', leave);
    return () => { live.current.setGuard(null); window.removeEventListener('beforeunload', leave); };
  }, [dirty, confirm]);
  const line = '1px solid var(--mantine-color-default-border)';
  return (
    <>
      <Group justify="space-between" wrap="nowrap" p="sm" style={{ borderBottom: line }}>
        <Group gap="xs" wrap="nowrap" style={{ minWidth: 0 }}>
          {level.depth > 0 && <ActionIcon variant="subtle" onClick={level.close} aria-label="Back"><IconArrowLeft size={18} /></ActionIcon>}
          <div style={{ minWidth: 0 }}>
            {level.titles.length > 1 && <Breadcrumbs separatorMargin={4}>{level.titles.map((t, i) => (i < level.titles.length - 1 ? <Anchor key={i} component="span" size="xs" c="dimmed">{t || '…'}</Anchor> : <Text key={i} size="xs">{t || '…'}</Text>))}</Breadcrumbs>}
            <Title order={4} lineClamp={1}>{title}</Title>
          </div>
        </Group>
        <ActionIcon variant="subtle" onClick={level.close} aria-label="Close"><IconX size={18} /></ActionIcon>
      </Group>
      <ScrollArea style={{ flex: 1 }} p="md" type="auto">{children}</ScrollArea>
      <Group justify="space-between" p="sm" style={{ borderTop: line }}>
        <div>{footer}</div>
        <Group>
          <Button variant="default" onClick={level.close}>Cancel</Button>
          <Button onClick={onSave} loading={saving} disabled={readOnly || !dirty}>Save</Button>
        </Group>
      </Group>
    </>
  );
}
```

### Table

```tsx
// src/kit/DataTable.tsx
import { ActionIcon, Badge, Button, Card, Center, Checkbox, CloseButton, Group, Loader, Menu, Select, Stack, Text, TextInput } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconDotsVertical, IconFilter } from '@tabler/icons-react';
import { DataTable as Table, type DataTableSortStatus } from 'mantine-datatable';
import { useMemo, useState, type ReactNode } from 'react';

export interface Column<T> {
  key: string;
  title: string;
  /** Plain value for sorting and filtering. */
  value: (row: T) => string | number | null | undefined;
  render?: (row: T) => ReactNode;
  filter?: 'text' | 'select';
  /** What the column becomes in the cards of a small screen; without it, it is left out there. */
  card?: 'title' | 'badge' | 'line';
}
export interface RowAction<T> { label: string; icon?: ReactNode; color?: string; onClick: (row: T) => void; hidden?: (row: T) => boolean }
interface Props<T> {
  rows: T[]; columns: Column<T>[]; id: (row: T) => string; loading?: boolean; empty?: string;
  onOpen?: (row: T) => void; openLabel?: string; actions?: RowAction<T>[];
  /** Either one turns on the tick boxes. */
  bulk?: { label: string; onClick: (rows: T[]) => void }[]; onBulkDelete?: (rows: T[]) => void;
}
const cmp = (a: unknown, b: unknown) => (typeof a === 'number' && typeof b === 'number' ? a - b : String(a ?? '').localeCompare(String(b ?? ''), undefined, { numeric: true }));

/** The one table for every list. */
export function DataTable<T>(p: Props<T>) {
  const small = useMediaQuery('(max-width: 62em)');
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [sort, setSort] = useState<DataTableSortStatus<T>>({ columnAccessor: p.columns[0].key, direction: 'asc' });
  const [ticked, setTicked] = useState<string[]>([]);
  const col = (k: string) => p.columns.find((c) => c.key === k);
  const rows = useMemo(() => {
    const kept = p.rows.filter((r) => Object.entries(filters).every(([k, f]) => {
      const v = String(col(k)?.value(r) ?? '');
      return !f || (col(k)?.filter === 'select' ? v === f : v.toLowerCase().includes(f.toLowerCase()));
    }));
    const by = col(String(sort.columnAccessor));
    return by ? kept.sort((a, b) => (sort.direction === 'asc' ? 1 : -1) * cmp(by.value(a), by.value(b))) : kept;
  }, [p.rows, p.columns, filters, sort]);
  const selectable = !!p.onBulkDelete || !!p.bulk?.length;
  const chosen = p.rows.filter((r) => ticked.includes(p.id(r)));
  const active = Object.entries(filters).filter(([, v]) => v);
  const set = (k: string, v: string) => setFilters((f) => ({ ...f, [k]: v }));

  const control = (c: Column<T>) => (c.filter === 'select'
    ? <Select size="xs" clearable data={[...new Set(p.rows.map((r) => String(c.value(r) ?? '')))].filter(Boolean).sort(cmp)} value={filters[c.key] || null} onChange={(v) => set(c.key, v ?? '')} placeholder={c.title} aria-label={c.title} />
    : <TextInput size="xs" value={filters[c.key] ?? ''} onChange={(e) => set(c.key, e.currentTarget.value)} placeholder={c.title} aria-label={c.title} />);
  const buttons = (row: T) => {
    const more = (p.actions ?? []).filter((a) => !a.hidden?.(row));
    return (
      <Group gap={4} wrap="nowrap" justify="flex-end" onClick={(e) => e.stopPropagation()}>
        {p.onOpen && <Button size="compact-sm" variant="light" onClick={() => p.onOpen!(row)}>{p.openLabel ?? 'Edit'}</Button>}
        {more.length > 0 && (
          <Menu position="bottom-end" withinPortal>
            <Menu.Target><ActionIcon variant="subtle" aria-label="More actions"><IconDotsVertical size={16} /></ActionIcon></Menu.Target>
            <Menu.Dropdown>{more.map((a) => <Menu.Item key={a.label} color={a.color} leftSection={a.icon} onClick={() => a.onClick(row)}>{a.label}</Menu.Item>)}</Menu.Dropdown>
          </Menu>
        )}
      </Group>
    );
  };
  const toolbar = (active.length > 0 || chosen.length > 0) && (
    <Group gap="md" mb="xs">
      {chosen.length > 0 && (
        <Group gap="xs">
          <Text size="sm">{chosen.length} selected</Text>
          {p.bulk?.map((b) => <Button key={b.label} size="compact-sm" onClick={() => b.onClick(chosen)}>{b.label}</Button>)}
          {p.onBulkDelete && <Button size="compact-sm" variant="light" color="red" onClick={() => p.onBulkDelete!(chosen)}>Delete</Button>}
          <Button size="compact-sm" variant="subtle" onClick={() => setTicked([])}>Clear selection</Button>
        </Group>
      )}
      {active.length > 0 && (
        <Group gap="xs">
          <IconFilter size={14} />
          {active.map(([k, v]) => <Badge key={k} variant="light" rightSection={<CloseButton size={12} aria-label="Clear" onClick={() => set(k, '')} />}>{col(k)?.title}: {v}</Badge>)}
          <Button size="compact-xs" variant="subtle" onClick={() => setFilters({})}>Clear all</Button>
        </Group>
      )}
    </Group>
  );
  const nothing = <Text size="sm" c="dimmed" ta="center" py="md">{p.empty ?? 'Nothing here yet.'}</Text>;
  const show = (c: Column<T>, r: T) => (c.render ? c.render(r) : String(c.value(r) ?? ''));

  if (small) {
    const title = p.columns.find((c) => c.card === 'title') ?? p.columns[0], badge = p.columns.find((c) => c.card === 'badge');
    return (
      <Stack gap="xs">
        <Group gap="xs">{p.columns.filter((c) => c.filter).map((c) => <div key={c.key} style={{ flex: '1 1 140px' }}>{control(c)}</div>)}</Group>
        {toolbar}
        {rows.length === 0 && (p.loading ? <Center py="md"><Loader size="sm" /></Center> : nothing)}
        {rows.map((r) => (
          <Card key={p.id(r)} withBorder padding="sm" onClick={() => p.onOpen?.(r)} style={{ cursor: p.onOpen && 'pointer' }}>
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              {selectable && <Checkbox aria-label="Select" checked={ticked.includes(p.id(r))} onClick={(e) => e.stopPropagation()} onChange={(e) => setTicked(e.currentTarget.checked ? [...ticked, p.id(r)] : ticked.filter((x) => x !== p.id(r)))} />}
              <Stack gap={2} style={{ minWidth: 0, flex: 1 }}>
                <Text fw={600} component="div">{show(title, r)}</Text>
                {p.columns.filter((c) => c.card === 'line').map((c) => <Text key={c.key} size="sm" c="dimmed" component="div">{c.title}: {show(c, r)}</Text>)}
              </Stack>
              <Group gap="xs" wrap="nowrap">{badge && show(badge, r)}{buttons(r)}</Group>
            </Group>
          </Card>
        ))}
      </Stack>
    );
  }
  return (
    <div>
      {toolbar}
      <Table<T>
        withTableBorder borderRadius="md" striped highlightOnHover pinFirstColumn pinLastColumn
        minHeight={rows.length ? undefined : 150} fetching={p.loading} customLoader={<Loader size="sm" />} emptyState={p.loading ? <span /> : nothing}
        records={rows} idAccessor={(r) => p.id(r)} sortStatus={sort} onSortStatusChange={setSort}
        selectedRecords={selectable ? chosen : undefined} onSelectedRecordsChange={selectable ? (r) => setTicked(r.map(p.id)) : undefined}
        onRowClick={p.onOpen ? ({ record }) => p.onOpen!(record) : undefined}
        columns={[
          ...p.columns.map((c) => ({ accessor: c.key, title: c.title, sortable: true, render: (r: T) => show(c, r), filter: c.filter && control(c), filtering: !!filters[c.key] })),
          ...(p.onOpen || p.actions?.length ? [{ accessor: '__actions', title: '', width: 150, textAlign: 'right' as const, render: buttons }] : []),
        ]}
      />
    </div>
  );
}
```

### Small parts

```tsx
// src/kit/parts.tsx
import { ActionIcon, Box, Group, Popover, Progress, Text, TextInput, type TextInputProps } from '@mantine/core';
import { IconInfoCircle } from '@tabler/icons-react';
import { useState, type ReactNode } from 'react';

/** An item's colour before its name. */
export const ColorDot = ({ color }: { color?: string }) => (color ? <Box component="span" aria-hidden style={{ display: 'inline-block', width: 10, height: 10, borderRadius: '50%', background: color, flexShrink: 0 }} /> : null);
export const Named = ({ color, children }: { color?: string; children: ReactNode }) => <Group gap={6} wrap="nowrap"><ColorDot color={color} /><span>{children}</span></Group>;

/** A thin bar beside a number. `label` says the same in words. */
export function Bar({ parts, full, label }: { parts: { value: number; color: string }[]; full: number; label: string }) {
  if (full <= 0) return null;
  return <Progress.Root size={8} role="img" aria-label={label} title={label}>{parts.filter((x) => x.value > 0).map((x) => <Progress.Section key={x.color} withAria={false} value={Math.min(100, (100 * x.value) / full)} color={x.color} />)}</Progress.Root>;
}

/** Label left and dimmed, value right: the lines of a status card. */
export const Line = ({ label, children }: { label: string; children: ReactNode }) => <Group justify="space-between" gap="xs" wrap="nowrap"><Text size="sm" c="dimmed">{label}</Text><Text size="sm" ta="right" component="div">{children}</Text></Group>;

/** The (i) that explains one field. It sits inside a <label>, which must not react to it. */
export function Info({ text }: { text: string }) {
  const [opened, setOpened] = useState(false);
  return (
    <Popover width={300} position="top" withArrow shadow="md" opened={opened} onChange={setOpened} withinPortal>
      <Popover.Target>
        <ActionIcon variant="transparent" size={18} color="gray" className="ui-info" aria-label="What is this?" onClick={(e) => { e.preventDefault(); e.stopPropagation(); setOpened((o) => !o); }}><IconInfoCircle size={15} /></ActionIcon>
      </Popover.Target>
      <Popover.Dropdown onClick={(e) => e.stopPropagation()}><Text size="sm" fw={400}>{text}</Text></Popover.Dropdown>
    </Popover>
  );
}
/** <TextInput {...info('Color', 'Shown as a dot beside the name.')} /> */
export const info = (label: string, text: string) => ({ label: <>{label}<Info text={text} /></>, 'aria-label': label });

/** Answers with what to do, or '' when the text is fine. */
export type Rule = (v: string) => string;
/** Marks a wrong text once the field was left, and stops as soon as it is right. */
export function CheckedInput({ rule, error, ...p }: Omit<TextInputProps, 'value'> & { rule: Rule; value: string }) {
  const [left, setLeft] = useState(!!p.value);
  return <TextInput {...p} error={error ?? ((left && rule(p.value)) || undefined)} onBlur={(e) => { setLeft(true); p.onBlur?.(e); }} />;
}
```

### Example: one kind of thing

```tsx
// src/pages/Projects.tsx
import { Badge, Button, ColorInput, Group, SimpleGrid, Stack, Textarea, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPlus } from '@tabler/icons-react';
import { useState, useSyncExternalStore } from 'react';
import { PALETTE } from '../app/themes';
import { useConfirm } from '../kit/Confirm';
import { DataTable } from '../kit/DataTable';
import { EditorWindow, registerEditor, useEditor, type EditorProps } from '../kit/EditorStack';
import { CheckedInput, info, Named } from '../kit/parts';

interface Project { id: string; name: string; color: string; email: string; note: string; state: 'active' | 'waiting' }
// Stands in for your API and react-query.
let data: Project[] = [
  { id: '1', name: 'Garden plan', color: '#2f9e44', email: 'sam@example.com', note: '', state: 'active' },
  { id: '2', name: 'Kitchen', color: '#1c7ed6', email: '', note: '', state: 'waiting' },
];
const watchers = new Set<() => void>();
const store = (next: Project[]) => { data = next; watchers.forEach((f) => f()); };
const useProjects = () => useSyncExternalStore((f) => { watchers.add(f); return () => watchers.delete(f); }, () => data);

const email = (v: string) => (!v || /^\S+@\S+\.\S+$/.test(v) ? '' : 'Enter an email address such as name@example.com.');

function ProjectEditor({ id, onClose, onSaved }: EditorProps) {
  const [start] = useState<Project>(() => data.find((x) => x.id === id) ?? { id: crypto.randomUUID(), name: '', color: '', email: '', note: '', state: 'active' });
  const [d, setD] = useState(start);
  const [refused, setRefused] = useState(false);
  const set = (x: Partial<Project>) => setD((o) => ({ ...o, ...x }));
  const noName = d.name.trim() ? '' : 'Give it a name.';
  const save = () => {
    const wrong = [noName, email(d.email)].filter(Boolean);
    if (wrong.length) {
      setRefused(true);
      notifications.show({ title: 'Not saved yet', message: wrong.map((w) => <div key={w}>{w}</div>), color: 'red', autoClose: 10_000 });
      return;
    }
    store([...data.filter((x) => x.id !== d.id), d]);
    notifications.show({ message: 'Saved', color: 'green' });
    onSaved?.(d.id);
    onClose();
  };
  return (
    <EditorWindow title={d.name || 'New project'} dirty={JSON.stringify(d) !== JSON.stringify(start)} onSave={save}>
      <Stack gap="sm">
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label="Name" required data-autofocus maxLength={120} value={d.name} error={refused && noName} onChange={(e) => set({ name: e.currentTarget.value })} />
          <ColorInput {...info('Color', 'Shown as a dot beside the name wherever this is listed. It changes nothing else.')} swatches={PALETTE} withPicker={false} format="hex" placeholder="No color" value={d.color} onChange={(color) => set({ color })} />
        </SimpleGrid>
        <CheckedInput label="Contact" description="Gets a message when the project is finished." rule={email} value={d.email} onChange={(e) => set({ email: e.currentTarget.value })} />
        <Textarea label="Note" autosize minRows={1} maxRows={5} value={d.note} onChange={(e) => set({ note: e.currentTarget.value })} />
      </Stack>
    </EditorWindow>
  );
}
registerEditor('project', ProjectEditor);

export function ProjectList() {
  const rows = useProjects(), editor = useEditor(), confirm = useConfirm();
  const remove = async (gone: Project[]) => {
    const ok = await confirm({ title: `Delete ${gone.length} ${gone.length === 1 ? 'project' : 'projects'}?`, body: gone.map((x) => x.name).join(', '), confirmLabel: 'Delete', danger: true });
    if (!ok) return;
    store(data.filter((x) => !gone.includes(x)));
    notifications.show({ message: 'Deleted', color: 'green' });
  };
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open('project', null)}>New project</Button></Group>
      <DataTable rows={rows} id={(r) => r.id} onOpen={(r) => editor.open('project', r.id)} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: 'Delete', color: 'red', onClick: (r) => void remove([r]) }]}
        columns={[
          { key: 'name', title: 'Name', card: 'title', filter: 'text', value: (r) => r.name, render: (r) => <Named color={r.color}>{r.name}</Named> },
          { key: 'state', title: 'Status', card: 'badge', filter: 'select', value: (r) => r.state, render: (r) => <Badge variant="light" color={r.state === 'active' ? 'green' : 'yellow'}>{r.state}</Badge> },
          { key: 'email', title: 'Contact', card: 'line', value: (r) => r.email },
        ]} />
    </Stack>
  );
}
```

```tsx
// src/pages/Dashboard.tsx
import { Button, Card, Group, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { Bar, Line, Named } from '../kit/parts';

export function Dashboard() {
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, xs: 3 }}>
        <Card withBorder><Text size="sm" c="dimmed">Projects</Text><Title order={2}>2</Title><Bar label="1 of 2 active" full={2} parts={[{ value: 1, color: 'green' }]} /><Text size="xs" c="dimmed" mt={4}>1 of 2 active</Text></Card>
      </SimpleGrid>
      <Card withBorder>
        <Title order={5} mb="xs">Waiting for your answer</Title>
        <Group justify="space-between" wrap="nowrap">
          <Text size="sm">Sam · Kitchen · More budget</Text>
          <Group gap="xs" wrap="nowrap"><Button size="compact-sm">Approve</Button><Button size="compact-sm" variant="default">Deny</Button></Group>
        </Group>
      </Card>
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
        <Card withBorder>
          <Stack gap={6}>
            <Group justify="space-between" wrap="nowrap"><Text fw={600} component="div"><Named color="#2f9e44">Garden plan</Named></Text><Button size="compact-xs" variant="light">Add a day</Button></Group>
            <Line label="Time left">3 days</Line>
            <Bar label="4 of 7 days used" full={7} parts={[{ value: 4, color: 'yellow' }]} />
            <Group gap={4}><Button size="compact-xs" variant="subtle">Open</Button></Group>
          </Stack>
        </Card>
      </SimpleGrid>
    </Stack>
  );
}
```

### Taking more from Themis

The starter code is a shorter version of the original. If you have the Themis repository (Apache 2.0), these files of `web/src/` hold the rest. Replace `t('…')` texts and the `themis` in `--themis-page`.

| File | Gives you | Tied to |
| --- | --- | --- |
| `kit/KtDataTable.tsx` | Report tables: pages, totals, CSV, bold and fixed rows | `lib/csv.ts`, `Nothing` in `brand/Brand.tsx` |
| `kit/KtFormState.tsx`, `KtFormTabs.module.css` | Editor tabs with changed and error marks, grouped tabs | `lib/problems.ts`, `KtEditorStack` |
| `kit/KtOrderedLinks.tsx` | Ordered links with drag, arrows and the Link menu | `KtColorBadge` |
| `kit/KtTip.tsx`, `KtFullText.tsx` | Tooltips by touch, cut-off text in full | `lib/press.ts` |
| `kit/KtInput.tsx`, `lib/validate.ts` | Checked inputs and rules | `lib/problems.ts` |
| `entities/define.tsx` | List and editor of a kind from one declaration | API shape, locks, help |
| `lib/useEditLock.ts`, `app/live.ts`, `lib/webUpdate.ts` | Edit locks, live updates, updating itself | Server support |
| `app/SearchPalette.tsx`, `help/help.tsx` | Ctrl+K search, help drawer and (i) | Page tree, help documents |

**Don't take** the Themis name, temple logo, hopping-family loader or background pictures. They are that product's brand and aren't covered by its code license. Use your own logo and Mantine's `dots` loader.

## 13. Checklist

Before a page counts as done:

- [ ] Built from the kit, with no colours, sizes or corners of its own
- [ ] One filled button per area, and its label is a verb
- [ ] Looks right in Temple and Nightfall
- [ ] Works at 390 px: cards instead of a table, full-screen editor, no sideways scrolling of the page
- [ ] Empty, loading, error and no-permission states are there
- [ ] Unsaved changes ask on Escape, ✕, Cancel and Back
- [ ] Every delete is confirmed and names what it touches
- [ ] Errors stand at their fields and say what to do
- [ ] Works by keyboard; icon buttons have labels
- [ ] Unclear fields have an (i), and the page has help
- [ ] Texts are short, in sentence case and in the catalogue
