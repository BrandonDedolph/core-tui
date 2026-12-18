# Changelog — core-tui

Each release is a `vX.Y.Z` tag. Its GitHub release carries these notes and the binaries:
`core-tui-<os>-<arch>` and `core-<os>-<arch>`, each with a `.sha256`.

## v0.1.0 — unreleased

The first release: Core's desktop app, in a terminal.

- **The same three tabs as core-app**:
  - **Library** is your music folder against the iPod: sync with a preview, and sync and
    remove, which asks twice.
  - **Fix** is what is wrong with the folder: names, folders, multi-disc albums, missing and
    low-resolution covers, duplicates. It has per-kind toggles, cover search, Fix all and
    Undo.
  - **Summary** is the iPod: its firmware, update, install, writing a file, backup,
    repairing its library, rename and eject.
- **Two ways to fill the iPod.**
  - **Mirror a library** (`o`, `s`): the iPod matches one music folder.
  - **Add to iPod** (`a`): a few new album folders go onto the iPod next to what is there.
    Nothing is removed and no music folder is needed. Folders are named from their tags when
    their names don't say "Artist - Album".
  - Path boxes complete on `tab` and take a folder dragged in from a file manager.
- **Firmware writes run `sudo core …` in the same terminal.** You type `write`, then sudo asks
  for your password, the write prints its progress, and Enter brings core-tui back.
- **It won't offer an "update" that goes backwards.** When the iPod runs a development build
  past the latest release, Summary says so, and `U` stays off.
- **A running job shows itself on every tab**: what it is, the file it is on, a bar by bytes
  with percent and elapsed time, and its last few log lines.
- **Every action is `core-lib/session`'s**, the same code the window runs. That covers what
  a job does, what it asks, the write gate, and what runs after it. core-tui only draws it.
- **Questions are modal boxes.**
  - A firmware write asks you to type `write`.
  - Deleting from the iPod takes a capital key.
  - `esc` always cancels and tells the waiting job so.
- **Finds the iPod on its own**: it polls every few seconds, reads the iPod when it appears
  and forgets it when it is unplugged. When raw disk access is denied, it says why.
- **Updates itself** (`A`): it downloads core-tui and the `core` beside it, checks both
  against their `.sha256`, gives the terminal back and starts the new version.
- **Fits any terminal.** A layout test draws every tab and popup at sizes from 30×8 to
  200×60. It checks that nothing spills and that names from tags can't send escape codes to
  your terminal. Colours follow the Omarchy theme, or your terminal's own 16.

Built on core-lib `2f003fe3bec6` (pre-v0.1.0). The bundled `core` is built from that same
version.
