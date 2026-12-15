# w1 · m1127 — Edge Caching shows when it was last purged and by whom, with Render's dialogs

**Worker:** worker1 **Goal:** a paid web service's Edge Caching section reads as Render's: its description, Cacheable File Types, a Last purged row (time and who, or Never) beside Purge cache, and Render's enable and purge dialogs. **Status:** blocked (t001–t003 and t005–t007 done in `29aeec6e94`; t004 waits for its production walk, then t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The section reads the newest edge cache enable or purge event, with its trigger — **DONE** | 45m | — |
| [t002](done/t002.md) | Render's description, Cacheable File Types, and the Last purged row beside Purge cache — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Render's enable and purge dialogs, after checking bex's request logs skip cached hits — **DONE** | 45m | t002 |
| [t004](t004.md) | Eight locales and loading frames | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 4h30m**.

## Definition of done

1. A paid web service's Edge Caching section shows Render's description, Cacheable File Types field and help, and, while caching is on, "Last purged" with Render's tooltip: "<relative time> by <member>" after a member's purge, the time alone after a deploy's purge, "Never" when the newest event is the enable.
2. Turning caching on from None opens Render's "Enable edge caching?" dialog with its Note on Logs and Metrics, each sentence true of bex (t003); moving between caching options opens no dialog; Purge cache opens Render's "Purge edge cache?" dialog with "Confirm and purge".
3. All eight locales, and frames matching the section at 1440 and 390 px; walked on dev-1, and on production if a first-party paid service with caching exists.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` (2026-12-14: a service's Settings page), verified against Render's bundle and docs and bex's `main` at `39c9e63788`, filed by `/pmx them to w1`. Item 4.
- **Evidence (2026-12-14):** Render's public dashboard bundle, read 2026-12-14 without sign-in (entry `index-CyDLP_q0.js`, 504 chunks; the Settings page is in `index-C1TLYQNg.js`). Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here. The Edge Caching section component queries the newest enable or purge service event and draws "Last purged" from it; its strings are quoted in t002 and t003. bex's `edge-caching-section.tsx` has its own copy, no Last purged row, and a widen dialog Render does not have.
- **Not a duplicate of:** `/pm-search` finds no item for the Last purged row or the dialogs; [w9/m345](../../../w9/done/m345/README.md) gave the events their Render triggers, which this milestone reads.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a team can see whether and when the cache was purged and who did it, and knows before enabling that cached hits skip its logs.
- **Why now:** the events this needs already exist, and the page is being reworked by [w1/m1125](../m1125/README.md) and [w1/m1126](../../done/m1126/README.md).
- **Render parity:** included: the dashboard changes, and t001 may add a system purge event, which reaches REST, GraphQL and MCP's event lists. t001 found that Render's section reads a deploy's purge from its `DeployStarted`, so bex reads `deploy_started` too and no event was added (2026-12-14).
