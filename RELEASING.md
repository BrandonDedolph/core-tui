# Releasing core-tui

1. Pin a tagged core-lib (`GOWORK=off go get github.com/BrandonDedolph/core-lib@vX.Y.Z && go mod
   tidy`) and name it in the changelog. Release from a pseudo-version only if core-lib has no
   tag that suits.
2. Write the `## vX.Y.Z — <date>` section in CHANGELOG.md (replace `unreleased`). Commit it on
   `main`; CI must be green.
3. Tag and publish:

   ```bash
   git tag -a vX.Y.Z -m "core-tui vX.Y.Z"
   git push origin main vX.Y.Z
   awk '/^## vX.Y.Z/{f=1;next} /^## /{f=0} f' CHANGELOG.md > /tmp/notes.md
   gh release create vX.Y.Z --title "core-tui vX.Y.Z" --notes-file /tmp/notes.md
   ```

   `.github/workflows/release.yml` runs `scripts/build-all.sh` on the tag: core-tui and core
   for five platforms, each with a `.sha256`. It attaches them once the release exists.
   Running core-tuis see the release on their next launch check, and `A` installs it.

A tag is permanent: fix forward with the next patch version, never move one.
