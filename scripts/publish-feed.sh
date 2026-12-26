#!/bin/sh
# 1.467: update.json sirf built exe se banta hai, haath se nahi.
#
#   ./scripts/publish-feed.sh Munshi-1.467.exe notes.txt
#
# Ye version build.go se leta hai, exe ka asli size aur sha256 naapta hai, aur
# update.json wahi likhta hai. Isliye "version 1.467 par feed me 1.463 ka
# sha256" jaisi galti dobara nahi ho sakti: numbers sirf exe se aate hain.
# Release upload ke baad chalayein, phir ./scripts/feed-guard.sh se jaanch lein.
set -eu
cd "$(dirname "$0")/.."

EXE=${1:?usage: publish-feed.sh Munshi-<version>.exe [notes-file]}
NOTES=${2:-}
V=$(sed -n 's/^var AppVersion = "\([0-9.]*\)".*/\1/p' src/build.go | head -1)
[ -n "$V" ] || { echo "publish-feed: src/build.go has no AppVersion"; exit 1; }
case "$EXE" in
  *"Munshi-$V.exe") : ;;
  *) echo "publish-feed: $EXE is not Munshi-$V.exe (src/build.go says $V)"; exit 1 ;;
esac
[ -f "$EXE" ] || { echo "publish-feed: $EXE not found"; exit 1; }

SZ=$(wc -c < "$EXE" | tr -d ' ')
SH=$(sha256sum "$EXE" | cut -d' ' -f1)
if [ -n "$NOTES" ]; then
  [ -f "$NOTES" ] || { echo "publish-feed: notes file $NOTES not found"; exit 1; }
  N=$(sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' "$NOTES" | tr '\n' ' ' | sed -e 's/[[:space:]]*$//')
else
  N=$(sed -n 's/^ *"notes": *"\(.*\)",*$/\1/p' update.json | head -1)
fi

{
  printf '{\n'
  printf ' "version": "%s",\n' "$V"
  printf ' "zip_url": "",\n'
  printf ' "exe_url": "https://github.com/brassberryai1/munshiji/releases/download/v%s/Munshi-%s.exe",\n' "$V" "$V"
  printf ' "size": %s,\n' "$SZ"
  printf ' "notes": "%s",\n' "$N"
  printf ' "sha256": "%s"\n' "$SH"
  printf '}\n'
} > update.json
echo "publish-feed: update.json now says $V, $SZ bytes, sha256 $SH (from $EXE)"
