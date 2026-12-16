# core-tui

The terminal front end for [Core](https://github.com/BrandonDedolph/core-firmware), a
from-scratch firmware for the iPod Video 5G/5.5G.

core-tui is the sibling of `core-app`, the desktop window in
[core-desktop-app](https://github.com/BrandonDedolph/core-desktop-app). Both drive the same
model, [`core-lib/session`](https://github.com/BrandonDedolph/core-lib) (State, Event, Runner,
Backend), so a behaviour changed there changes in both. core-tui has the same three tabs as
the window: **Library** (your music folder), **Fix** (what is wrong with it) and **Summary**
(the iPod, its firmware and backups).

## Status

This is the UI foundation and the app shell. The tabs are placeholders for now: empty states,
plus a few keys that exercise the confirm boxes and notes. The next step is wiring the
tabs to `session`.

## Build and run

```sh
go build ./cmd/core-tui && ./core-tui
go test ./...
```

Go 1.27 (`.tool-versions` pins 1.27.4 for asdf). Colours come from the current Omarchy theme
(`~/.local/state/omarchy/current/theme/colors.toml`). Without one, core-tui uses your
terminal's 16 ANSI colours. The spinner uses Nerd Font glyphs; pass `-ascii` (or set
`CORE_TUI_ASCII=1`) if you don't have one.

If `go` complains about a `go.work` higher up the tree, make a local, untracked one next to
`go.mod` (`go.work` is in `.gitignore`):

```
go 1.27.4

use (
	.
	../core-lib
)
```

## Layout

- `internal/ui` is the drawing kit: theme, text fitting and `Clean`, panels and popups,
  notes, the keymap, and confirm boxes. It knows nothing about iPods.
- `internal/tui` is the app shell: the root model, the screen stack, the header, the tabs,
  the bar and popups.
- `cmd/core-tui` is `main`.

The design language is in [docs/DESIGN.md](docs/DESIGN.md).
