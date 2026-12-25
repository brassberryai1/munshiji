# Flawless Repo Workflow

The standard for writing reliable programs, managing data safely on GitHub,
keeping this repository clean by deleting unused files, and following a
predictable layout. Every AI and every person working on this repo follows it.
`AGENTS.md` at the repo root holds the short, mandatory version plus the rules
that are specific to Munshiji.

## When to use

- Planning, auditing, or refactoring code so it runs reliably without bugs or dead code.
- Setting up or reorganizing the repository.
- Deciding what data belongs in Git and what never does (`.env`, secrets, caches, large live data).
- Cleaning up old, duplicate, or unused files.

## The core idea

Every line of code, file, and data asset has one clear purpose.

1. **Predictability** - inputs, outputs, and error states are explicit. Never fail silently.
2. **Cleanliness** - if a file, branch, or dependency is not used, delete it. Git history is the backup.
3. **Separation** - code, configuration, secrets, and runtime data never mix.

## Standard layout

```
repo-name/
├── src/                  # Active source code only (no backups or test dumps)
├── tests/                # Automated tests mirroring src/
├── data/                 # Small, static, versioned sample or seed data only
├── docs/                 # Setup notes, architecture, walkthroughs
├── scripts/              # Helper automation (build, lint, cleanup)
├── .github/workflows/    # CI checks (lint, test, build) on push/PR
├── .gitignore            # Blocks secrets, build outputs, caches, temp data
├── .env.example          # Template of required env vars (NO real secrets)
├── README.md             # Purpose, quickstart, run commands
└── <dependency-file>     # One manifest/lockfile (go.mod here)
```

### How Munshiji maps onto it (agreed exceptions)

- **Go tests live next to the code in `src/`** (`*_test.go`). That is how Go works; there is no separate `tests/` folder.
- **The repo root is the GitHub Pages site** that the phone and the PC updater read: `index.html`, `sw.js`, `drive.js`, `version.json`, `update.json`, `manifest.webmanifest`, and icons. These stay at the root on purpose. The exe is not in git: it is a GitHub Release asset that `update.json` points to (since 1.418).
- **Test fixtures** live in `src/testdata/` and `src/dummybooks/` (Go convention) instead of `data/`.
- The app reads no environment variables today, so there is no `.env.example`. Add one the day a variable is introduced.

## Rules for a flawless program

- **Validate inputs early** - check arguments, config values, and file paths at startup, before main logic.
- **Fail loudly with context** - log the exact step, input name, and reason. No bare catch/recover that swallows errors.
- **One responsibility per file/function** - short enough to read on one screen.
- **No hardcoded paths or secrets** - read env vars or relative paths from one config place.
- **Test the happy path and one failure path** before committing.

## Rules for data on GitHub

- **Commit:** source, docs, `.env.example`, small static config, tiny sample data (a few MB) needed for tests.
- **Never commit:** API keys, passwords, `.env`, personal/company databases, Tally data exports, log files, caches (`node_modules/`, `dist/`, `__pycache__/`), large live datasets. **This repo is public** - a customer's GSTIN, PAN, bank account, signature, or letterhead must never be committed; those are read from the user's PC at run time.
- **Branch and commit discipline:** big changes on a feature branch; short imperative commit messages (`fix: handle empty CSV input`); `main` always runnable.
- **Check `.gitignore` first:** run `git status` before any push and make sure nothing temporary or sensitive is staged.

## Walkthrough: delete old and unused files safely

1. `git status` - no uncommitted work you could lose.
2. Find candidates: `*_old.*`, `*_backup.*`, `*_copy.*`, `temp.*`, `test2.*`, old versioned copies (`index-1.385-phone.html`, `sw-1.386.js`, old `Munshi-*.exe`), or files nothing references. `scripts/find-unused.sh` lists them.
3. Search for references (`git grep -n <filename>`) and confirm nothing imports, embeds, serves, or downloads it - including `update.json`, the phone page, and `//go:embed` lines.
4. Delete, then build and run the tests (`go test ./...` and `go test -tags write ./...` in `src/`).
5. Commit the cleanup on its own: `chore: remove unused backup and temp files`.

## Gotchas

- Never rename to `file_old.go` or `file_v2.go` to "keep" it. Delete it; Git history has it.
- Never mix a cleanup commit with a feature commit.
- If a secret was ever committed, deleting it in a new commit is not enough: revoke/rotate it at once and remove it from Git history.
