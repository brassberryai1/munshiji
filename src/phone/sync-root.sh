#!/bin/sh
# 1.383: src/phone is the ONLY file to edit.
#
# The phone page, its service worker, its Drive helper and its version file are
# edited in src/phone/. The copies at the repository root are generated from
# them, because GitHub Pages serves the root copies to the phone. Editing the
# root copy by hand is how the two drifted apart on 25 Dec 2026 (the root was
# edited, src/phone was left behind, and the phone kept showing the old build).
#
#   ./src/phone/sync-root.sh
#
# Run it after every change to a file in src/phone/, then commit both.
set -e
cd "$(dirname "$0")/../.."
for f in index.html sw.js drive.js version.json munimji-themes.css munimji-themes.js; do
  cp "src/phone/$f" "$f"
  echo "wrote ./$f from src/phone/$f"
done
echo "root copies now match src/phone."
