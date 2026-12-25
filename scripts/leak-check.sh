#!/bin/sh
# After 1.418: data-leak check. This repo is PUBLIC (AGENTS.md section 3), so
# CI fails if a tracked file carries a GSTIN, PAN or Indian mobile number, or if a data /
# secret file (hisab-data.json, settings json, .env, keys, DBs, logs, private/)
# is committed. Run it locally before a push: sh scripts/leak-check.sh
#
# Made-up values used by tests, demo data and placeholders are listed one per
# line in scripts/leak-allow.txt. Add a value there only if it is fake.
# Exit 0 = clean, 1 = something found (each hit is printed as file:line).
set -e
cd "$(dirname "$0")/.."

allow=scripts/leak-allow.txt
fail=0

echo "== files that must never be committed"
bad=$(git ls-files | grep -iE '(^|/)hisab-data[^/]*\.json$|(^|/)[^/]*settings[^/]*\.json$|(^|/)\.env($|\.)|serviceaccount[^/]*\.json$|\.(db|sqlite|sqlite3|log|pem|pfx|p12|key)$|(^|/)private/' || true)
if [ -n "$bad" ]; then
  echo "$bad"
  fail=1
fi

# scan PATTERN LABEL: print tracked text-file lines matching PATTERN whose match
# is not an allowed fake value.
scan() {
  echo "== $2"
  hits=$(git grep -nIoE "$1" -- ':!*.exe' ':!scripts/leak-allow.txt' || true)
  [ -z "$hits" ] && return 0
  left=$(printf '%s\n' "$hits" | while IFS= read -r h; do
    v=${h#*:*:}
    v=$(printf '%s' "$v" | sed -E 's/^\+91[ -]?//')
    if [ -f "$allow" ] && grep -qxF "$v" "$allow"; then continue; fi
    printf '%s\n' "$h"
  done)
  if [ -n "$left" ]; then
    printf '%s\n' "$left"
    fail=1
  fi
}

scan '\b[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]\b' "GSTIN"
scan '\b[A-Z]{3}[PCHFATBLJG][A-Z][0-9]{4}[A-Z]\b' "PAN"
scan '(\+91[ -]?)?\b[6-9][0-9]{9}\b' "Indian mobile number"

if [ "$fail" -ne 0 ]; then
  echo "LEAK CHECK FAILED: remove the data above (or, only if it is made up, add the exact value to $allow)."
  exit 1
fi
echo "leak check: clean"
