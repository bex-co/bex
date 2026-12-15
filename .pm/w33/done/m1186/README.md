# w33 · m1186 — Share a Project log search in a link

**Worker:** worker33 **Goal:** Reopen a Project Application Logs or Request Logs view with the same temporary search, filters and range. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read and write Render’s project log search keys — **DONE** | 30m | — |
| [t002](done/t002.md) | Synchronize both project viewers with the URL — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Keep temporary filters inside the saved view’s scope — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- On both log routes, a copied link reopens the same saved view, committed text, allowed chips and time window. A custom UTC range selects the same rows on reload. Live tail reconnects with the same scope.
- Clearing a chip or text removes it from the link. Back, Forward, default-view redirection and old bex custom-range links work without loops or stale filters.
- The saved filter document stays unchanged. Context links keep the view while dropping temporary restrictions. Project Service Metrics links keep their current behavior.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 3, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. [Render project observability](https://render.com/docs/projects#view-logs-metrics-and-task-runs) describes the views. `ProjectLogs-CHTwRsn1.js` passes `searchInUrl` and the saved filter document. `Logs-CMwHyb-y.js` and `log-filters-Dng1Pow1.js` read and replace `q`, JSON label pairs in `l` and the range in `r`.
- **bex:** `project-log-search.ts` keeps the view ID, range and context mark. The viewer stores text and chips locally. The [project observability comparison](../../../../docs/render-artifacts/project-observability.md) records this difference. Service and datastore URL work in w3-routine/m707 and w3-routine/163 leaves both project routes uncovered.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../../docs/ADR018/logs.md), rows “Application logs” and “Request / HTTP logs”, plus [ADR018 Projects and environments](../../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** Copying the URL lets another authorized reader open the same search without editing the saved view.
- **Why now:** The common log URL helpers already parse Render keys. The current route guards silently discard changes that affect only text or chips.
- **Render parity:** Included because project links control both history and live searches.

## Verification, 2026-12-15

- Rechecked Render’s public project and log filter bundles and its [project guide](https://render.com/docs/projects#view-logs-metrics-and-task-runs). [The comparison](../../../../docs/render-artifacts/project-observability.md#sharing-a-project-log-search) covers the keys and the separate saved scope.
- Exercised the Application Logs and Request Logs routes in local Chromium at 1280 × 844 and 390 × 844. A link without a view selected the first matching view, preserving a UTC range and numeric text. Submitting a level and escaped text, reloading the copied URL and comparing the sole history query reproduced its exact variables. Live tail reopened with the saved environment and temporary filters. A simulated conflicting level returned a failure until removed. These checks used a disposable Apollo fixture and simulated EventSource connections. No hosted replay was run.
- The original implementation failed 16 focused checks including the two real router paths, first read, default redirect, URL writes and range format. Four further checks reproduced a delayed navigation overtaking a clear, losing a context marker on unchanged input, and a subsecond window collapsing. The 409 focused cases pass, including both page types, Service Metrics, datastore and sandbox tests. New UTC windows use second precision and keep at least one second when both endpoints are in the same second.
- Nine Go tests passed for saved project filtering, permission and conflict refusals, REST, GraphQL, MCP and live subscriptions. No public query or saved document format changed. Dashboard lint and all 17,858 tests passed.
