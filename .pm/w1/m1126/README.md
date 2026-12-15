# w1 · m1126 — A Free service's paid-only settings show Render's gate

**Worker:** worker1 **Goal:** on a Free web service, Edge Caching and Maintenance Mode are drawn disabled with Render's badge, sentence and Upgrade button, and Pre-Deploy Command is Render's locked input with its tooltip. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | One shared paid-only section state: disabled body, badge, Render's sentence and Upgrade to the service's plan page | 45m | — |
| [t002](t002.md) | Edge Caching and Maintenance Mode use it with Render's sentences | 45m | t001 |
| [t003](t003.md) | Pre-Deploy Command on Free is Render's locked input with its tooltip | 30m | t001 |
| [t004](t004.md) | Eight locales and loading frames | 45m | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 4h**.

## Definition of done

1. On a Free web service, Edge Caching and Maintenance Mode are drawn disabled with Render's badge, "… is only available for paid instances." and an Upgrade button to the service's plan page; a paid service shows neither.
2. On a Free web service, Pre-Deploy Command is locked with the tooltip "Pre-Deploy Command is available for paid instances only."
3. All eight locales, and frames matching the page at 1440 and 390 px; walked on production with a disposable Free web service and on dev-1 with a paid one.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` (2026-12-14: a service's Settings page), verified against Render's bundle and docs and bex's `main` at `39c9e63788`, filed by `/pmx them to w1`. Item 3.
- **Evidence (2026-12-14):** Render's public dashboard bundle, read 2026-12-14 without sign-in (entry `index-CyDLP_q0.js`, 504 chunks; the Settings page is in `index-C1TLYQNg.js`). Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here. Maintenance Mode on Free: `disabled:!0`, an upgrade callout with "Maintenance mode is only available for paid instances." and `Upgrade` to `${service}/plan`. Edge Caching on Free: the same with "Edge Caching is only available for paid instances.". Pre-Deploy: `GatedInput` with tooltip "Pre-Deploy Command is available for paid instances only.". bex's three use their own sentences, and Maintenance Mode has no Upgrade.
- **Not a duplicate of:** [w4/m727](../../w4/done/m727/README.md) (Free notices on Events, Deploys and General only); [w5/m928](../../w5/blocked/m928/README.md) owns which plan the gates read (running or saved) and is unshipped. This milestone changes only how a gate looks, so the two can land in either order; whichever lands second keeps the other's predicate.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); an upgrade path where Free blocks a setting.
- **Expected outcome:** a Free user sees Render's explanation and a one-click way to upgrade on each paid-only setting.
- **Why now:** it shares the Settings page and its frames with [w1/m1125](../blocked/m1125/README.md) and [w1/m1127](../m1127/README.md).
- **Render parity:** included: the dashboard changes; no API change.
