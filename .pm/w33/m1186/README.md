# w33 · m1186 — Share a Project log search in a link

**Worker:** worker33 **Goal:** Reopen a Project Application Logs or Request Logs view with the same temporary search, filters and range. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read and write Render’s project log search keys | 30m | — |
| [t002](t002.md) | Synchronize both project viewers with the URL | 40m | t001 |
| [t003](t003.md) | Keep temporary filters inside the saved view’s scope | 30m | t002 |
| [t004](t004.md) | Render parity | 25m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

## Definition of done

- On both log routes, a copied link reopens the same saved view, committed text, allowed chips and time window. A custom UTC range selects the same rows on reload. Live tail reconnects with the same scope.
- Clearing a chip or text removes it from the link. Back, Forward, default-view redirection and old bex custom-range links work without loops or stale filters.
- The saved filter document stays unchanged. Context links keep the view while dropping temporary restrictions. Project Service Metrics links keep their current behavior.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 3, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. [Render project observability](https://render.com/docs/projects#view-logs-metrics-and-task-runs) describes the views. `ProjectLogs-CHTwRsn1.js` passes `searchInUrl` and the saved filter document. `Logs-CMwHyb-y.js` and `log-filters-Dng1Pow1.js` read and replace `q`, JSON label pairs in `l` and the range in `r`.
- **bex:** `project-log-search.ts` keeps the view ID, range and context mark. The viewer stores text and chips locally. The [project observability comparison](../../../docs/render-artifacts/project-observability.md) records this difference. Service and datastore URL work in w3-routine/m707 and w3-routine/163 leaves both project routes uncovered.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../docs/ADR018/logs.md), rows “Application logs” and “Request / HTTP logs”, plus [ADR018 Projects and environments](../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** Copying the URL lets another authorized reader open the same search without editing the saved view.
- **Why now:** The common log URL helpers already parse Render keys. The current route guards silently discard changes that affect only text or chips.
- **Render parity:** Included because project links control both history and live searches.
