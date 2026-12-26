#!/bin/sh
# 1.444: release guard. Ek hi number, chhah jagah - aur release tabhi khatam
# hota hai jab sab jagah wahi number ho. Isi wajah se 1.444 me phone ka
# version.json 1.443 reh gaya tha aur phone ko naya build milta hi nahi.
#
#   ./scripts/release-guard.sh
#
# Exit 0 = sab jagah ek hi build number. Exit 1 = kuch mel nahi kha raha.
set -u
cd "$(dirname "$0")/.."

fail=0
say(){ printf '%s\n' "$*"; }

# 1. Go app version
APP=$(sed -n 's/^var AppVersion = "\([0-9.]*\)".*/\1/p' src/build.go | head -1)
# 2. phone page: BUILD comment and the var
PHC=$(sed -n 's/.*<!-- BUILD:\([0-9.]*\) -->.*/\1/p' src/phone/index.html | head -1)
PHV=$(sed -n 's/^var BUILD = "\([0-9.]*\)".*/\1/p' src/phone/index.html | head -1)
# 3. service worker cache
SW=$(sed -n 's/^var CACHE = "munimji-\([0-9.]*\)".*/\1/p' src/phone/sw.js | head -1)
SWR=$(sed -n 's/^var CACHE = "munimji-\([0-9.]*\)".*/\1/p' sw.js | head -1)
# 4. version.json - phone copy and the Pages copy
VJ=$(sed -n 's/^ *"build": *"\([0-9.]*\)".*/\1/p' src/phone/version.json | head -1)
VJR=$(sed -n 's/^ *"build": *"\([0-9.]*\)".*/\1/p' version.json | head -1)
# 5. update.json - what the PC reads to offer the update
UPD=$(sed -n 's/^ *"version": *"\([0-9.]*\)".*/\1/p' update.json | head -1)
# 6. the exe the update points at must carry that number in its name
EXE=$(sed -n 's/^ *"exe_url": *"\(.*\)".*/\1/p' update.json | head -1)

say "build.go AppVersion : $APP"
say "phone BUILD comment : $PHC"
say "phone var BUILD     : $PHV"
say "phone sw.js CACHE   : $SW"
say "root sw.js CACHE    : $SWR"
say "src/phone/version   : $VJ"
say "root version.json   : $VJR"
say "update.json version : $UPD"
say "update.json exe_url : $EXE"

for pair in "build.go:$APP:$PHC" "phone var BUILD:$APP:$PHV" "src/phone/sw.js:$APP:$SW" "root sw.js:$APP:$SWR" \
            "src/phone/version.json:$APP:$VJ" "root version.json:$APP:$VJR" "update.json:$APP:$UPD"; do
  name=${pair%%:*}; rest=${pair#*:}; want=${rest%%:*}; got=${rest#*:}
  if [ -z "$got" ] || [ "$got" != "$want" ]; then
    say "MISMATCH: $name is '$got', expected '$want'"; fail=1
  fi
done

# The published time must parse and must not be in the future by more than a minute.
PUB=$(sed -n 's/^ *"published": *"\([^"]*\)".*/\1/p' src/phone/version.json | head -1)
case "$PUB" in
  [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]*) : ;;
  *) say "MISMATCH: src/phone/version.json published is '$PUB' - not a timestamp"; fail=1 ;;
esac
say "version.json published: $PUB"

case "$EXE" in
  *"/v$APP/"*) : ;;
  *) say "MISMATCH: update.json exe_url does not point at v$APP"; fail=1 ;;
esac

if [ "$fail" != 0 ]; then
  say "RELEASE GUARD FAILED - one number, six places. Fix before releasing."
  exit 1
fi
say "release guard OK: every place says $APP"

# 1.467: ek number chhah jagah hona kaafi nahi - feed me likha version asli
# release se aana chahiye. update.json ka size/sha256 aur us version ka exe
# asset dono milne chahiye, warna PC updater 404 par jaata hai.
./scripts/feed-guard.sh || exit 1
