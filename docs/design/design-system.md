# Design system

The binding reference for customcode's UI: colour roles, typography, spacing and
radius, and the reusable primitives. Visual intent lives in
`design-notes.md`; this document is the concrete contract
the SPA implements.

Tokens are a homegrown two-layer system, no external theme framework. Light and
dark are **two first-class token sets**; a future named theme is just another
`[data-theme="…"]` block. Everything is system monospace.

## Token architecture

The SPA stylesheet `index.css` holds three pieces:

1. A plain `@theme` block for the one thing that is **not** theme-switchable:
   the monospace font stack, UI and terminal alike.
2. The **semantic palette**, one `:root` block per theme
   (`:root, :root[data-theme="dark"]` and `:root[data-theme="light"]`) defining
   plain custom properties (`--surface`, `--mid`, `--danger`, …). This is the
   single source of truth for colour.
3. An `@theme inline` block mapping each palette variable onto a Tailwind colour
   token (`--color-surface: var(--surface)`, …). `inline` makes the utilities
   emit `var(--surface)` directly, so redefining a role per theme re-themes every
   consumer at runtime with no class changes. All existing utilities
   (`bg-surface`, `text-mid`, `border-edge`, …) keep working unchanged.

Consume colour through the Tailwind utilities. Read the raw `var(--role)` only
where a class can't reach, inline `style` for a runtime value (model-family
accents, meter fills) or a canvas (the terminal reads them via
`getComputedStyle`).

## Colour roles

Every role's meaning, with its dark and light value. `bg-*` / `text-*` /
`border-*` name the Tailwind utility.

### Surfaces (darkest→lightest in dark; role-mapped, not inverted, in light)

| role | meaning | dark | light |
|---|---|---|---|
| `background` | app background | `#0b0d10` | `#eceff3` |
| `panel` | sidebar, inspector, status bar | `#0e1116` | `#f1f4f7` |
| `well` | input fields, code blocks (recessed) | `#0b0e12` | `#e6eaef` |
| `pane` | terminal pane body | `#0d1015` | `#f8fafc` |
| `surface` | cards, modals, pane headers (elevated) | `#12161c` | `#ffffff` |
| `raised` | secondary buttons, menus | `#151a21` | `#f4f6f9` |
| `hover` | hover fill on quiet controls | `#1a212b` | `#e5eaf0` |
| `selected` | selected / hovered list rows (sidebar) | `#141922` | `#e8edf3` |
| `header-focus` | focused terminal-pane header bg | `#232d3b` | `#dde5ee` |

Cards (`surface`) sit *above* the app background in both themes (lighter in dark,
white-above-grey in light). Light hover **darkens**, light UIs press down, not up.

### Borders

| role | meaning | dark | light |
|---|---|---|---|
| `border` | default hairline (the global `*` border colour) | `#1b212a` | `#d8dee6` |
| `edge` | stronger border: cards, inputs, buttons | `#232b35` | `#c4ccd6` |
| `edge-hover` | border on a hovered selectable card / toast | `#2e3a48` | `#aab4c1` |

### Text

`bright` / `foreground` / `mid` clear **7:1** on every content surface;
`muted` / `dim` / `faint` clear **4.5:1**.

| role | meaning | dark | light |
|---|---|---|---|
| `bright` | emphasis + interactive/input text | `#e6edf3` | `#0f141a` |
| `foreground` | default body text | `#c9d1d9` | `#1c2530` |
| `mid` | monospace values | `#aeb9c6` | `#2c3742` |
| `muted` | long-form secondary copy | `#9aa4b2` | `#4a5460` |
| `dim` | quiet controls, tertiary text | `#8d97a5` | `#545d6a` |
| `faint` | section labels, placeholders | `#838d9b` | `#5b6470` |
| `header-idle` | unfocused terminal-pane header label | `#8d97a5` | `#545d6a` |

`faint` is meaning-bearing (uppercase section labels, shortcut hints), so it is
held to 4.5:1, not decorative.

