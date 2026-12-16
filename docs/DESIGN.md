# core-tui design

The look and feel come from torrentkit's `tor` TUI (same author). This file records what
was kept, what was changed, and why. Code references are to `internal/ui` and
`internal/tui`.

## Frame

```
 ◆ core  Library                         12.3 GiB free  ·  ● Brandon's iPod   ← header, line 0
  1 Library · 2 Fix · 3 Summary                                               ← tab row
                                                                              ← gap (H ≥ 16)
╭─ Library ──────────────────────────────────────────────────────────────╮    ← current tab
│ …                                                                      │
╰────────────────────────────────────────────────────────────────────────╯
 ✓ synced 40 albums  (+1 more)                                                ← note line
                                                                              ← gap
  r  look again   l  log   q  quit                                 ?  help    ← keys
```

- **The header is always line 0, and it is always live.** Popups never cover it. Its right side
  is `ui.Segment`s. `Keep` segments are health ("✗ write failed", "◌ writing firmware") and are
  never dropped. The other segments are extras: each is added most-important-first, and only
  if it fits. As the window narrows, the title shortens to "◆ core" and then disappears.
  In a tiny window the Keep text is cut from the left, so its verdict stays visible.
- **The bar is always the bottom 3 lines**: the note line, a gap, then the keys. Below 8 rows it
  is just the keys. The tab row goes below 4 rows. The header and the keys are the last
  things to go.
- **Popups are drawn over a dimmed main screen.** The screen behind is rendered whole, stripped
  of colour and painted `muted`, except the header. A popup is a large accent box, with its
  title in the border and its own note line and keys at its foot. Popups are inset at 110
  columns or more. Below 90×26 the frame is dropped and the popup fills the window under the
  header (`ui.PopupLayout`). Help is "compact": sized to its content and centred. Confirms
  draw their own box and are modal.
- **Every line is hard-clipped to the window.** One overlong line makes Bubble Tea's
  line-by-line redraw smear the whole screen.

## Architecture: what changed from torrentkit

| torrentkit | core-tui | why |
|---|---|---|
| One model, ~120 fields, 15 modes | A screen stack: `Screen{Update, View(w,h), Keys, Title}`. The tabs are at the bottom, popups are pushed over them. | Each screen owns its own state. Screens ask the root to push, pop or notify with messages, so the stack changes in one place. |
| `View` swapped `m.width`, set `barKeys`, flipped `m.mode` | `View(w, h)` is pure. Sizes reach screens as `SizeMsg` in Update. The root computes popup sizes with one function (`popupContent`) for both. | A view that mutates state can't be rendered twice, or at another size, safely. The size-sweep test does exactly that. |
| Help was a hand-kept list | One `ui.Keymap` per screen drives `Lookup` (the handler), `Bar` and `Help`. | The handler, the bar and help can't drift apart. |
| `confirmBox` always said "enter stop · esc cancel" | `ui.Confirm` takes its choices as data (`{Key, Label, Danger}`). The box, the bar and help all show those choices. | A box shows exactly the keys that work. |
| Global `st*` styles | `*ui.Styles` is built from a `ui.Theme` and passed in. | Two models with two themes can run in one test process. |
| Periodic redraw ticks | No idle ticks. The spinner ticks only while the screen in front spins. Notes arm one timer, for when the note line will next change on its own. | Idle repaints are background churn. This machine has a history of stutter from exactly that. |

## Keys

- `↑↓`/`jk` move, `enter` opens or acts, `esc` backs out one level. On a main screen, `esc`
  dismisses notes; anything still running stays.
- `q` quits on a main screen and means back inside a popup. While a job runs, `q` and `ctrl+c`
  ask first ("Q quit anyway"). A second `ctrl+c` always quits, as the escape hatch for a hung job.
- `?` opens help, built from the live keymap; any key closes it. `1`/`2`/`3` and
  `tab`/`shift+tab` switch tabs. `l` opens the log.
- **Lowercase keys are routine; capitals are heavy.** A binding marked `Danger` must sit on a
  capital key (or `enter` behind a typed confirmation). `Keymap.Validate` enforces this,
  and the tests run it on every screen's keymap.
- **Firmware writes need a typed confirmation**: `Confirm.Word = "write"`. Enter is refused, and
  shown as such, until the user has typed the word. While the word is being typed, the
  keymap is `Typing`, so letters go into the box, not to the app's shortcuts.
- Keycaps are bright text on `muted`, with non-breaking spaces so a key never parts from its
  label. The bar shows only keys that work right now, in keymap order (the selection's
  actions first), as many as fit, with `? help` pinned to the right.

## Visual language

- **Theme**: roles, not hues: `bg sel muted fg fgDim fgBright accent red yellow green`. These
  are read from Omarchy's `colors.toml`, with Tokyo Night filling any gaps. Without a theme
  file, the terminal's ANSI 0-15 are used.
- **Every state is a symbol plus a word, never colour alone**: `✓ done`, `✗ error`,
  `◌ busy`, `! warning`, `· info`, `○ pending`, `● connected`, `◆` brand, `·` separator.
- Accent is used for the brand, the focused border, popup frames, progress and the active
  tab pill. Green means done, yellow busy or attention, and red (bold) error or danger.
  `fgDim` is for labels and help, `muted` for idle borders and the backdrop. Confirm boxes
  are yellow, or red when a choice is dangerous.
- Panels have their title in the top border. The focused panel's border and title are accent
  (and the title is bold); the others are muted.
- Progress is an eighth-block bar (`█▏▎▍▌▋▊▉` on a `░` track). The spinner is Nerd Font
  circle slices, because JetBrains Mono has no `◐◓` and they fall back to a taller CJK
  font. Pass `-ascii` for `|/-\`.
- **Empty states teach the next key**: one or two dim sentences, with the key in accent.

## Notes

Notes are keyed, so "◌ copying 3 of 40" becomes "✓ synced 40 albums" in the same place. Each
has a kind, which sets how long it stays: busy stays until it ends (and shows its age after
5 s), ok 5 s, info 10 s, warn 20 s, err 60 s or until esc, alert until it is dealt with. The
line shows the most important note first: alert, then error, then a result from the last
5 s, then busy, then the rest, followed by "(+N more)". The list holds at most 8 notes. All
note text goes through `Clean`.

## Untrusted text

Music tags, file names, release notes and backend errors are untrusted. `ui.Clean` strips
whole escape sequences first, so "Album\x1b[2J" shows as "Album". It then strips any
leftover C0/C1 controls, bidi overrides and isolates, and line separators, and returns valid
UTF-8 of a bounded length. Clean text as it comes in, before you style it, never after.

## Testing

- No teatest, no golden files. The tests drive the real model synchronously: `drive` unpacks
  `tea.Batch`/`tea.Sequence` and feeds messages back to Update, and it stops at timer
  messages. `Options.Tick` swaps `tea.Tick` for one that doesn't sleep. `Options.Now` sets
  the notes' clock.
- **The size sweep (`TestLayoutSweep`)** renders 14 sizes from 30×8 to 240×70, on every tab,
  with no popup and with each kind of popup, and with long notes and a full header. At every
  combination it checks that there are no more than H lines, none wider than W, that health
  is on line 0, that a question keeps its cancel key, and that closing the popup leaves a
  whole screen. Add every new screen to it.
