# Design notes: customcode v1 UI

The design direction for the whole surface. It is **visual guidance**, not a binding
contract: implement its intent, improve where a better solution presents itself, and
record material departures here. Vocabulary is `GLOSSARY.md`'s. This file describes the UI as
it is today, with the reasoning that still binds; superseded decisions are dropped,
not archived.

## Layout

One persistent Sidebar of Projects (Machines below them, the Rucksack and the global
Notebook as singleton entries; see "Sidebar views" for the By Machine view), one Session filling everything else, the Inspector on
the right. No tabs inside a Session: splits keep every Terminal visible at once, which
is the point of a monitoring surface.

Both side panels are always present on desktop, each user-resizable (drag the inner
edge, double-click to reset, width persisted per browser via
`hooks/use-panel-width.ts` + `PanelResizeHandle`). There is no collapse-to-rail fold (see Considered & rejected).

The bottom status bar carries the sidebar view switch bottom-left on desktop (see
"Sidebar views") and the condensed ⌘ shortcut strip (clickable, opening a full shortcuts modal
with every binding and the rule that ⌃ chords always go to the shell, and the version
at its foot; see "Version & the mark").

### Sidebar views

The Sidebar has two views, switched by a two-option segmented control (icon plus
short label). On desktop it sits bottom-left in the status bar, where the identity
used to sit. On mobile it sits in the Sidebar drawer's foot, full width above
Rucksack and Notebook: the drawer and its scrim cover the status bar, so a switch
there could not be seen beside the list it changes. The icons contrast the two
shapes: Split is two flat blocks of lines, By Machine is lines indented under a
header.

- **Split**: Projects, then Machines, two sections with their own + buttons.
- **By Machine**: each Machine row is a group header with its Projects indented
  below it. The header is the ordinary Machine row (click opens Machine setup, ⋯
  menu, colour, OS-updates marker, connection dot). Machines sort by name, Projects
  inside a group pinned first, then by name. A Machine without Projects still shows
  as a header, so its setup and menu stay reachable. Projects whose Machine is gone
  sit in a last group, "No Machine". One "Machines" header carries + Add Machine;
  New Project lives in each Machine's ⋯ menu as "New Project…", with that Machine
  preselected. No Machines at all shows the Enroll a Machine button, plus the "No
  Machine" group if any Project needs it. Groups do not collapse (see Panel
  collapse-to-rail).

Rucksack and Notebook stay at the bottom in both views. The choice is per browser
(localStorage), never on the server, and has no keyboard shortcut. Grouping by
Machine is allowed because it is derived from a fact the Project already has;
user-made folders stay rejected (see Considered & rejected).

### Inspector

Header-less key-left/value-right rows, all in collapsible sections: **project**
(collapsed by default; the name rides the header so it reads either way, and a
`dir` row whose ⓘ opens the spawn info modal), then `machine`, `editor tunnel`, `git`, `github`,
`parcels`, `claude`, flat, border-separated, equal visual weight, collapsed state
persisted per section.

- **machine**: `connection` (state + live RTT; disconnected adds "last seen"),
  `outpost` (a state, `current` / `outdated` / `—`, compared by script hash, with the
  ↑ Upgrade button behind a confirm that is honest about shells dying), one
  `config dir · <harness>` row per Harness (the applies fail independently:
  `current` / `failed · <error>` inline and wrapping / amber `not applied yet` /
  `—`, deliberately **no affordance**, recovery is a reconnect, and a
  retry button would be an affordance for waiting), and the fit-for-work checks, one CLI per Harness (`claude` / `pi` /
  `opencode` / `codex` / `agy`, each row labelled with the binary to install, which for Antigravity is not the Harness key; detected CLI version, dim `not installed`, dim `—` when
  unknown; each ⓘ opens a copy-paste install guide). A quiet amber `n/total`
  rollup (the total moves with the Harness set) on the section
  header counts failing checks of a *connected* Outpost; `—` never contributes
  (absence of knowledge is not drift). The section wears a **status accent**: red when
  this Machine cannot work (disconnected, or connected with a probed-and-absent CLI or
  a failed Config Dir apply), amber when its Outpost is outdated, red winning when both
  apply. A `pending` Config Dir stays accent-free, so a normal enroll never flashes
  red, and so does an unreported one.
  `gh` is not a fit-for-work check: it has no row, no install guide and no part in
  the rollup or the accent, because only the pull-request part of repo status needs it.
- **git** and **github**: repo status. A Machine without `gh` gets one dim hint in the
  github section, "pull requests need gh" with a link to cli.github.com, and nothing
  else warns about it; a signed-out `gh` shows nothing there. When an
  outdated Outpost does not answer, both sections read dim `upgrade the Outpost`,
  never an error.
- **editor tunnel**: its own section under `machine`, because a state, a name, an
  error and up to three buttons crowd one row. The header carries the state word
  (dim `off`, dim `no report yet` while the Outpost has not spoken, `installing…`,
  amber `awaiting login`, green `running`, red `failed`), so a collapsed section
  still answers. The body: `name` (selectable), `login` with the device code
  (selectable) and github.com/login/device as a link while awaiting login (the one
  moment the user must act, never behind navigation), the failure's own words as a
  wrapping line, then the buttons on their own right-aligned line. `enable` while
  off; `disable` whenever enabled; `retry` beside it while an enabled tunnel reads
  `failed` or `off` (it posts the same enable, so a fresh device code); `restart`
  first while it reads `running` or `failed`: it re-installs the service under the
  same name and keeps the login, so no device code, and it stays on offer while
  `running` because a live process can still be unreachable from VS Code ("could
  not find tunnel"). Every control is inert while disconnected.
  **The download is disclosed where it is triggered**: while `enable` is on offer, a
  line above the buttons says that enabling downloads Microsoft's `code` CLI to the
  Machine from update.code.visualstudio.com and asks for one GitHub login, and links
  `docs/what-leaves-your-machines.md`. It is plain text in the section, not the
  button's tooltip and not a confirm dialog: a tooltip is invisible on touch and
  before a hover, and a dialog would put the sentence after the first click. It
  renders inside the shared rows, so the Inspector, the dashboard's `editor` section
  and checklist step 4 all carry it, also while the Outpost is disconnected and the
  button is inert. It goes away once the tunnel is enabled; `retry` repeats a choice
  already made and shows no second notice.
- **claude**: the focused Terminal's plan limits and nothing else, as **WindowBar**s (5-hour and 7-day windows with
  reset times, shown only when reported, the weekly window appears here only, never
  in the in-terminal status line), after them one bar per model-scoped weekly limit
  the reporter found (`Fable limit`, labelled with the name the usage endpoint gives
  it). A report carrying no limit at all (an Agent on an API key) reads "No limits
  reported." The model's full id, the effort and the context fill are the mini
  strip's; no **last report** age is drawn anywhere. Renders only when the
  Session has open Terminals. A Terminal that has reported nothing reads "No
  Telemetry yet.", one honest empty state, and the same one a Terminal running an
  agent with no reporter (`pi`) gets. The section's title names the Agent
  that reported last (`claude` or `antigravity`) and reads `agent` while nothing
  has reported, so an empty section never claims an Agent; its collapse state and
  layout are one section's, whoever reports. One fact survives collapse, in the header: the compact ModelBadge, the model's family
  in its colour. The section carries no
  context fill: that reading lives in the mini strip only, in the eye line under the
  terminals, so the panel is left to the limits.