### Status + data hues

Data, presence and status hues: colour carries the meaning, and there is no
motion language. The one shape language is Agent State's diamond against Presence's
circle (design-notes.md, Agent State). Red
(`danger`) is reserved for the dead and the unusable: a process that ended, and a
Machine that cannot take work (unreachable, or reporting a failing fit-for-work
check). Never for drift, which is `attention`'s job. Light values are darkened to
hold their hue while clearing 4.5:1 contrast on light surfaces.

| role | meaning | dark | light |
|---|---|---|---|
| `attention` | drift + restart tone (sync status, banners); a blocked agent | `#e8a33d` | `#9a6a00` |
| `working` | shared origin, in-progress blue; a working agent | `#4c9eeb` | `#1a68c4` |
| `absent` | presence-off dot | `#5a6472` | `#6b7280` |
| `danger` | process death; a Machine that cannot work | `#e5766a` | `#c1362c` |
| `ok` | presence-on / success; an idle agent | `#57ab5a` | `#2e7d33` |
| `danger-hover` | danger-hover fill on glyph buttons | `#2a1518` | `#fbeae8` |

### Primary (blue action family)

| role | dark | light |
|---|---|---|
| `primary` | `#274a73` | `#2b6cb0` |
| `primary-hover` | `#2e5788` | `#245c98` |
| `primary-edge` | `#3d6fa3` | `#3f7cc0` |
| `primary-foreground` | `#dce8f5` | `#ffffff` |

### Model-family accents

`var(--family-*)`, consumed inline by the ModelBadge and usage bars. Each has a
light and a dark value tuned to ≥4.5:1 as 11px badge text on `surface`.

| role | register | dark | light |
|---|---|---|---|
| `family-fable` | violet | `#b18cff` | `#6d3fd4` |
| `family-mythos` | orchid/magenta | `#e27dd0` | `#b0348f` |
| `family-opus` | amber | `#e8a33d` | `#9a6a00` |
| `family-sonnet` | blue | `#4c9eeb` | `#1a68c4` |
| `family-haiku` | teal-green | `#63cfa0` | `#0c7a52` |
| `family-gemini` | cyan | `#5cc8e0` | `#0a7389` |
| `family-unknown` | dim grey | `#8d97a5` | `#545d6a` |

### Selection

`--selection` (`#2a4a6e` dark / `#b6d4f5` light) backs `::selection` and the
terminal's selection highlight; the selection foreground is `bright`.

## Verified contrast

The SPA script `check-contrast.mjs` computes WCAG 2.1 ratios for every
meaning-bearing text-role × surface-role pair in both themes and exits non-zero on
any miss. Run
it with `npm run contrast`. Targets: `bright`/`foreground`/`mid` ≥ 7:1;
`muted`/`dim`/`faint` and used-as-text status/family/primary-label ≥ 4.5:1;
status glyphs ≥ 3:1. **All pass.**

Worst-case text ratios over the content surfaces (`background`, `panel`,
`surface`, `well`, `pane`):

| role | target | dark | light |
|---|---|---|---|
| `bright` | 7.0 | 15.36 | 15.31 |
| `foreground` | 7.0 | 11.76 | 12.81 |
| `mid` | 7.0 | 9.12 | 10.03 |
| `muted` | 4.5 | 7.20 | 6.37 |
| `dim` | 4.5 | 6.14 | 5.52 |
| `faint` | 4.5 | 5.40 | 4.96 |

Key non-grey ratios (on `surface`; primary label on `primary`):

| role | target | dark | light |
|---|---|---|---|
| `danger` | 4.5 | 6.16 | 5.48 |
| `ok` | 4.5 | 6.38 | 5.13 |
| `attention` | 4.5 | 8.41 | 4.73 |
| `family-*` (min) | 4.5 | 6.14 | 4.73 |
| `primary-foreground` on `primary` | 4.5 | 7.31 | 5.42 |

## Typography

