#!/bin/sh
# 1.467: feed guard - update.json ka wada sach hona chahiye.
#
# Kyun: 26-27 Dec ko teen baar aisa hua ki version files 1.46x/1.467 ho gaye,
# update.json ne naya version likh diya, par us version ka release ya exe asset
# banaya hi nahi gaya. PC ka updater phir woh version offer karta hai jiska
# download 404 deta hai. Yahi "update nahi ho raha" wali shikayat thi.
#
#   ./scripts/feed-guard.sh
#
# Exit 0 = update.json sach bol raha hai. Exit 1 = feed jhoot bol rahi hai.
# GH_TOKEN ya GITHUB_TOKEN mile to release asset bhi check hota hai; na mile to
# woh hissa chup-chaap chhoot jaata hai (offline par bhi guard kaam kare).
# FEED_GUARD_DOWNLOAD=1 doge to asset download karke uska sha256 bhi milaayega.
set -u
cd "$(dirname "$0")/.."

fail=0
say(){ printf '%s\n' "$*"; }

V=$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' update.json | head -1)
URL=$(sed -n 's/^ *"exe_url": *"\([^"]*\)".*/\1/p' update.json | head -1)
SZ=$(sed -n 's/^ *"size": *\([0-9][0-9]*\).*/\1/p' update.json | head -1)
SH=$(sed -n 's/^ *"sha256": *"\([0-9a-f][0-9a-f]*\)".*/\1/p' update.json | head -1)
APP=$(sed -n 's/^var AppVersion = "\([0-9.]*\)".*/\1/p' src/build.go | head -1)

say "update.json version : ${V:-<missing>}"
say "build.go AppVersion : ${APP:-<missing>}"
say "size                : ${SZ:-<missing or null>}"
say "sha256              : ${SH:-<missing or null>}"
say "exe_url             : ${URL:-<missing>}"

[ -n "$V" ] || { say "FEED GUARD FAILED: update.json has no version."; exit 1; }
[ "$V" = "$APP" ] || { say "MISMATCH: update.json says $V, src/build.go says $APP."; fail=1; }
case "$URL" in
  *"/v$V/Munshi-$V.exe") : ;;
  *) say "MISMATCH: exe_url does not point at v$V/Munshi-$V.exe."; fail=1 ;;
esac
[ -n "$SZ" ] || { say "MISSING: size is null - the updater cannot check the download."; fail=1; }
[ -n "$SH" ] || { say "MISSING: sha256 is null - the updater cannot check the download."; fail=1; }
if [ -n "$SH" ]; then
  case "$SH" in
    *[!0-9a-f]*) say "MISMATCH: sha256 is not lowercase hex."; fail=1 ;;
    *) [ ${#SH} -eq 64 ] || { say "MISMATCH: sha256 is ${#SH} characters, not 64."; fail=1; } ;;
  esac
fi

# 1) Local build, jab woh repo me ho: wahi naap aur hash.
LOCAL="Munshi-$V.exe"
if [ -f "$LOCAL" ]; then
  LSZ=$(wc -c < "$LOCAL" | tr -d ' ')
  LSH=$(sha256sum "$LOCAL" | cut -d' ' -f1)
  [ "$SZ" = "$LSZ" ] || { say "MISMATCH: update.json size $SZ but $LOCAL is $LSZ bytes."; fail=1; }
  [ "$SH" = "$LSH" ] || { say "MISMATCH: update.json sha256 $SH but $LOCAL is $LSH."; fail=1; }
  say "local $LOCAL     : $LSZ bytes, matches update.json"
fi

# 2) Release asset, jab GitHub token mile.
TOK="${GH_TOKEN:-${GITHUB_TOKEN:-}}"
if [ -n "$TOK" ] && command -v gh >/dev/null 2>&1; then
  ASZ=$(GH_TOKEN=$TOK gh release view "v$V" --json assets \
        --jq ".assets[] | select(.name==\"Munshi-$V.exe\") | .size" 2>/dev/null | head -1)
  if [ -z "$ASZ" ]; then
    say "MISSING: release v$V has no asset Munshi-$V.exe - the updater would download a 404."
    fail=1
  else
    say "release asset       : $ASZ bytes"
    [ "$SZ" = "$ASZ" ] || { say "MISMATCH: update.json size $SZ but the release asset is $ASZ bytes."; fail=1; }
    if [ "${FEED_GUARD_DOWNLOAD:-0}" = "1" ]; then
      TMP=$(mktemp)
      if curl -sL -o "$TMP" "https://github.com/brassberryai1/munshiji/releases/download/v$V/Munshi-$V.exe"; then
        DSH=$(sha256sum "$TMP" | cut -d' ' -f1)
        [ "$SH" = "$DSH" ] || { say "MISMATCH: downloaded asset sha256 $DSH but update.json says $SH."; fail=1; }
        say "downloaded asset    : sha256 $DSH"
      else
        say "MISSING: the release asset did not download."
        fail=1
      fi
      rm -f "$TMP"
    fi
  fi
else
  say "note: no GH_TOKEN, so the release asset was not checked."
fi

if [ "$fail" != 0 ]; then
  say "FEED GUARD FAILED - update.json points at a version that cannot be downloaded, or the numbers do not match. Build and release that version, or run ./scripts/publish-feed.sh with the real exe."
  exit 1
fi
say "feed guard OK: update.json is true for $V"