- **parcels**: Project-scoped (a Parcel outlives the Terminal that sent it and its
  Machine going dark), one row per waiting Parcel, newest first, `filename · size ·
  age`, count on the header. Each row is a plain anchor at the session-authenticated
  attachment endpoint (nothing downloads on its own); the ✕ beside it is a sibling,
  never nested, so a dismiss can't also collect. A Markdown Parcel is a row like any
  other and downloads as its `.md` source: the server renders no PDF.

A section **accent** (a 10% background wash plus a 2px inset left spine) is one
affordance every section could wear, but what earns it is each section's own business:
the claude section's hangs on the reported model family, the machine section's on
health. That is deliberate. A single panel-wide rule would have to rank a model hue
against a disconnected Outpost, and the two say nothing about each other. The accent
sits on the section wrapper, so it reads folded as well as open, which is the point:
the sections most worth accenting are the ones the user has collapsed.

A bar's track stays empty; the context bar's dumbzones (120k/180k, statusline-matching
colours) are hairline ticks only. On a washed surface a bar can only be delimited by
its own fill and hairlines: a wash faint enough to stay background dissolves the
track's edge, and on wide context windows tinted zones compress into slivers.

### Mini strip

A one-line strip at the bottom of the Session zone, directly under the terminals
(above the mobile key bar on mobile), on every viewport, a fixture, not a mobile
fallback. It spans the terminal column and ends where the Inspector begins, because
its facts are Terminal-scoped. v1 carries three minis in Inspector order: **git**
(current branch), **github** (PR number + checks indicator), **claude** (the
model's full id as reported, in its family colour, the effort, a one-line context bar,
counts like `20k / 200k · 8%`; the id is the part that truncates when the strip is
narrow, so the counts always stay readable). Adjacent minis are
parted by a hairline in the `border` token, drawn only between rendered minis.

Rules that bind:

- **Nothing is derived twice.** The strip renders the same exported helpers the
  Inspector section headers render (`headerBranch`, `checksIndicator`, `ModelBadge`),
  so strip and panel can never disagree. Context fill (`contextReading`,
  `InlineContextBar`), the model's full id and the effort are readings the strip owns
  alone: the panel's agent section states the limits only.
- **Silence is stated by content, never by view.** All content decisions live in one
  pure module (`workspace/mini-strip-logic.ts`, sibling vitest) returning descriptor
  lists; an empty list renders zero height. No Project, a full-width view, no repo, no
  Telemetry: each falls silent by that rule, and the JSX never names a view.
- **Display-only.** No click handlers, no persisted state, nothing to collapse.
- A mini is a general contract: any Inspector section (or the Notebook) can supply one
  later through the same descriptor list.

## Presence

Presence is about the shell, not the agent; what the agent reports is Agent State,
below. The signal surface is minimal:

- **Sidebar presence dot**: filled ● (muted green) when the Project has at least one
  shell running right now, hollow ○ otherwise, read from the hub's live picture.
  Ended-but-respawnable panes and unreachable Machines read hollow: the dot answers
  "is a shell running there", not "could one be".
- **No last report age.** The statusline still POSTs on a timer while a session
  idles and the poll still carries `last_seen_at`, but the claude section no longer
  draws the age: the section is the limits' alone, so a reporter that went quiet is
  not visible in the UI.

**Red stays reserved for process death (exited), never presence.**

## Agent State

What an agent reports about itself (spec 9.1) is drawn as a diamond, so it never reads
as the Presence circle: the circle answers "is a shell running there", the diamond
"what does the agent in it say".

| state | glyph | colour | title |
|---|---|---|---|
| working | ◆ | `working` | Agent working |
| blocked | ◆ | `attention` | Agent blocked |
| idle | ◇ | `ok` | Agent idle |
| none | nothing | | |

- **On a Terminal's tab** (the pane header, and the docked title bar of a minified
  pane): the mark follows the label. A Terminal with none has no mark and no reserved
  space, so its tab is the tab from before Agent State existed.
- **On the Presence dot**: the Project's rolled-up state replaces the filled circle,
  in both sidebar views. The server rolls up (blocked over working, working over
  idle); the browser draws the one value it gets. A Project with none keeps the
  filled circle, and a Project with no running shell keeps the hollow one whatever
  the poll says about its agents.
- **Hollow means nothing is asked of anyone**: the idle diamond is hollow like the
  absent circle, the two filled diamonds are the agent at work and the agent waiting
  for the user. Blocked and working differ by colour only, amber against blue, a pair
  that stays apart under the common colour vision deficiencies; the title and the
  `aria-label` carry the word.
- **No motion.** A working agent does not spin or pulse: several Terminals working at
  once would turn the sidebar into the thing being watched.
- **Blocked is amber, not red.** Red stays reserved for the dead and the unusable; a
  blocked agent is alive and waits for an answer.
- **The blocked kind is not drawn**, no count goes into the tab title and nothing
  notifies (spec 9.1).
- **A short blocked is shown, not damped.** Antigravity reports blocked for about
  30 ms at start. The browser draws what a status poll carries and holds nothing
  back, so a poll that lands inside that window shows blocked until the next poll.
  Damping would need a timer between the Harness's report and the display, which
  would also delay every real blocked.
- **A short state can also be missed.** A state that begins and ends between two
  polls is never drawn: a turn of under a second passed without working on the tab
  in the live check. The same rule, read the other way.

## Focus & splits

Exactly one Terminal is focused: accent ring + full brightness, siblings dimmed:
two redundant cues, because misdirected keystrokes into an agent are expensive. Click
a pane to focus it. Focus is two-fold: the *selected* pane (where a Notebook prompt
inserts, what the Inspector describes) always wears the ring; the ring's *strength*
tracks real DOM focus, fading to half when keyboard focus has wandered off, the
honest answer to "am I in the terminal or not".

The ring is drawn on an overlay `div` above the pane, not on the pane's own box: an
inset ring is a box-shadow, and the header's opaque wash paints over it. The overlay
also sits above the dividers, so a lit pane reads as one hairline.