System monospace throughout (`--font-mono`, `--font-sans`, same stack): UI copy
and terminal alike. No webfonts. The size/tracking vocabulary in use:

| use | class |
|---|---|
| section label (uppercase key) | `text-[10px] uppercase tracking-[.08em] text-faint` |
| row value / bar figure / small control | `text-[11px]` |
| default control text (buttons, inputs) | `text-xs` (12px) |
| modal title | `text-[13px] font-semibold text-bright` |
| terminal | 12px (ghostty `fontSize: 12`) |

`font-semibold` is the only weight step; everything else is regular. Long values
`truncate` or `break-all`; they never wrap the chrome.

## Spacing + radius

One radius vocabulary:

| kind | radius | class |
|---|---|---|
| **controls**, buttons, inputs, icon buttons, command `<code>` | 6px | `rounded-md` |
| **containers**, cards, modals, menus, toasts | 8px | `rounded-lg` |
| **pills / tracks**, meter bars, status pills, scrollbar thumb | full | `rounded-full` |

Compact rhythm: rows `gap-1.5`, stacked groups `gap-3.5`, control padding
`px-3 py-1.5` (text buttons) / `px-2 py-[7px]` (inputs). Icon buttons are `18px`
square by default.

## Primitives

Live in `src/spa/components/ui/`.

### Button, `<Button variant>`

One text button, one size scale, `rounded-md`. Forwards native `<button>` props
(`type` defaults to `"button"`).

- `primary`: the committing action (filled blue).
- `secondary`: a neutral action beside it (outlined, `raised` fill). Default.
- `danger`: a destructive action (tinted-red outline).
- `quiet`: low-emphasis, link-like (no fill, no border).

### Input, `<Input error>`

The one text field: recessed `bg-well`, `edge` border → `primary-edge` on focus,
`bright` text; `error` swaps the border to `danger`. Forwards native `<input>`
props.

### Checkbox, `<Checkbox checked onChange label title? pending? disabled?>`

