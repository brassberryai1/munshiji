# AGENTS.md - rules every AI (and every person) must follow in this repo

This file is read automatically by AI coding tools (Codex, Claude Code, Cursor,
Copilot, Gemini, Hark and others). `CLAUDE.md`, `.cursorrules` and
`.github/copilot-instructions.md` point here. **Follow all of it, every time.**
The full standard is `docs/FLAWLESS-REPO-WORKFLOW.md`; coding behaviour is in
`docs/CLAUDE.md`. Read both before changing anything.

## 0. Start and end of every session (owner's rule, 25 Dec 2026)

- **First, before any code:** read `docs/HANDOFF-GUIDE.md` (how to do each pending item and the 4-pass check), then `docs/PENDING.md` and the newest open GitHub issue titled "Pending after ...".
  Tell the owner, in short, what was done last time and what is next, then **ask which item to do**. Do not start on your own.
- Items under "Needs a decision" wait for the owner's answer. Items under "Older ideas" were not re-checked: look at the code first.
- Watch your session / token limit. At about 90% stop starting new edits; commit only working code (tests pass), push,
  and open a new issue "Pending after <version> (<commit>)" listing done, pending, and where you stopped.
- **Before the last push:** update `docs/PENDING.md` (tick what you finished with commit + version, add new pending work,
  rewrite "Where the last session stopped"). That file is the one list; never leave pending work only in chat.
- Never write a token, password or key in code, commits, issues or reports.
- **PC and phone together, every time:** any feature or fix that shows on screen goes into both `src/ui.html` (PC) and `src/phone/index.html` (phone) in the same release, including touch (tap must do what mouse hover does). If one side truly cannot have it, write why in the commit and in `docs/PENDING.md`.

## 1. Core idea (non-negotiable)

- **Predictability** - explicit inputs, outputs, and errors. Never fail silently.
- **Cleanliness** - unused file, branch, or dependency? Delete it. Git history is the backup.
- **Separation** - code, config, secrets, and runtime data never mix.

## 2. Writing code

- Validate inputs early; fail loudly with the step, the input, and the reason.
- One responsibility per file/function; keep functions readable on one screen.
- No hardcoded secrets or machine-specific paths.
- Smallest change that solves the asked problem; touch nothing else (see `docs/CLAUDE.md`).
- Before every commit, in `src/`:
  - `go vet ./...`
  - `go test ./...` (read-only build) **and** `go test -tags write ./...` (write build) - both must pass.
  - Test the happy path and at least one failure path for what you changed.

## 3. Data and secrets - this repo is PUBLIC

- Never commit: tokens, API keys, passwords, `.env`, Tally exports, `hisab-data.json`, settings files, logs, caches, or any customer detail (GSTIN, PAN, bank A/c, signature, letterhead, phone numbers).
- Customer details are read from the user's PC at run time (`privateDir()`), never baked into source or the exe.
- Run `git status` before every push; nothing temporary or sensitive may be staged.
- Run `sh scripts/leak-check.sh` before every push (CI runs it too): it fails on a GSTIN, PAN, mobile number or data/secret file. Only made-up values go in `scripts/leak-allow.txt`.
- A leaked secret: revoke/rotate first, then purge it from history. Deleting the file is not enough.

## 4. Munshiji-specific rules

- **Version bump, every release** - all of these move together to the same `1.<build>`:
  `src/build.go` (`AppVersion`), `src/phone/index.html` (`BUILD:` comment, `var BUILD`, footer `v1.x`),
  `src/phone/sw.js` (cache name), `src/phone/version.json`, and `update.json`
  (`version`, `exe_url`, `sha256`, `size`, `notes`). `phonezip_test.go` fails if the phone page and `AppVersion` differ.
- **Phone page: edit `src/phone/` only**, then run `./src/phone/sync-root.sh` and commit both sides. Never hand-edit the root copies.
- **Windows exe**: in `src/`, `GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o ../Munshi-<version>.exe .` with the Go version in `src/go.mod`. The shipped exe is the **read-only build** (no `-tags write`): it never writes to Tally.
- **The exe goes to GitHub Releases, never into git** (since 1.418, 25 Dec 2026; each exe is ~15 MB and the repo history was ~400 MB). For each release: create release `v1.<build>` on the release commit, upload `Munshi-<version>.exe` as its asset, and set `update.json` `exe_url` to `https://github.com/brassberryai1/munshiji/releases/download/v1.<build>/Munshi-<version>.exe` with that file's `sha256` and `size`. `*.exe` is in `.gitignore`; do not commit one.
- Comments explain the *why* and carry the version that introduced them (`// 1.392: ...`), matching the existing style.
- Every release commit message starts with the version and says what changed and why.

## 5. Repository layout

```
/                      GitHub Pages site the phone and updater read (index.html, sw.js, drive.js,
                       version.json, update.json, manifest, icons; the exe lives on GitHub Releases)
src/                   Go application + its *_test.go files, ui.html, phone/ (phone page source)
src/testdata/, src/dummybooks/   test fixtures (small, no real customer data)
docs/                  setup, build, audit notes, this workflow
scripts/               helper automation (find-unused.sh)
.github/workflows/     CI: vet, tests (both builds), Windows build
```

## 6. Cleaning up

Follow the walkthrough in `docs/FLAWLESS-REPO-WORKFLOW.md`: `git status` -> `scripts/find-unused.sh` ->
`git grep` each candidate -> delete -> build + both test runs -> separate `chore:` commit.
Never rename files to `_old`/`_v2`. Never mix cleanup with feature work.
