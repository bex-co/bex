# w1 · m1126 — A Free service's paid-only settings show Render's gate

**Worker:** worker1 **Goal:** on a Free web service, Edge Caching and Maintenance Mode are drawn disabled with Render's badge, sentence and Upgrade button, and Pre-Deploy Command is Render's locked input with its tooltip. **Status:** done (t001–t003 and t005–t007 in `e258d21c03`; t004's production walk on pin `e65ee82b85b8` on 2026-12-15, then t008 closed out)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | One shared paid-only section state: disabled body, badge, Render's sentence and Upgrade to the service's plan page — **DONE** | 45m | — |
| [t002](done/t002.md) | Edge Caching and Maintenance Mode use it with Render's sentences — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Pre-Deploy Command on Free is Render's locked input with its tooltip — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Eight locales and loading frames — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 4h**.

## Definition of done

1. On a Free web service, Edge Caching and Maintenance Mode are drawn disabled with Render's badge, "… is only available for paid instances." and an Upgrade button to the service's plan page; a paid service shows neither.
2. On a Free web service, Pre-Deploy Command is locked with the tooltip "Pre-Deploy Command is available for paid instances only."
3. All eight locales, and frames matching the page at 1440 and 390 px; walked on production with a disposable Free web service and on dev-1 with a paid one.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` (2026-12-14: a service's Settings page), verified against Render's bundle and docs and bex's `main` at `39c9e63788`, filed by `/pmx them to w1`. Item 3.
- **Evidence (2026-12-14):** Render's public dashboard bundle, read 2026-12-14 without sign-in (entry `index-CyDLP_q0.js`, 504 chunks; the Settings page is in `index-C1TLYQNg.js`). Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here. Maintenance Mode on Free: `disabled:!0`, an upgrade callout with "Maintenance mode is only available for paid instances." and `Upgrade` to `${service}/plan`. Edge Caching on Free: the same with "Edge Caching is only available for paid instances.". Pre-Deploy: `GatedInput` with tooltip "Pre-Deploy Command is available for paid instances only.". bex's three use their own sentences, and Maintenance Mode has no Upgrade.
- **Not a duplicate of:** [w4/m727](../../../w4/done/m727/README.md) (Free notices on Events, Deploys and General only); [w5/m928](../../../w5/blocked/m928/README.md) owns which plan the gates read (running or saved) and is unshipped. This milestone changes only how a gate looks, so the two can land in either order; whichever lands second keeps the other's predicate.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); an upgrade path where Free blocks a setting.
- **Expected outcome:** a Free user sees Render's explanation and a one-click way to upgrade on each paid-only setting.
- **Why now:** it shares the Settings page and its frames with [w1/m1125](../../blocked/m1125/README.md) and [w1/m1127](../../blocked/m1127/README.md).
- **Render parity:** included: the dashboard changes; no API change.

## Triage (2026-12-14, `/loopx w1`)

**Work.** The premise held on `main` at `00ed86b4f1`: `edge-caching-section.tsx` drew "Edge caching is not available for free web services." with an "Upgrade compute plan" link, `maintenance-mode-section.tsx` drew "Maintenance mode is available on paid web service plans." with no upgrade, and `deploy-card.tsx` disabled the Free Pre-Deploy row with "Pre-deploy commands are available on paid plans." under it. Render's bundle, crawled again the same day (entry `index-DIMk472h.js`, 504 chunks), still has the three sentences, the `disabled` section with its `BillingPaywallFooter` and the `GatedInput`. DoD 3's production walk needs these commits on production, so the milestone parks on the pin once the rest has shipped.

## Unblock (2026-12-15, `/loopx w1`)

- **Affected:** t004 (its production walk) and t008.
- **Source:** verified evidence, no user decision. The newest pin on `origin/main` is `02e4a6c9e7` (`chore(deploy): pin platform images to e65ee82b85b8`), and `git merge-base --is-ancestor e258d21c03 e65ee82b85b8` succeeds. Production's `dashboard` Deployment runs the image that pin names (`bex-dashboard@sha256:cc677e70a5c8…`).
- **Remaining gates:** none. The walk needs one Free fixture, so it spends nothing. `bex-canary` is a Scale workspace, and production does not yet carry `58ac6dad61`, so its Settings frame still leaves out Log Stream and draws Networking's below-Scale view ([w1/m1125](../../blocked/m1125/README.md)'s gate); the walk tells those apart from this milestone's sections.
- **Next:** t004's production walk as written, then t008 closes the milestone when DoD 3 holds.
- **Outcome (same day):** the walk held in all 16 runs ([t004](done/t004.md)), and the milestone closed.