The one box you tick, the only `type="checkbox"` the SPA writes (remark-gfm's
inert task-list boxes in the Notebook preview are the exception). A `<label>`
wrapping a real native input made invisible across the whole label
(`absolute inset-0 opacity-0`, never `sr-only`: a 1px clip would swallow every
pointer hit, Playwright's `check()` included) — keyboard, form semantics,
`aria-label` from `label`, and any `data-testid` a test drives are untouched —
plus a painted `aria-hidden` box: 16px, `rounded-md`, `edge` border over the recessed `well`,
turning `primary-edge` + `primary` with a `primary-foreground` **✓ text glyph**
when checked. Hover reads through the label (`group/checkbox`, the pointer is
never over a 1px input); focus paints an `outline-primary-edge` off
`peer-focus-visible`. `pending` dims to 70% while a save is in flight (the value
is already optimistic), `disabled` to 60%. Coarse pointers get a 20px box, which
with the label's 4px padding is the 28px hit area a finger needs, so `className`
adjusts the label's layout, never strips its padding. Optional `children` render
beside the box as the visible label (the skill-import rows, the environment edit
line's `secret`).

### Chip, `<Chip title? testId?>`

The pill-shaped one-word fact beside a name (`deploy`, `imported`, `override`):
`rounded-full`, a `border` hairline around `text-[9px] uppercase` `faint` text.
Never clickable, a chip that acts is a `Button`; `title` carries the sentence.

### Segmented, `<Segmented options value onChange label variant? tabClassName?>`

The switch between a handful of exclusive views. A `role="tablist"` container of
`role="tab"` buttons, the live one `aria-selected`, the idle ones
`text-dim hover:text-bright`. One roving tabindex, so Tab lands on the current
choice; ←/→ move **and select** (automatic activation, switching is instant,
nothing loads). No `tabpanel` id is invented for a body that is the whole view.
`tabClassName` is how a caller makes the tabs share a full-width row (`flex-1`,
the mobile header); the control never assumes its own width. It carries no
colour: a choice is a place, not a state.
An option may carry an `icon` node, drawn before its label (the Sidebar view
switch); the label always stays, an icon never stands alone.

Two skins, one control, one keyboard:

- `pill` (default): the inline switch, for a choice sitting among other controls
  (the create modal's destination picker). A `rounded-md border border-edge
  bg-raised p-[2px]` box of `rounded-md px-2.5 py-[3px] text-[11px]` tabs, the
  live one `bg-selected text-bright`, the idle ones adding `hover:bg-hover`.
- `underline`: the skin for a switch that **is** a view's chrome, the Rucksack's
  `[config dir | environment]`. No box, `gap-5`, `pt-2 pb-[7px] text-xs` tabs,
  the live one `text-bright` under a 2px `primary-edge` rule
  (`shadow-[inset_0_-2px_0_…]`) that lands on the header's own hairline when the
  row is `items-end`.

### Menu, `<Menu x y items onClose>` + `menuAnchorOf(rect)`

The viewport-anchored menu, shared by the sidebar's context menu and the Config
Dir column head's `+` and section picker: a transparent scrim, a `rounded-lg border-edge
bg-surface` card of `role="menuitem"` rows
(`px-2.5 py-1.5 text-xs hover:bg-hover`, `danger` for a destructive one), and
three ways out, pick, click outside, Escape (claimed in the **capture** phase so
one keypress is one dismissal). Two anchors: a pointer's coordinates
(right-click) or `menuAnchorOf(button.getBoundingClientRect())`, which drops the
menu out of the control's bottom-left. `menu-position.ts` clamps the point into
the viewport with an 8px gap, pure, unit-tested, and what keeps a control near
the right edge of a 390px screen on screen. `children` render below the items as
a custom section (the sidebar's colour picker).

### IconButton, `<IconButton>`

The bare-glyph control: a single glyph, `hover:bg-hover hover:text-bright`, no
border, `rounded-md`. 18px square by default; pass `className` (e.g. `h-5 w-5`)
to size up. Re-exported from `workspace/rows.tsx`.

### CommandRow / CopyButton, `<CommandRow command label? note?>`

A one-line shell command in a recessed `well` `<code>` with a `CopyButton` that
flashes ✓ (1500ms). `label` prefixes an uppercase key (Install Guide treatment);
omit it for a bare row (Add Machine treatment).

## Patterns

- **List row**: a selectable row: `rounded-lg border border-transparent`,
  `hover:bg-selected`; when active, `border-edge bg-selected`. Trailing controls
  are `IconButton`s that fade in on `group-hover` (opacity-0 → 100).
- **Label/value (Row)**: `workspace/rows.tsx`: uppercase `faint` key left, a
  right-aligned `mid` value (`break-all`), optional trailing `IconButton`s. No
  section headers; the key *is* the header.
- **Badge (ModelBadge)**: the worded family label in a `var(--family-*)` accent,
  the raw id trailing in `dim`. Never colour alone: the
  label carries the meaning.
- **Meter (Bar / meter.tsx)**: a thin (`5px`) `rounded-full` fill over a
  `bg-well` track, its fill a `var(--ok|attention|danger)` data hue; a
  right-aligned figure always states the number in words above it.
- **Modal**: see below.

## Modal

`workspace/modal.tsx`. Props: `title`, `onClose`, `children`, `widthClass`.

- Every modal has a **header** with the title and an **always-present ✕** close
  button (`aria-label="Close"`).
- **Desktop**: a centred dialog (`rounded-lg border bg-surface`, `max-h-[85vh]`,
  `widthClass` or `w-[440px]`). Escape and an overlay click both close.
- **Mobile (< md, 900px)**: the dialog becomes a **full-screen scrollable page**,
  it fills `h-dvh`, drops the border/radius, clears the notch and home indicator
  via `--safe-area-top`/`-bottom`, pins the header at the top, and scrolls the
  content beneath. A full-screen dialog covers the overlay, so ✕ (and Escape) are
  the way out, there is no scrim to tap.

**The below-900 full-screen contract is not the Modal's alone.** Any surface that
cannot share the column takes the same shape: fill `h-dvh` from `fixed inset-0`,
pad by `var(--safe-area-top)` / `-bottom`, pin one header row carrying the one
way out, scroll only the body. The Rucksack's Config Dir editor
(`config-dir-sheet.tsx`) is the second such layer, `◂ back` where a dialog has
✕, because it is a push over the navigator rather than a dialog over the page. It
sits at `z-40`, under the drawers (`z-50`) and modals (`z-60`), so a confirmation
raised from it still lands on top.

On **coarse pointers** the same `@media` block that holds inputs at 16px (the
iOS no-zoom threshold) also holds `.cm-content` / `.cm-gutters` there: CodeMirror
edits a `contenteditable`, which the `input, textarea, select` rule never
reaches, and the Config Dir's editor is the one field on a phone you type
paragraphs into.

## Icons

Stroke-based, `currentColor`, `24` viewBox rendered at `14px` (see
`workspace/icons.tsx`). They inherit the surrounding text colour, so they theme
automatically. Single-glyph affordances (✕, ⧉, ✓, ☰, ⓘ, ◧) are text, not SVG.

## Theming

`mode ∈ {system, light, dark}` persists in `localStorage["customcode.theme"]`.
Pure logic is `workspace/theme.ts` (`normalizeMode`, `resolveTheme`, `nextMode`,
…), unit-tested. Three places replicate the same resolution and must stay in
lockstep:

1. A **pre-paint** inline script in the page shell stamps
   `data-theme` on `<html>` before first paint (no flash) and sets the initial
   browser-chrome colour.
2. `workspace/use-theme.ts` re-asserts it at runtime (`hooks/use-document-theme.ts`),
   persists changes, and, in `system` mode, re-resolves live via a `matchMedia`
   listener (`hooks/use-prefers-dark.ts`).
3. The **status-bar toggle** (`status-bar.tsx`, desktop and mobile) is one quiet
   glyph button cycling system → light → dark (◐ / ☀ / ☾), the current mode named
   on its tooltip (never glyph alone).

The **terminal** (ghostty canvas) reads the resolved `--pane` / `--foreground` /
`--selection` / `--bright` via `getComputedStyle`, and there is no re-theming a
live instance: ghostty's WASM resolves the default colours into every cell it
produces, so a plain character comes back carrying literal fg/bg RGB rather than
"default", and the only place those defaults are set is the config handed to
`new Terminal`. `renderer.setTheme` would repaint the canvas background and leave
every glyph the old colour. So the colours are bound at **creation**, and a
toggle *rebuilds* the pane (`hooks/use-terminal-viewer.ts`, `theme` in the effect's
dependencies): the server's ring-buffer replay repaints it, the same path a
reconnect already takes. The shell is untouched, it outlives the socket, so
nothing running in it sees more than a reattach.

An **Agent** in the pane has its own theme to keep in step, and asks the way any
terminal app does, `ESC ] 11 ; ?`, "what colour is your background?" (Claude
Code's `theme: "auto"` is exactly this query, falling back to *dark* when
unanswered). ghostty-web's WASM rejects OSC 10/11 outright, so
`components/terminal/osc-color.ts` answers off the raw PTY stream from the same
tokens, and, for a toggle mid-session, sends `ESC [ ? 997 ; 1|2 n` to apps that
enabled DEC private mode 2031, which re-query on their own. Without both halves,
an Agent painted its dark palette onto the light pane: white-on-white.

## Token adoption

Consumer files read `var(--…)` tokens; two sets of colour literals survive in
the `.tsx` layer, both deliberate: the per-theme fallbacks in `terminal-pane.tsx`'s
`terminalColors()`, for a document whose tokens don't resolve (tests, a stylesheet
that hasn't landed), and `sidebar.tsx`'s `PRESET_COLORS`, the per-Project hues a
user picks from, which are data rather than roles.
