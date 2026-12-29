# w6 · m1004 — The workspace's Integrations › Observability page sets log streams and the metrics stream, as Render's dashboard does

**Worker:** worker6 **Goal:** the dashboard has Render's **Integrations › Observability** page at `/observability`. On it a workspace sets its default log stream, overrides a service's stream, and adds a metrics stream destination with each provider's fields, under Render's plan and role rules. Render's docs configure both features only there ([log-streams](https://render.com/docs/log-streams), [metrics-streams](https://render.com/docs/metrics-streams)). **Status:** done 2026-12-12

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Capture Render's Observability page from its dashboard bundle](done/t001.md) — **DONE** | 45m | — |
| t002 | [The `/observability` page, its sidebar entry, and the default log stream](done/t002.md) — **DONE** | 1h30m | t001, w6/m1002/t002 |
| t003 | [Per-service log stream overrides, with Reset to default](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [The Metrics Stream destination form for each provider](done/t004.md) — **DONE** | 1h15m | t001, w6/m1003/t001 |
| t005 | [Walk the page on production, then the dashboard ledgers say what shipped](done/t005.md) — **DONE** | 45m | t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

## Definition of done

- On production, in a disposable workspace, the workspace sidebar's Integrations group has Observability. Its Log Streams section sets, edits and removes the default destination (endpoint and token, the token never shown again). Its overrides list sets a service to "Don't forward" (Pro and higher) or to another destination (Scale and higher), and Reset to default works.
- Its Metrics Stream section adds, edits and removes a destination with each provider's fields, for Pro and higher and Admins only. Lower plans and roles see Render's upgrade or permission state.
- The page reads and writes through m1002's and m1003's APIs, so a change made there shows here and the reverse.
- `/observability` and `/observability#log-streams` in `docs/render-artifacts/dashboard-routes.md`, and the eight log stream and OTel rows of `dashboard-operations.md` (all but `updateLogStreamPreviewSetting`, which stays with the PR-preview divergence), read matched, and the rows read matched with `render-dashboard-ops` raising nothing on them (its unrelated bundle drift is [w6/279](../../279.md)).
- `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 3, verified and filed by the user. Checked against `origin/main` at `2e21afd198`.
  - **Render:**
    - [log-streams](https://render.com/docs/log-streams): "click *Integrations > Observability* in the left pane", then *Log Streams*, *+ Set default*, *Log Endpoint*, *Token*, *Add Log Stream*, overrides with "Don't forward this service's logs" and "Reset to default".
    - [metrics-streams](https://render.com/docs/metrics-streams): "Under *Metrics Stream*, click *+ Add destination*", the provider's fields, and Admins only.
    - The bundle's operations: `logStreamSettings`, `updateLogStream`, `deleteLogStreamSetting`, `ownerLogStreamEligability`, `otelIntegrationForOwner`, `createOtelIntegration`, `updateOtelIntegration` and `deleteOtelIntegration`.
  - **bex at `2e21afd198`:** `/observability` answers 404 and its rows are non-goals (`docs/render-artifacts/dashboard-routes.md:110,273-274`). The operations above are non-goal rows in `dashboard-operations.md`.
- **User decision:** see [m1002](../../blocked/m1002/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a user follows Render's own setup steps on bex's dashboard, with no API call.
- **Why now:** Render documents no other way to configure either feature, so without this page the APIs from [m1002](../../blocked/m1002/README.md) and [m1003](../m1003/README.md) are invisible to most users.
- **Not built:** the "Include logs from preview instances" toggle. PR previews are a signed-off divergence (`.pm/DO_NOT_DO.md`), and `updateLogStreamPreviewSetting` keeps its non-goal row.
- **Render parity task included (t006):** the change is the dashboard surface of m1002 and m1003.

## Unblock record (2026-12-12)

- Source: verified evidence. The newest `chore(deploy): pin platform images to 36c7a41b9a22` on `origin/main` contains `6caa150e0c` (`git merge-base --is-ancestor`).
- Next: t005 walks `/observability` on production with disposable workspaces, then t006–t009.
