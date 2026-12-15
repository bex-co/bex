# w33 · m1197 — Name each service variable and group link in Blueprint sync review

**Worker:** worker33 **Goal:** Let a reviewer distinguish added keys, updated keys and new group links without exposing variable values. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Identify service variable writes and new group links — **DONE** | 45m | — |
| [t002](done/t002.md) | Preserve visibility on plan creation and later reads — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Expose optional variable details on the existing plan fields — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Render the service changes as separate localized sentences — **DONE** | 40m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 35m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

8 tasks, about 4h15m including 2h50m of implementation.

## Definition of done

- For a readable service gaining a group, two new variables and one changed variable, the plan shows one group addition, two key creations and one key update, each named. Unchanged keys produce no row.
- One service action owns those rows and its error appears once. Historical plans without detail and changes whose effect cannot be established keep an accurate summary. Build Source and environment group edits retain their own summary behavior.
- The new detail never includes values. Restricted reads of new and stored plans preserve the current visibility rules. A caller who cannot compare values sees the same result for a matching and a differing literal.
- The same plan is understandable before approval and after apply. An update does not prompt for `sync: false`, claim a retained key was deleted or regenerate an existing value.

## Source + Goal linkage

- **Source:** Blueprint sync review, item 2, 2026-12-14. Independently checked against bex `29aeec6e94` and [Render’s public dashboard](https://dashboard.render.com/) bundle `index-DIMk472h.js` (SHA-256 prefix `05b1d24956d26063`). [Render’s Blueprint reference](https://render.com/docs/blueprint-spec#environment-variables) describes variables and group links. The [dashboard action table](../../../../docs/render-artifacts/blueprint-pages.md#L126) and the current `UpdateService` rendering show variable creation, variable update and group addition separately. The evidence for per-key rows applies to service edits.
- **Current behavior:** w36/m952 detects writes in `plannedEnvWrites` and names some in `action.message`. The sync page uses the single `envVars` field for an ordinary update. `blueprint-sync-actions.test.tsx` explicitly expects that generic sentence even when the action names a key and group. Preserve w33/m976’s masking, w33/m1144’s initial-only prompts and w33/033’s handling of existing generated keys. w33/m960 owns dropped-key behavior and w33/m804 owns rollout ordering.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018, Blueprint / `render.yaml` IaC](../../../../docs/ADR018/deployment-sources-iac.md#L23) and [Environment & config, Env vars and Environment groups](../../../../docs/ADR018/environment-config.md).
- **Expected outcome:** A reviewer can tell which configuration changes the sync intends to make, and existing clients can consume the names without parsing English messages.
- **Why now:** The planner now distinguishes these writes, but the dashboard still collapses them. This is the point where a person decides whether to approve a group link or a key change.
- **Scope:** Schedule after `w33/m1196` to reuse the plan field mapping and avoid overlapping edits.
- **Render parity:** Included because reviewers and API clients receive more precise plan information.

## Verification, 2026-12-15

- The [Render comparison](../../../../docs/render-artifacts/blueprint-pages.md#service-variables-and-group-links) records the public client and spec checks. We used local bex fixtures. We did not run a signed-in Render sync or a hosted bex deployment.
- Three Go regressions and four dashboard cases first reproduced the missing detail. The real service planner now records one `envVars` change on the existing update for `web`. It adds the group `shared`, creates `ADDED` and `TOKEN` and updates `APP_ENV`. Repeated plans agree. Matching literals, held generators and later manual entries stay out. Approving the plan required no input and the next plan had no changes. The retained-key test checks both the ownership release and the value left on the service.
- On local PostgreSQL 17 with a simulated cluster and in-memory secret store, REST and MCP returned the same names on the existing raw plan. The two GraphQL reads of the same stored sync retained those names and the service state moved from created to success. A restricted reader saw a possible change both times. The waiting sync’s typed and raw forms also withheld names from a reader without the environment grant or permission to view the service’s keys. Authorized reads still returned the saved plan. Matching and differing hidden literals, with a seed absent or present, gave identical validation output. All three validation adapters agreed on the four changes, restricted detail and a missing database refusal for an existing service.
- Chromium rendered the PostgreSQL fixture’s GraphQL results in both dashboard components at 1280 × 844 and 390 × 844. The four rows linked to the service, the link to the known group resolved, and neither width overflowed. Simulated failure with association and another field showed one failure reason. Historical records, Build Source and group updates retained their summaries. All eight dashboard languages have the new sentences.
- Simplify review found three more failing backend cases and one preview case. The planner now reuses the name set from its literal comparison, reports a known cache change beside an unresolved database reference, and keeps the running image warning in a restricted view. The preview shows each key once. One resource lookup serves the rows of each service update. All 226 Blueprint dashboard tests, the backend suite, Go lint, dashboard lint and all 17,911 dashboard tests passed. An unrelated `TestStopLeavesOtherCommandsRunning/shell` reported that a stopped command was still running once under concurrent load. It passed 16 isolated repetitions and the backend suite passed again on updated main. Approval, application and rollout behavior are unchanged.