**Split model: a general split tree.** The focused pane splits into an arbitrary
recursive tree, vertical (⌘D) or horizontal (⇧⌘D), each divider draggable, no pane
cap. The arrangement persists server-side per Session (`Session.layout`), so a fresh
tab restores the exact tree, sizes, and running Terminals.

| binding | action |
|---|---|
| ⌘D | split vertical |
| ⇧⌘D | split horizontal (⊟ on the title bar too, the split a pointer reaches for) |
| ⌘O | open the Project in local VS Code over the Machine's Editor Tunnel (see below) |
| Esc | leave the machine or rucksack view |

Closing a pane (✕), minifying it (↧) and the Notebook (status-bar toggle) have no
bindings: a bare-⌥ chord is too easy to hit by accident, and each already has a
visible control.

**⌃ belongs to the terminal, ⌘ to the UI, no exceptions.** The workspace intercepts no
⌃ chord: ⌃D, ⌃B, ⌃1…9 all reach the PTY. There are no ⌃ aliases for ⌘ bindings:
every one would be a chord some shell owns, and a terminal surface cannot be
*sometimes* transparent. Consequences accepted: project switching has no binding
(⌘1…9 is swallowed by the Safari dock app; the sidebar is one click) and focus
movement has no binding (Safari claims ⌘⌥ arrows; clicking a pane is how focus moves).
⌥ is nobody's binding either, so ⌥ arrows reach the shell for word-wise movement.
The status bar's shortcut strip and modal pay back the lost discoverability.

**Minify**: ↧ collapses a pane to its title bar, docked in a strip; remaining panes
reflow. Clicking the bar restores the Terminal to exactly the slot it left, minify is
a presentation flag on the pane (`PaneNode.minified`), not a structural edit, so
restore and persistence come free and a docked Terminal keeps running. There are two
strips, top and bottom; a docked bar joins the one matching the pane's vertical center
in the tree (> 0.5 → bottom; derived per render, never stored). Focus never rests on a
docked pane (its Terminal is invisible; keystrokes must not land off-screen), so
minifying the focused pane hands focus to the first visible pane.
Double-clicking a Terminal title or empty header space expands it and minimizes
all other Terminals in the Session with one layout save. Header action icons keep
their existing actions. This is a shortcut for manual minimization, with no mode,
saved layout or restore toggle. A docked header delays pointer single-click restore
by 400 ms so it stays under the pointer for a double-click; keyboard activation is
immediate.

Every pane minified is a legal state. A docked bar offers no split buttons (no body to
divide).

**⌘O** opens the selected Project in local desktop VS Code over its Machine's
**Editor Tunnel** (GLOSSARY.md): `vscode://vscode-remote/tunnel+<name>/<absolute-path>`,
the live working tree, not GitHub's pushed state. The tunnel name comes from the
status poll (the server computed it at enable time; the browser never recomputes it).
The absolute path comes from the Machine: a Project's remote directory may be
tilde-relative, so the folder is addressed with the expanded directory the Outpost
reports on the repo reading, which the poll already carries while that Project's view
is on screen. Until the first reading lands (and on a Machine whose Outpost is too old
to report it), ⌘O emits the authority-only URI and VS Code opens on the Machine with
no folder, never on the wrong one.

The decision is one pure function (`workspace/editor-tunnel.ts`, unit-tested), in
order: not linked to a Machine, or no tunnel enabled → a modal naming why with the
path to the enable action; awaiting login → the same modal carrying the device code
and its URL, so the shortcut itself walks the user to a working tunnel; a **connected**
Machine reporting installing, failed or off → the modal with the Machine's own words,
naming the controls that recover it (restart or retry, since the tunnel is enabled); otherwise
open the URI, **optimistically**: a silent Machine, an unknown state and every
**disconnected** Machine whose tunnel is enabled all open, because the tunnel is a
service that outlives its Outpost. The connection state is what makes those three refusals safe: the server
keeps the last report after a disconnect, so without it a Machine that went dark
mid-install would refuse ⌘O forever on a report nobody can refresh. Exactly one of
a URI and a modal, never both, never neither: a dead shortcut never fails silently.

The modal is **live**, not a snapshot: it re-reads the same status poll every tick,
so a fresh device code, an `installing` and finally a `running` land in the open
dialog. When the tunnel comes up under it, the modal offers **Open** rather than
jumping on its own: the ⌘O flow ends the way it began, on a click of the user's
(and a protocol handler fired without a gesture is the kind of surprise a dialog
should not spring). ⌘O while that modal stands re-asks the question instead of being
swallowed, so the shortcut opens the tunnel the moment it is up either way.
The other editor affordances are the three tunnel surfaces above (the Inspector
row, the dashboard's `editor` section, checklist step 4); the github section has none.

## Notebook

A dedicated column between the Session zone and the Inspector, its sole desktop
home; the Inspector stays pure telemetry/infrastructure. Hidden by default (terminals
keep the space), toggled per browser by the status-bar toggle; open state and width
persist. On mobile it is the
third slide-over drawer. The global notebook's management home is its own full-screen
view, a singleton sidebar entry beside the Rucksack.

- **Two scopes, always both**: the Project's items, then a Global section beneath,
  server ordering within each: todos in the scope's saved order, notes and prompts
  newest-first.
- **Todos are a quick-add checklist**: one always-visible input, a line + Enter
  creates a title-only todo; done items stay struck-through until deleted.
- **Todos drag into order, with nothing to grab**: the whole row is the drag
  surface (native HTML5 drag, no library) apart from the checkbox and the
  copy/edit/delete cluster, and a row at rest looks exactly as it did — no handle,
  no icon, no cursor treatment. The list rearranging under the pointer is the only
  feedback; the drop saves once and a failed save falls back to the server's order
  with a toast. A drop where the todo started writes nothing. Order is per scope,
  open and done todos sort together, and it survives a reload. A todo row shows
  its title and nothing else: there is no inline body disclosure, bodies are read
  through copy and edit.
- **Notes/prompts open a plain-textarea editor** (byte-canonical, never transformed)
  with a Write/Preview toggle (`react-markdown` + `remark-gfm`; bare URLs autolink).
  No WYSIWYG, no editor library. A full-replace PUT edits type/title/body together.
- **A long preview scrolls with the modal, not inside itself**: the preview box keeps
  its natural height in normal flow, so the dialog's own content wrapper stays the one
  scrolling area and Cancel/Save follow the preview instead of being covered by it. No
  nested preview scrollbar, no sticky footer.
- **Prompt insert, no auto-submit**: clicking insert types the body into the focused
  Terminal without a trailing return (the file-drop no-Enter rule; the user is
  composing). No-ops with a toast when nothing is focused.
- **Copy on every item**; edit/delete per item; a type badge per type.
- **Live push is the soul**: a push-only WebSocket at `ws/notebook/` announces every
  write with `{project_id}` (null = global); the SPA invalidates the matching
  react-query cache, so an Agent-written item appears with no user interaction.

## Empty / zero-Terminal Session

A Session starts with no Terminals and closing the last pane is allowed, a
zero-Terminal Session is a legal, stable state showing an **Open a Terminal**
call-to-action. There is no "keep at least one Terminal" guard. **Empty states are
just the button**: no explainer copy above a call-to-action whose label already says
everything; help text appears only where it earns its place (e.g. a failure's real
stderr).

**One next action at a time.** A fresh install is led by its empty states, not by a
wizard, and each state names exactly one action: with no Machine the Sidebar and the
main area both show **Enroll a Machine** and nothing about Projects; with a Machine
and no Project they show **Add a Project**; a Project with no Terminal shows **Open a
Terminal**. The Sidebar's header + buttons stay, as the way to add a second one. Until
the Machine list has loaded the main area shows no button, so the first paint never
names the wrong step.

**A next action the server would refuse waits, and says what it waits for.** Right
after a Machine connects its Config Dirs are still being applied, and the server
refuses a Terminal until they landed. The button stays where it is, disabled, with one
dim line above it, so the next step is still named and nothing moves when it becomes
available:

- applies pending: the mark spinner and "`<machine>` is applying its config";
- applies pending behind an outdated Outpost (nothing is applied until it is upgraded):
  "`<machine>`'s Outpost is outdated. Its config applies once it is upgraded on the
  Machine's page.";
- an apply failed: the server's own sentence with the Harness and its error, in
  `danger`.

A pane's split button is disabled in the same states with that line as its title, and
the split shortcut shows it as a toast. The state is the server's verdict (`fitness`
on the Machine and in the status poll), never derived in the browser. This is the one
place an empty state carries copy above its button: the label alone cannot say why it
does not react.

