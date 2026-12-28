# w7 · m1099 — A push that breaks a GitOps check is stopped before it lands

**Worker:** worker7 **Goal:** a broken manifest, dashboard or alert rule is refused on the machine that wrote it, instead of turning `gitops (render)` red. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A missing tool warns instead of failing | 10m | — |
| [t002](t002.md) | Rule tests can be picked by the files a push changes | 10m | — |
| [t003](t003.md) | The ship gate runs the GitOps checks | 15m | t001, t002 |
| [t004](t004.md) | Replay the nine past breaks and time the gate | 40m | t003 |
| [t005](t005.md) | Simplify | 15m | t001, t002, t003, t004 |
| [t006](t006.md) | Test coverage | 15m | t001, t002, t003, t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, ~1h55m**, estimated.

## Definition of done

1. At least 7 of the 9 past breaks are refused, and their parents pass.
2. The gate takes at most 60 s at p50 and 120 s at p90 over 30 triggering pushes.
3. A missing tool, a network failure or a failure already on main warns and never refuses.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 3 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Evidence:** in the last 100 runs on main `gitops (render)` failed 9 times, from three deterministic causes and no flake: the overflow pool (4), `prometheus-backup` missing from test data (3), a scrape keep-list (2).
- **The nine to replay** (breaking commit, fixed by): `a3c9a90efe` (`28b66b80e4`), `830aed4255` (`7b141efd90`), `f536beefbe` (`fea6157444`), `51cf430007` (`77a462572f`), `2b5c499580` (`9fee7b9d4a`), `7813fc8e7a` (`d4c04fdc9c`), `016fc7a73a` (`af3ed068e0`, rule test only), `138b5afdcb` (`899f9b1d18`, random test order, missed), `bbddb2d681` (`2dcf2527bf`, a CI-only time budget, cannot be caught).
- **Goal linkage:** a green main, which every parity milestone deploys from.
- **Expected outcome:** fewer red `gitops (render)` runs and `fix(ci)` commits on GitOps files.
- **Why now:** 9 `fix(ci)` commits in 21 days repaired GitOps breaks that no local gate reads, while [w6/m1171](../../w6/done/m1171/README.md) already did this for the scripts.
- **Render parity:** omitted: a ship gate, with no change to an API or a page.
