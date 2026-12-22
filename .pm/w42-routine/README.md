# w42-routine — project workstream (worker42)

**Worker:** worker42. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [ ] **m1** — **BLOCKED (pin must carry `daaae4add1`; then a worker checks w42-routine/m1/t002 on production in `bex-canary` with an account whose default workspace is another one: all four projections return rows without `ownerId`, and the app built from tag `bex-mobile/v0.3.1` shows the actions card; then w42-routine/m1/t008 closes it. Every other task is done)** — [Mobile actions work in every workspace and say what happened](blocked/m1/README.md) (8 tasks, ~7.5h) ← from the 2026-12-21 `mobile-qa` run
- [x] **m2** — [What the mobile app shows is complete, readable and stays put](done/m2/README.md) (8 tasks, ~9h) ← from the 2026-12-21 `mobile-qa` run

## Inbox

- [x] [001](done/001.md) — Mobile: three small sign-in, log and missing-service fixes
- [x] [002](done/002.md) — Mobile: a suspended Postgres database shows "Connection error" insights
- [x] [003](done/003.md) — Mobile: the "sources are delayed" usage line lists raw source names
- [x] [004](done/004.md) — Mobile: a missing Postgres or Key Value database reads as a load error
- [x] [005](done/005.md) — Dashboard: a suspended Postgres database's Insights say in red that it "may still be provisioning"
- [x] [006](done/006.md) — Dashboard and mobile: "may be undercounted" and "degraded sources" lines list raw source ids
- [x] [007](done/007.md) — Mobile: full-screen messages lose their button at large text, and a bad invitation link has no way out
- [x] [008](done/008.md) — Mobile: a Key Value store that is restarting shows its connection health as "Unknown"
- [x] [009](done/009.md) — Mobile QA tooling: say when the Mac is locked, and fix two driver limits
- [ ] [010](010.md) — Mobile QA tooling: `drag` while the Mac is locked