## File drops

A file dragged or ⌘V-pasted onto a pane is uploaded to the server, fetched by the
Machine's Outpost, and its landed path typed into that pane so the Agent can `Read`
it.

- **The drop target is the pane, not the window**: a multi-split Session sends the
  file to exactly the pane you dropped on. Drag-over shows the focus-ring highlight
  plus "drop to send to `<machine>`".
- **Path, then a single space: never Enter.** The user is composing a message; a
  drop must never auto-submit. Multiple files chain their paths on one line. The
  upload is accepted (202 + drop id) before the Machine has the file; the *server*
  types the path when the Outpost reports it landed, the SPA only watches the id
  settle and refocuses the pane.
- **⌘V pastes files too**: a clipboard with files routes through the same upload path;
  plain text flows to the PTY untouched. A pasted screenshot Blob has no filename, so
  one is synthesized (`pasted-image.png`).
- **Feedback is a toast**: uploading on drop; oversize (25 MB/file, pre-checked),
  refused (Machine disconnected), or a failed fetch is an error toast with the real
  error. One bad file never strands a batch.

The remote filename is server-generated and inert (timestamp, short unique suffix,
sanitized lowercase basename), so screenshot names come out prompt-safe.

## Edge / system states

- **Terminal exited**: dead pane, centered card with exit code and one-click Respawn.
- **Spawn failed**: same card shape with the Outpost's real error verbatim and Retry.
- **Machine unreachable**: pane dims under a one-line amber banner ("machine
  unreachable — shell may still be running"), clearing on reconnect. A banner, never a
  dead card: nothing died, and the honest claim is "can't see it", not "gone".
- **Reconnecting**: transient pane overlay after a network blip; auto-resync.
- **No Projects yet**: "Add a Project" call-to-action, button only; "Enroll a
  Machine" instead while there is no Machine.
- **Plain http**: on a page the browser does not treat as a secure context (plain
  http on anything but localhost) a one-line amber strip sits above the whole shell:
  "Copy is unavailable: this page is served over plain http, and browsers allow
  clipboard access only over https or on localhost." It has the unreachable banner's
  colours, because both say "this works less well right now", and it carries no close
  button and no remembered dismissal: the cause lasts as long as the URL does, and a
  copy that silently does nothing is the worse surprise. The test is the browser's
  own `isSecureContext`, so the strip and the clipboard can never disagree; no server
  field feeds it. It sits in the layout flow, never over content, so it costs one
  line of height (more when it wraps on a phone) and hides nothing. The text names
  the protocol and the browser rule, never a network product.

## Mobile

The same workspace from a phone (iOS Safari standalone). Desktop is
unchanged: everything lives under the shared `md` boundary (`<900px`,
`workspace/breakpoints.ts`, `useMaxWidth`). The boundary sits above one third of a
2560px screen (853px), so a window tiled to that third gets the mobile layout too.

- **Panels become slide-over drawers**: Sidebar left; Inspector and Notebook right,
  over a scrim, one open at a time (a single `openDrawer` value). ~85vw capped ~360px;
  desktop widths ignored, resize handles hidden.
- **The status bar becomes the touch control strip**: ☰ left, the theme, Notebook and ⓘ toggles right, safe-area insets respected.
- **The on-screen keyboard never hides the Terminal**: `100dvh` +
  `interactive-widget=resizes-content`, with `useShellHeight` as the iOS fallback
  (sizes the shell to `visualViewport.height`, which does shrink with the keyboard).
  While the keyboard is open the status bar drops its home-indicator padding, since
  the keyboard covers the home indicator.
- **The home-screen app starts below an opaque status bar**:
  `apple-mobile-web-app-status-bar-style` is `default`. With `black-translucent`,
  iOS 26 lays a frosted band over the top of the page that no CSS removes, and WebKit
  launched the viewport short by the top inset (bug #237961), which needed a
  screen-height floor. Below an opaque bar the viewport is the real one, so neither
  workaround exists. iOS reads the style only when the app is added to the home
  screen; an existing install keeps the old one until it is removed and added again.
  The bar takes its colour from `theme-color`: one tag per OS scheme, overridden by
  the user's theme choice, and no `theme_color` in the manifest, which iOS reads once
  at install and would pin the bar dark.
- **A terminal key bar supplies what iOS lacks**: Esc, Tab, sticky Ctrl (tap, then
  the next character is remapped to its control byte), arrows, `/clear` (typed, not submitted), Paste and Enter last; the caps share the bar's width so all fit on an iPhone. While Ctrl is
  armed, `^C` and `^S` caps appear beside it and send directly. Caps act on
  `pointerdown` + `preventDefault`, `tabIndex=-1`, so the keyboard stays up; if focus
  had left the Terminal, the release re-focuses it (only the up edge of a touch may
  raise the keyboard). Holding Paste opens a compact floating text panel (one bar, three lines) to type or
  dictate into, then pastes it, optionally followed by Enter. It has no scrim and
  drags by its header, so the Terminal behind stays visible and scrollable. Paste
  reads the clipboard in the tap gesture; an iOS screenshot is `image/png` only, so
  images route through the file-drop path while text goes to bracketed paste.
- **The mini strip sits above the key bar**: the one place a phone reads branch,
  checks and context fill without summoning a drawer.
- **Touch drags the scrollback, a flick keeps it going**: drag wired to
  `Terminal.scrollLines` (ghostty-web only scrolls on wheel), movement threshold keeps
  a tap a tap, fling decays through a rAF loop, `touch-action: none` on the canvas.
- **Scroll wins over streaming output**: a wrapper around `write` suppresses
  ghostty-web's snap-to-bottom while scrolled up and re-pins the viewport
  (compensating scrollback growth), so reading history under live output works. At
  the live bottom (and in the alternate screen) it is a pass-through.
- **The scrollbar lives in the gutter**: ghostty-web draws its scrollbar on the
  canvas, over the rightmost cells; it is replaced by a DOM overlay at the pane's true
  edge, driven by ghostty's own render callback. Desktop too.
- **Coarse-pointer affordances**: row `⋯` menus always visible, 32–40px tap targets,
  ≥16px inputs (no iOS focus zoom), `touch-action: manipulation`. All scoped to
  `@media (pointer: coarse)`.
- **The shell pads for the status bar**: the top inset is `padding-top`, not a
  margin, so the background still paints behind the notch. The mini strip has no
  bottom inset, because the status bar below it owns the home-indicator one.
- **A solid strip covers the top inset on touch devices**: iOS 26 blurs content under
  the status bar unless a fixed, full-width, solid box sits at the top edge. A
  `body::before` in the background colour is that box. WebKit hit-tests 4px below the
  inset, so the box and the shell's top padding (`--shell-top`) reach 12px past the
  inset, and only where there is one. It keeps
  pointer events and has no `backdrop-filter`, because WebKit's hit test skips either.
  An open drawer is narrower than the 90% WebKit asks for, so the blur returns there.

## Version & the mark

customcode's identity is the name plus the mark **◧** (U+25E7), there is no logo. The
version is the running release number, shown at the foot of the shortcuts modal as
`◧ customcode <version>`, **the only version string in the product**. The number is a
link to the releases page, opened in a new tab: the server never checks for updates,
so the link is how a user finds out whether a newer release exists. It left the status bar to make room for the sidebar
view switch: it is read when checking a deploy, not glanced at. Every per-Machine row shows a *state* instead (`outpost`: script-hash
comparison; `config dir`: content-hash attestation), because parallel version strings
asked the user to compare them, and most deploys turned rows orange over
byte-identical content. The favicon renders ◧ as text; loading states cycle the
square-fill glyphs ◧ ◩ ◨ ◪ (`MarkSpinner`), the brand is the spinner.

The spawn info modal (project section's ⓘ) shows exactly what a new Terminal's
`spawn` message sends, dir, env, shell, composed server-side by the same code as the
real spawn (the terminal token as a placeholder). What the modal shows is what runs.

## Machines & the Outpost surface

There is no ssh in the UI: no user/host/port fields, no command-line sync modal, no
"restarts kill terminals" ritual.

- **Machines live in the sidebar**, below Projects in the Split view, as group headers in the By Machine view. Each row: connection dot (●
  socket live / ○ not, same glyphs as presence, different fact, the title says which)
  plus name. Clicking opens the Machine's own full-width view: the setup checklist
  before enrollment, the dashboard after. The ⋯ menu carries New Project…, Setup & enroll… and
  Remove Machine… (the 409 while Projects still point at it shown verbatim).
- **The remove dialog decides what happens on the Machine.** Connected: a checkbox
  "Also uninstall the Outpost on this Machine", on by default; the dialog closes once
  the server says the message went out. Not connected, or the message could not be
  sent after all: the row is removed and the dialog stays, now titled "Machine
  removed", with the uninstall command to copy. The command comes from the server's
  answer, never from the browser.
- **OS updates are a tip, not a row.** A Machine with pending updates or a needed
  reboot shows one `tip` line in the Inspector's machine section and the dashboard's
  status section, in `attention`: the facts only, e.g. "12 updates pending · Reboot
  needed (linux-image-6.8.0-45, libc6)". The same Machine gets an `attention` ⚠ beside
  it in the sidebar row and the Inspector's machine header, with the tip as its title.
  No command is offered: customcode holds no opinion on how a Machine is updated. A
  Machine without apt, one with nothing to do and a disconnected one show nothing at
  all; the line's title says the count comes from the Machine's last `apt update`.
- **Add Machine is a checklist, not a wizard** (all steps visible, no forced sequence,
  because half the ritual runs in a shell on the new host): 1 · install the outpost →
  the copyable one-liner (token single-use, 15-minute expiry, "mint a new one"
  link); 2 · live dial-home state (flips to "connected ✓ · rtt" off the status poll)
  plus the linger hint; 3 · the config dirs, one row per Harness, each going green
  on its own (a connecting Outpost reconciles, no button); 4 · the **editor tunnel, optional and last**, because
  nothing else on the checklist waits for it and skipping it costs nothing. It is the
  Inspector's tunnel row plus a caption: inert before the dial home (the same dim
  "waiting for the outpost to dial home" + spinner step 2 wears, the enable disabled
  because there is no Outpost to send it to), then `off` with an inline `enable`,
  then the states as they arrive, then a green `done ✓ · ⌘O opens a Project on this
  Machine in your own VS Code` once it runs.
- **The enrolled Machine's dashboard carries an `editor` section** of its own, under
  `status` and above `projects`: the same tunnel rows (state, name, and the
  `enable`/`restart`/`retry`/`disable` controls)
  with a line on what the tunnel is and what disabling removes. Setup and teardown
  live where the Machine's other setup lives, not only in the Inspector.
- **The tunnel's state renders in three places** — the checklist step, the dashboard's
  editor section, the Inspector's editor tunnel section — from one derivation, so they cannot
  disagree. The **device code and its verification URL render wherever the state
  renders**: the one moment the user must act is never behind navigation.
- **The copyable commands are written for the Machine they run on**: the automatic
  updates fix starts its first run with `--no-block`, because upgrading systemd
  drops the D-Bus connection a blocking start waits on. The install guide's npm
  lines use `-g --prefix ~/.local`, never a bare `-g`: a distro node's global prefix
  is root-owned (EACCES), and `~/.local/bin` is on the Outpost's probe path.
  Antigravity gets no npm line, since upstream publishes no npm package for its CLI.
- **Pre-link limbo is first-class**: an unlinked Project shows "was: `user@host:22`"
  (its `enrollment_hint`), a Link Machine call-to-action, and a picker modal that
  offers Add Machine when there is nothing to link to.
- **New Project = name + Machine + dir**; the Machine select defaults to the selected
  Project's Machine; with zero Machines it hands over to Add Machine.
- **A Machine removed elsewhere is a dead end**: once the list has loaded, a selected
  Machine that is no longer in it shows `MachineGone`, never the "New Machine"
  checklist, whose Create would mint an unrelated Machine.

## The Rucksack

The one bag carried onto Machines, a singleton, a third top-level thing beside
Projects and Machines. A sidebar row below the Machines section, on the peer tier it
shares with the global Notebook, with **no presence dot** (a settings surface, not a live thing). Env lives
inside the bag: there is no separate Environment editor.

### One header, two tabs

The bag is **one place with two halves**: a `config dir` tab and an `environment`
tab under one header. The header is two rows. First the title sharing a line with
the filter field, right-aligned at 240px on desktop and taking the rest of the row
on mobile, vertically centred on the title; then the tabs (`Segmented`, `underline`
skin) alone, last in the column so the live tab's rule lands on the header's own
hairline. The chosen tab is persisted
(`customcode.rucksack.zone`, Config Dir by default, and a slot still holding the
half's old name `carry-on` reads as `environment`).

- **The filter is one field, on the title row.** It narrows whichever half is shown and
  means the same thing on both: fewer of the things you edit. Config dir matches the
  full path; environment matches a variable's name and its value, so a host is as
  findable as a key. The text lives in the view, so
  switching tabs carries the query across. Escape clears a non-empty filter first;
  the second Escape is the view's (`data-escape-exit`).
- **No prose in the chrome.** No lede paragraph, no explanatory sub-line in either
  half, and no ⓘ. The rows themselves carry the facts (`imported`, `deploy`), each
  with a sentence in its title.
- **No counts and no byte sizes anywhere in the view.** Not on a band heading, not on
  a skill row, not in the editor's status bar, not under a table column. The
  Rucksack is a working surface, and a number nobody acts on is a number in the way.
  The confirm dialogs keep theirs: there the count *is* the blast radius.
- **The config-dir half is hidden, never unmounted**, when the environment tab is
  live: an unsaved draft, the tree's expansion and its scroll position all live in
  that subtree, and a tab that discarded them would be the most dangerous control on
  the page.

Inside the config dir tab, **four columns**, left to right:

- **shared**: the SHARED section's own tree, with the sources foot under it;
- **one Harness**, picked from a control in that column's head, one entry per
  Harness the store carries: that Harness's own section, and nothing it merely
  inherits;
- **result**: the tree that Harness's Machine actually receives — the server's
  resolved listing, labelled in the head with the path it lands at on a Machine
  (`~/.customcode/claude`, served from the Harness facts, never re-typed);
- the **editor**, `flex-1`, chrome on `surface`, code on the recessed `well`.

Each tree column sits on `panel` with a 34px head (a 3px accent pill, the title,
the column's own controls), scrolls on its own, and is resizable on the
`usePanelWidth` seam; the editor takes what is left. **Two layouts, nothing
between**: below the wide breakpoint (1152) the whole Config Dir is
mobile — one column whose head carries a **section picker** (the harness
picker extended with the shared option), the **result as a pushed view** over
a picked harness (a result button beside the picker opens it; its head is
`◂ back`, the green pill, the `result` label and the Machine landing path),
and the editor as the full-screen layer. When in doubt, a width gets the
mobile treatment (see Responsive modes).

### Colour is origin

Every folder and file glyph is coloured by the **section its bytes come from**:
blue (`--working`) for SHARED, amber (`--attention`) for a Harness's own section.
The shared and harness columns are monochrome by construction; the result column
is where the rule earns its keep, because a row there keeps the colour of the
section the payload resolved it from — an override reads as an amber row among
blue ones with no words spent, and **an overridden shared file is simply absent**
from the result, because the column is what ships. A result directory turns amber
only when everything beneath it came from the harness section. The result head's
pill is green (`--ok`), the one place green appears, because the result is neither
section but what they resolve to. The selected row's rail takes its origin's
colour too.

### Columns

Every decision lives in `config-dir-nav.ts` (own vitest); `config-dir-column.tsx`
is the DOM.

- **A file is identified by (section, path), never by path alone**
  (`config-section.ts`, `entryKey` → `shared:CLAUDE.md`). The shared and harness
  columns key their rows (folds, drafts, row refs, test ids
  `config-dir-entry-shared:CLAUDE.md`) by exactly that pair; the result column is
  computed, so its rows are keyed by the column's own name
  (`result:CLAUDE.md`) and switching the picked Harness redraws the tree without
  inventing a second identity per Harness. Acting on a result row acts on the
  store row its bytes resolved from.
- **The result column is fed by the server's resolved listing**, the same walk
  that packs the payload tar, joined back to the store rows it names — so the
  column can never name a file the payload does not carry, and the browser never
  re-derives the resolve. It is the canonical *what ships*, never a per-Machine
  diff (the Inspector's `config dir` check answers that).
- **Only a column you can add to gets a `+`**: shared and harness heads carry
  one, opening New folder and New file, each landing **in that column's
  section** — the create modal names the destination and never asks again. The
  result column is computed and gets none, and its rows carry no ✕ either. The
  client-side "already taken" check is per section, because the same path in
  another section is free; the server's other 409 (a file where another
  section's payload puts a directory) is printed verbatim rather than mirrored.
  A "New folder" creates the folder's first file (the store holds only files);
  a folder directly under `skills/` is a skill and gets its seeded `SKILL.md`.
- **The override is offered where the resolve is visible**: on the result
  column's shared-origin rows, and in the editor while such a file is open.
  On mobile the editor offers it for any open SHARED file, targeting the
  **last-picked harness** (defaulting to the first) — the layout must not
  take the action away, and the target is a choice the picker made rather
  than a hidden default. The
  verdict on a row is the server's, and the browser only renders it:
  every listed row carries whether it may be written, why not, and what an
  override of it offers, each **addressed to a row** — the row itself outside
  `skills/`, the skill's directory for anything inside one, since a skill is
  replaced whole. The `+` is drawn where the server addressed an offer, and
  nothing where it refused: absence is the message, exactly as the absent ✕
  says a row cannot be deleted (a column of disabled `⊘` earned its ink with
  nothing). The
  copy is **one POST** and all-or-nothing in the store; the editor opens on the
  entry the server says landed.
- **The harness column marks what won**: an `override` chip on a row that wins
  over a shared one (`config-dir-override.ts`, own vitest), on the skill's
  **directory** row and not its files, because the directory is the unit the
  payload replaces. That display is the one resolve computation left in the
  browser; SHARED renders as a plain list with no shadow markers, because the
  override is shown where the action happened and the result column shows where
  it landed.
- **No read-only chip anywhere in the lists**: the list stays a list of files,
  and the thing that is blocked — the editor's Save button — is the thing that
  says so. The `imported` and `deploy` chips stay, stating whose a file is (a
  fact off the listing: an import's source, or customcode's own `deploy_owned`),
  never what may be done to it (the server's verdict). A directory wears
  `deploy` only when everything beneath it is customcode's, so a wholly-owned
  skill reads as one owned thing while `skills/` stays the user's. The ✕ is
  absent (not disabled) on rows the server says are not the user's.
- **An empty column says `Nothing here yet.`**; under a filter the line is about
  the query instead. The filter is the view header's one field,
  case-insensitive over the full path, matches force-expanding their ancestors,
  never touching stored expansion.
- **Keyboard is first-class**, decided without a DOM: each column is a
  `role="tree"` with one roving tabindex over its flattened rows,
  ↑/↓/→/←/Home/End/Enter/Space; `treeKeyAction(key, rows, index)` returns the action,
  the view performs it.
- Expansion starts with skill directories closed and every other directory
  (`skills/` itself included) open: a skill is a unit you pick, a plain folder
  is not, and a handful of files behind a nameless fold is the defect the
  columns exist to fix.

### Editor

CodeMirror 6 (the named `@codemirror/*` packages, never the meta-package): line
numbers, highlighting for Markdown, JSON and Python (`.md`, `.json`, `.py`), bracket
matching, active line, ⌘F search. The seeded store holds `.md`, `.json` and one `.toml`
(Codex's `config.toml`), which opens as plain text.

- **Lazily loaded, degrading to a textarea**: one file imports CodeMirror behind
  `React.lazy`; `Suspense` fallback and an error boundary both render the textarea, so
  a chunk that never arrives costs the highlighting, not the Rucksack.
- **Themed through the token layer, no second theme**: theme and `HighlightStyle` read
  `var(--…)` roles exclusively (a unit test fails on a `#` anywhere in either spec).
- **Wrapping is markdown-only** on desktop (indentation is part of reading a settings
  file); every language wraps in the mobile full-screen layer, where a second scroll
  axis is worse.
- **Tab moves focus** (`indentWithTab` off): the editor is one control on a page.
  ⌘S saves through the CM keymap; saving stays explicit, never on blur or a timer.
- **Read-only is the Save button**: a file the server says is not the
  user's gets the full editor, and Save is the dead button reading `read only`,
  the server's reason on its title, `EditorState.readOnly`. The thing that is
  blocked is the thing that says so; no chip beside the name, no banner over
  the content, and no sentence in the status bar.
- **The breadcrumb names the section**: the origin pill and the section label
  before the path, because the same path can be three files and which of them
  is open must never be inferred from the row that was clicked. A shared file
  opened from the result column additionally carries the override button beside
  Save; what saving here reaches is Save's own title, not a status-bar line.
- **Unsaved work is a dot, and it survives**: a `text-attention` ● beside the name,
  drafts parked per path (`config-dir-draft.ts`) so switching files never discards an
  edit, and every row showing a file with a draft wears the ● in the columns too.
- **With no file open the pane is empty**, and the breadcrumb says `no file open`.
  The status bar states the language and the cursor and no byte size; a sentence
  telling the reader to click a file would be the one piece of prose left on the
  surface.

### Skill imports

Import from a GitHub repo by `owner/repo`: a picker of upstream's skills, ticked picks
landing under **upstream's own directory names**, no prefix, not a byte of content
rewritten (paths flatten to `skills/<name>/`),
so a skill answers to the `/command` the rest of the ecosystem installs it under.
(No per-source prefix and no "detached" escape hatch: collisions are answered in the
picker, and an editable import would be cut off from upstream fixes.)

- **An imported skill is read-only**, exactly as a deploy-owned one is: it belongs to
  its source permanently, wears an `imported` chip (which says whose it is rather
  than what may be done to it), gets no ✕ in the tree, and opens with the dead
  `read only` Save button carrying the repository in the server's reason. Changing
  one means forking upstream and importing the fork. One sentence for both kinds of
  ownership, because the row and the editor ask the server the same question
  and a second word would be a second rule.
- **Identity is the repository**: `SkillSource.owner_repo` is unique, so a repo is
  imported once or not at all.
- **The picker disables what it cannot take, and says why.** A blocked row is shown,
  disabled, carrying its reason, never omitted, so the picker accounts for every
  skill visible on GitHub. The reason distinguishes what holds the name (another
  source, named by repository, vs a skill the user wrote) and answers an invalid
  `/`-command name first. Flags and sentences arrive per row from the server (the
  browser does not hold the store) and are advisory: the import itself still refuses
  all-or-nothing on a taken path. The flags are the courtesy; the refusal is the
  constraint.
- **Collisions with Claude Code's built-in commands are deliberately undetected**: a
  built-in is not a stored file, and the hardcoded list a check would take drifts with
  every release. An imported `code-review` silently replaces the built-in; recorded
  here, in `GLOSSARY.md` and the README, because a silence is
  only defensible if it is findable.

### Sources foot

**SOURCES** is a foot inside the **shared column, and nowhere else**:
imports land in SHARED and the store enforces it, so the answer to "where did
this skill come from" sits under the column that holds the skill. Capped at 45%
of the pane with its own scroll, folding to one labelled row (an import opens
it, a fold between an action and its result is a defect; it starts closed only
on mobile, where the column is the whole screen — and it renders only while
shared is the picked section there). Logic in `skill-sources.ts` (own vitest).

- **Import lives on the foot's own `+`**, beside the sources it records, so a
  column's add menu never grows a third, differently-shaped item. The foot
  renders even over an empty list: its `+` is the one door to import.
- A row is one line: `owner/repo` (the GitHub URL and the tracking/age facts as
  its `title`, not a link), the resolved commit (the proof an update happened,
  full sha on hover), a **refresh** control opening the update picker
  pre-ticked, and a visible ✕ for Remove — never hover-revealed, an action you
  have to find by sweeping the mouse is one nobody trusts; red belongs to the
  confirm. No count is printed at all, since the skills a source holds are
  rows in the tree above it.
- The Remove confirm names the blast radius, which skills, how many files, from
  data the view already holds, and says the Config Dir keeps no history so this
  cannot be undone. Removing a source deletes the skills it owns and the record,
  freeing the repo for re-import; the result note renders above the
  fold (a disappearance is as much a defect as a fold). An orphan source
  removes cleanly with copy that says so, and nudges no Machine.

### The environment tab

**One table, no groups.** A row is a variable (name, value, secret), a column is a
Project, a cell is the checkbox for whether that Project's spawn receives that
variable. The row that is read is the answer: there is no group to resolve, no
override, and nothing to reconstruct from two names. The table is name-sorted (the
server's order), and the pure rules (which cell is ticked, the next Project set for
a toggled row, what the filter leaves, what a column head may say) live in
`rucksack-matrix.ts` with its own vitest; `environment-table.tsx` is the DOM.

Above it a pane head on `panel`: `variables`, then the one reveal control and the `+`.
Then the column header row (`name`, `value`, then the Project heads), which sticks to
the top; the `name` column sticks to the left. A toggle PUTs the variable's **whole**
Project set, lands optimistically, and rolls the checkbox back with the server's
sentence under the table if it is refused; the in-flight cell dims rather than
spinning. A new variable starts ticked into no Project, and a new Project receives
nothing.

**Project columns are 60px on a fixed pitch, at every width.** The table scrolls
sideways under the frozen name column rather than shedding columns: a hidden column is
a Project whose reach cannot be read. A head writes the Project's name out when it
fits (at most seven characters) and cuts it to a prefix and an ellipsis otherwise,
starting at six characters and raising the cut until every label in the set is
distinct. That is `columnLabels`, a pure function over the whole set, because
uniqueness is a property of the set. A new or renamed Project can therefore lengthen another column's
label, which is correct and not suppressed. The column under the pointer lights up top
to bottom and floats its full name over its own ellipsed label, since a 60px head can
only carry a short form; the header row stays the table's normal height, reserving no
line for the reveal. The cost, accepted knowingly, is that a screenshot carries the
short forms only. The head is a label and nothing more: the way to a Project is the
sidebar, and a 60px click target over a column of checkboxes is a place to miss.

**Selecting a row opens one edit line beneath it**: name, value, `secret`, Delete,
Save, and the refusal on its own line under them. Not a panel elsewhere and not a
modal: the row is edited where it is read. The `+` opens the same line with nothing
in it, which is how a variable is created (`Cancel` stands where `Delete` does on a
stored row, since a draft has nothing to delete). The fields commit on Save rather than
on blur: the line is a row's whole content, and half a rename is not something to send.
What a Save may carry is `planEnvCommit`'s answer for both, which is where the secret
rules live: a stored secret is re-typed to change, and a new one has to arrive with its
value, since a masked empty string reads back exactly like a real key.

**Secrets and the one reveal control.** A secret's value shows as dots, because the
plaintext never leaves the server and the browser has nothing else to show. The reveal control
in the pane head is the one switch for the whole table: it unmasks the value field the
user is typing into (which is the value worth checking before saving) and turns a
stored secret's dots into `never read back`, which answers "why can't I see it?" in
the row rather than in a paragraph: a mask that cannot be lifted is worth saying out
loud. The dots are a fixed run (`FIXED_LENGTH_SECRET_MASK`), so a key's length cannot
be read off the screen.

The header's filter narrows the **rows**: a variable whose name or value matches
(pure, vitest). The half says `Nothing here matches “…”` when a query leaves none
(`noMatchMessage`, the same sentence the tree uses, because one field emptied both),
and says nothing at all when there is simply nothing to show. A surface that explains
itself to an empty roster is a tutorial rather than a working tool.

The `Checkbox` primitive (`components/ui/checkbox.tsx`) paints the box itself over a
native input made invisible across the whole label (`absolute inset-0 opacity-0`,
never `sr-only`: a 1px clip would swallow every pointer hit), and replaces every raw
checkbox in the SPA (the table's cells, its `secret`, the import picker, Notebook
todos), so there is one box to look at and one to fix. `secret` is the same
primitive as every other tick, which is the trade the design system asks for.

### Responsive modes

`workbenchMode(width)` → `desktop` (≥1152) | `mobile` (below)
(`rucksack-layout.ts`, vitest; the boundary is `workspace/breakpoints.ts`).
**Exactly two layouts**: a third, in-between version is three to build, test
and explain, and a middle one hides sections from the user.
Which half is shown is the **tab's** answer at every width, never the
viewport's, so the view reads it straight off the tab.

- The environment half asks nothing of the mode: it takes the tab's whole body and
  keeps its 60px Project columns everywhere, scrolling sideways under the frozen name
  column. Only the name column narrows below 900, where the table is already
  scrolling.
- Mobile: the header keeps its two rows, the filter staying on the title row;
  the Config Dir is the one section-picked column with the
  pushed result view described above, and every create lives on the column
  head's own `+`, landing in the section on screen — the header carries no
  separate add button, so there is one create control and it is always the
  right one. Opening a file pushes a full-screen layer (`fixed inset-0`, a
  pinned `◂ back` header), a push, not a route, so back restores scroll,
  filter, expansion, and the draft map makes the round trip safe. SOURCES
  arrives folded.
- The picked section is ephemeral by decision: the picker lands on shared
  each visit, the section that holds most of the tree; the tab and the panel
  widths keep their existing persistence.
- **A covering layer takes the focus with it.** The pushed result view keeps
  the harness view mounted (that is what makes back free), so the covered
  subtree is marked `inert` while it is up and focus moves to `◂ back` on
  open and returns to the result button on close. Without both, Tab would
  walk controls the layer hides.

## Considered & rejected

- **Tabs per Terminal**: hides panes; a monitoring surface wants everything visible.
- **A global Actions toolbar / the Actions feature**: replaced by the Notebook:
  typed, Agent-writable items instead of fire-and-forget snippet buttons.
- **Red for anything but process death**: cries wolf.
- **Auto-respawn after exit**: a dead shell deserves a human glance; one click,
  never zero.
- **Per-Terminal agent status lights**: hook-event lifecycle derivation is a dead
  end (see Presence).
- **Panel collapse-to-rail**: went unused; compacting a panel is something done *to*
  a panel, never something wanted. The mini strip is not its return: it compacts
  nothing, it adds a reading in the eye line.
- **⌃ aliases for UI shortcuts, and project-switch / focus-move bindings**: stolen
  keystrokes and browser-owned chords (see Focus & splits).
- **Sidebar folders**: an early design idea, not built; the sidebar must not
  assume user-made grouping exists. The By Machine view is not folders: it groups
  by the Project's Machine, which every Project already carries (see Sidebar views).
- **Config Sync modal, per-Machine version strings, sync/retry buttons**: replaced
  by states computed from content hashes (see Version & the mark).
- **Import prefixes and editable/detached imported skills**: see Skill imports.

## Hard-won constraints

- **ghostty-web reuses freed WASM pages without zeroing**: a Terminal created after
  another's `dispose()` inherits the dead terminal's screen. Every pane loads a
  private `Ghostty` WASM instance (`Ghostty.load()` in `hooks/use-terminal-viewer.ts`); any future
  dispose/create churn must keep that pattern. Respawn deliberately does not churn
  the instance, it reuses the pane's Terminal and `reset()`s before the fresh PTY
  streams.
- **Colour is the homegrown token system** with light and dark as two first-class
  sets, see `design-system.md` for roles, values, contrast table, and primitives.
  Type is the system monospace stack throughout, UI and terminal alike.
