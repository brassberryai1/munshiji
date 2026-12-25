# Munshiji

**Rules for anyone (human or AI) changing this repo: read [`AGENTS.md`](AGENTS.md) first.** The full standard is [`docs/FLAWLESS-REPO-WORKFLOW.md`](docs/FLAWLESS-REPO-WORKFLOW.md).

This repository contains the Munshiji phone app and its application source.

The live phone page is served from the repository root. The Go application source is in `src/`, and project documentation is in `docs/`.


## The phone page: edit src/phone only

`src/phone/` is the only place to edit the phone page, its service worker
(`sw.js`), its Drive helper (`drive.js`) and its `version.json`. The copies of
those four files at the repository root are generated from `src/phone/` and are
served to the phone by GitHub Pages.

After any change in `src/phone/`, run:

```sh
./src/phone/sync-root.sh
```

and commit both sides. Do not edit the root copies by hand: on 25 Dec 2026 the
root `index.html` was edited while `src/phone/index.html` was left behind, and
the phone kept showing the older build.
