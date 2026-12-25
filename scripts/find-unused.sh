#!/bin/sh
# List cleanup candidates: backup-style names, and root/src files nothing else references.
# It only prints. Check each with `git grep -n <name>`, delete by hand, run both
# test builds, and commit the cleanup on its own (see docs/FLAWLESS-REPO-WORKFLOW.md).
set -e
cd "$(dirname "$0")/.."
echo "== backup-style names"
git ls-files | grep -E '(_old|_backup|_copy|\.bak$|(^|/)temp\.|(^|/)test2\.|-[0-9]+\.[0-9]+(-phone)?\.(html|js|json)$)' || true
echo "== files at the root or in src/ that nothing references (by file name)"
for f in $(git ls-files | grep -vE '\.go$|^\.|^docs/|^scripts/|AGENTS.md|CLAUDE.md|GEMINI.md|README.md|go\.mod|go\.sum'); do
  b=$(basename "$f")
  n=$(git grep -l -F "$b" -- ':!*.exe' | grep -v -x -F "$f" | head -1 || true)
  [ -z "$n" ] && echo "$f"
done
echo "== keep: index.html sw.js drive.js version.json update.json manifest.webmanifest icons are served by GitHub Pages; the exe is a GitHub Release asset"
