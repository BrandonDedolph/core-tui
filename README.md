# core-tui

The terminal front end for [Core](https://github.com/BrandonDedolph/core-firmware), a
from-scratch firmware for the iPod Video 5G/5.5G.

core-tui is the sibling of `core-app`, the desktop window in
[core-desktop-app](https://github.com/BrandonDedolph/core-desktop-app). Both drive the same
model, [`core-lib/session`](https://github.com/BrandonDedolph/core-lib) (State, Event, Runner,
Backend), so a behaviour changed there changes in both. core-tui has the same three tabs as
the window: **Library** (your music folder), **Fix** (what is wrong with it) and **Summary**
(the iPod, its firmware and backups).

## Using it

```
 ◆ core  Library                                   ● Living Room iPod  Core v0.9.0  12.4 GiB free
  1 Library · 2 Fix · 3 Summary
```

There are two ways to fill the iPod, both on the Library tab:

- **Mirror a library** (`o`, then `s`). Your whole collection lives in one folder on this
  computer, and a sync makes the iPod match it. `X` also removes what you deleted from the
  folder.
- **Add to iPod** (`a`). You just have a few new albums. Pick their folders (album folders, or
  folders of albums, named however you like: the tags name them). They're copied next to what's
  on the iPod. Nothing is removed, playlists are left alone, and you don't need a music folder.

Plug the iPod in in disk mode (hold **Select+Play** while it restarts). core-tui looks for it
every few seconds and reads it when it appears. Every screen shows the keys that work right
now on its bottom line, and `?` lists them all.

| Tab | Keys |
| --- | --- |
| **Library** | `o` choose the music folder · `s` sync (shows the plan first) · `X` sync and remove what is gone · `a` add folders to the iPod · `enter` an album's tracks · `e` eject |
| **Fix** | `c` check the folder · `space` include or leave out a kind of fix · `a` find covers online · `F` fix all · `Z` undo |
| **Summary** | `u` check for updates · `U` update Core · `I` install Core · `W` write a firmware file · `b` back up · `R` repair the iPod's library · `n` rename · `A` update core-tui |
| anywhere | `1` `2` `3` / `tab` switch tabs · `l` log · `r` refresh · `x` stop the running job · `?` help · `q` quit |

A capital key changes something that is hard to take back, and it always asks first.
Writing firmware asks you to type `write`.

### Permissions

Reading the iPod's raw disk needs permission. If the Summary tab says access was denied,
run core-tui as root, or give your user access to the disk. core-tui runs the `core` CLI
beside it for firmware writes, the same way core-app does.

## Install

Each [release](https://github.com/BrandonDedolph/core-tui/releases) carries
`core-tui-<os>-<arch>` and `core-<os>-<arch>`, each with a `.sha256`. Put both in one folder
and rename them `core-tui` and `core` (`.exe` on Windows). `A` (update core-tui) replaces
both. `core self-update` does the same from the CLI side.

Keep core-tui in its own folder, not beside core-app: each front end's `core` is built for it
and updates with it, and two front ends sharing one `core` would overwrite each other's.

## Build and run

```sh
go build ./cmd/core-tui && ./core-tui
go test ./...
./scripts/build-all.sh          # dist/: core-tui and core for every platform, with .sha256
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
- `internal/app` is core-tui's half of `session`: the controller (it runs session's
  `Workflows`, folds their events into `State` with the `Sequencer`, polls for the iPod, and
  turns each `session.Question` into a confirm box) and the three tabs that draw `State`.
- `cmd/core-tui` is `main`. `tools.go` keeps the `core` CLI's dependencies in `go.mod`, so the
  release builds it from the core-lib version that `go.mod` pins.

The design language is in [docs/DESIGN.md](docs/DESIGN.md).
