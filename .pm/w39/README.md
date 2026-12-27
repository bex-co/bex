# w39 — project workstream (worker39)

**Worker:** worker39. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [x] **m1** — [A failed background refresh keeps the loaded page on screen](done/m1/README.md) (8 tasks, ~3h35m) ← `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 1; verified at `12ae5d8f19`)
- [x] **m2** — [Live Metrics charts stay drawn while their window slides](done/m2/README.md) (7 tasks, ~3h20m) ← `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 2; verified at `12ae5d8f19`)
- [x] **m3** — [A failed session check or stalled API shows a retry page, not the login page or a blank tab](done/m3/README.md) (8 tasks, ~3h55m) ← `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 3; verified at `12ae5d8f19`)
- [x] **m4** — [Unsaved work survives a hovered link after a deploy, and the rows Render guards warn before leaving](done/m4/README.md) (8 tasks, ~3h15m) ← `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 4; verified at `12ae5d8f19`)
- [x] **m5** — [The English catalog leaves the client entry chunk](done/m5/README.md) (7 tasks, ~4h10m) ← `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 5; verified at `12ae5d8f19`)
- [x] **m6** — [A workspace has an email of its own for its notices, as on Render](done/m6/README.md) (8 tasks, ~4h05m) ← w39/002 (2026-12-23)
- [x] **m7** — [Search finds the names Render's does and lists them in Render's groups and order](done/m7/README.md) (7 tasks, ~1h20m) ← `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 1; verified at `b18ecc03c1`)
- [x] **m8** — [A search result is a link that shows where it lives, when it last changed and its status](done/m8/README.md) (8 tasks, ~1h40m) ← `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 2; verified at `b18ecc03c1`)
- [x] **m9** — [Search finds environments, webhooks and sandbox groups, and filters by kind, as Render's does](done/m9/README.md) (7 tasks, ~1h25m) ← `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 3; verified at `b18ecc03c1`)

## Inbox

- [x] [001](done/001.md) — Metrics charts dim while they refresh and stay drawn through a range or filter change, as Render's do ← w39/m2/t004 (2026-12-22)
- [x] [002](done/002.md) — Two settings differ from Render's by name or by absence: a webhook's "Destination URL", and a workspace email ← w39/m4/t005 (2026-12-22)
- [x] [003](done/003.md) — Search remembers the last ten results you opened, and `?search=` opens it (~55m; after w39/m8) ← `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 4; verified at `b18ecc03c1`)
- [x] [004](done/004.md) — `[` collapses the sidebar, and it stays collapsed (~50m) ← `/pm-brainstorm one aspect of render parity for w39` (2026-12-24, item 5; verified at `b18ecc03c1`)
- [x] [005](done/005.md) — A changed search query can leave the results scrolled past their first, selected row (~25m) ← w39/m7's production walk (2026-12-27)
- [ ] **006** — **BLOCKED (user, `/unblock w39`: the docs repository's own don't-do list excludes sandbox guides (2026-09-14, repeated 2026-12-14), so pick one: (A) lift that for one page and let a worker push `docs/platform/sandboxes.md`, its sidebar entry and translations to the private `bex-co/eden-cms-v2`; (B) the shortcut opens the CLI reference's sandboxes section instead; (C) leave the shortcut out and sign off the difference)** — [Search offers "Sandboxes docs", as Render's does, once bex.co has that page](blocked/006.md) (~50m once unblocked) ← w39/m9's closeout (2026-12-27)
