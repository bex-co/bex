# w6 · m870 — A service's Metrics page filters on several status codes, hosts and paths, draws Disk Usage, and reads Render's empty states

**Worker:** worker6 **Goal:** the per-service Metrics page takes Render's multi-value request filters with path suggestions, so a Render Metrics link keeps every filter, draws Disk Usage for a service with a disk, and shows Render's empty states. **Status:** blocked (t001–t009 done, shipped in `a9cc281bab` and `800eca5a8b`; t010 checks the Definition of done on production once a pin carries them)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [GraphQL metrics takes several STATUS_CODE, HOST and PATH values, ORed as on REST](done/t001.md) — **DONE** | 45m | — |
| t002 | [The status code, host and path filters are multi-selects whose URL keeps every value](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [The Path filter suggests the service's paths and takes patterns like /api/*](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [A service with a disk draws Disk Usage on its Metrics page](done/t004.md) — **DONE** | 1h15m | — |
| t005 | [A suspended or just-created service's Metrics page reads Render's empty states](done/t005.md) — **DONE** | 30m | — |
| t006 | [ADR018 and the metrics-page capture say what the page draws](done/t006.md) — **DONE** | 15m | t003, t004, t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](t010.md) | 10m | t008, t009 |

## Definition of done

- **Filters:** opening a service's Metrics page with `?s=500,502` shows both status codes selected, and GraphQL returns requests for both. Host and Path keep every comma value the same way. The Path filter offers the service's recent paths and accepts `/api/*`, and Reset clears the filters.
- **Disk Usage:** a service with a persistent disk shows Disk Usage with "Size N GB" on its Metrics page.
- **Empty states:** a suspended service reads "Metrics aren't available for suspended services", and a service created less than 30 minutes ago reads "No activity to show", in all 8 locales.
- **Tests:** dashboard tests cover each; a backend test covers several GraphQL filter values.

## Implementation notes (2026-12-09)

- **t001 was already met:** w34/010 (`ffc0499035`) and w4/401 had made GraphQL keep and OR every `STATUS_CODE`, `HOST` and `PATH` value; the milestone's "refuses several STATUS_CODE values" premise was stale. The backend is unchanged.
- **"Limit", not "Size":** Render's bundle draws Disk Usage with a "Limit" link to the service's Disks page and then the size (`${sizeGB} GB`); the Definition of done's "Size N GB" paraphrased it. bex reads "Limit 10 GB", the link going to the Disk tab.
- **Suspended means manually suspended:** Render's predicate is its `User` suspender, so a billing- or crash-loop-suspended service keeps the ordinary empty chart, and a cron job's page has only "No activity to show".
- **Not built here:** Render's third empty state, "No data captured in the last …", is [w37/002](../../../w37/done/002.md).

## Source + Goal linkage

- **Source:** `/pm-brainstorm more one aspect of render parity for w6` 2026-12-07 (metrics), item 3 (the service-Metrics-page agent; the orchestrator re-checked `metrics-search.ts` and the unused suggestions query). Re-verified against `origin/main` at `01848fa2e4` on 2026-12-09: w2/m852–m854 built the *project* Service Metrics page and left the per-service filters, disk chart and empty states as they were.
- **Render:**
  - [service-metrics](https://render.com/docs/service-metrics) (read 2026-12-07): "Teams can filter the graph to include only requests that were sent to a particular host (i.e., domain) or path"; disk metrics show "for … services with an attached persistent disk".
  - Render's public dashboard bundle, read without sign-in at the proposal: `ServiceMetrics-XqeFNSWJ.js` and `service-metrics-utils-C6LwJnIc.js` (2026-12-01 build; the current `ServiceMetrics-CY67cAKI.js` returned 404), `DatabaseMetrics-CY9Xv813.js` and the entry `index-oEQgs4-r.js`. `bash scripts/render-dashboard-ops.sh list` locates the current chunks. Status Code, Host and Path are searchable multi-selects ("Most common" status codes, "Search hosts", a Path picker with server suggestions, "No recent searches" and custom patterns like `/api/*`), with Reset; URL values are comma lists. The Application card draws "Disk Usage" with "Size N GB" when the service has a disk. Empty states: "Metrics aren't available for suspended services"; "No activity to show" for a service created under 30 minutes ago.
- **bex today:**
  - `dashboard/src/features/metrics/lib/metrics-search.ts:136-170`: each `parse*Param` "takes the first valid comma-separated entry", so a link with `?s=500,502` drops 502.
  - Path is a plain text input (`components/network-metrics-card.tsx:352`). The `MetricsPathFilterSuggestions` query (`api/metrics.graphql:91`) is defined and generated but used by no component; w34-routine/m587 left its UI out of scope.
  - GraphQL refuses several `STATUS_CODE` values with a 400 (w4/401).
  - `components/application-metrics-card.tsx` reads no disk metric; the disk chart lives only on the Disk tab (`dashboard/src/features/services/components/disk-section.tsx:232`), and w35/m827's "View all metrics" link from there leads to a page without it. The data is already served (REST `disk-usage`/`disk-capacity`, GraphQL `DISK_USAGE` per resource from w2/m852).
  - Suspended and new services both read "No data in range".
  - Line numbers were read at `51b7f26979` and re-checked at `01848fa2e4`; re-find them with `grep` before editing.
- **Related:** w6/242 normalizes a slashless metrics path filter in `lokiPathFilter`; keep t002/t003 consistent with it.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); ADR018's Core metrics row.
- **Expected outcome:** a Render Metrics link or habit works unchanged on bex, and a disk's usage is on the page Render puts it.
- **Why now:** filters silently drop values today, and the suggestions query is already built but unwired.
- **Not in this milestone:** Render's bundle gates Host and Path filters to Pro and above, while its docs say "Teams"; gating Hobby is a restriction left for the user to decide, not filed. Drag-to-zoom and "Open in logs" are bundle-only and left for a later round.
- **Render parity included:** GraphQL and the dashboard change.

## Parked 2026-12-09

t001–t009 shipped in `a9cc281bab` (with the test fix `800eca5a8b`). The Definition of done is checked on production as the QA user, on a disposable web service with a disk in bex's `bex-canary` fixture workspace, deleted afterwards, so the milestone waits for a production pin that carries `800eca5a8b`; `/loopx` resumes it then and t010 walks it: `?s=500,502` opens with both picked and GraphQL answers both, Host and Path keep their comma values, Path suggests the service's paths and takes `/api/*`, Reset clears the filters, Disk Usage shows "Limit N GB", a service created under 30 minutes ago reads "No activity to show", and a suspended one "Metrics aren't available for suspended services".
