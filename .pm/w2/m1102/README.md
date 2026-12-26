# w2 · m1102 — Postgres, read replica and Key Value Info pages carry Render's Log Stream section

**Worker:** worker2 **Goal:** on Pro and Scale, an Admin sets, edits and resets a Postgres's, a read replica's and a Key Value's log stream override from its Info page, as Render's datastore Info pages offer, so an override set over the API or Terraform can be seen and changed in the dashboard; and a one-off job past log retention points to Log Streams as Render's notice does. **Status:** todo (t006 walks dev-2, which is up with no FAIL since 2026-12-26; then t010)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read Render's datastore Log Stream section and the Jobs Log Streams sentence from its public dashboard bundle — **DONE** | 40m | — |
| [t002](done/t002.md) | Generalize `ServiceLogStreamSection` and `OverrideDialog` to any override resource — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Postgres Info shows the section for the primary and each read replica — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Key Value Info shows the section after Networking — **DONE** | 30m | t002 |
| [t005](done/t005.md) | A one-off job past log retention shows Render's Log Streams sentence — **DONE** | 20m | t001 |
| [t006](t006.md) | Walk it on dev-2 per plan and role, and update the artifacts and ADR018 § Logs | 45m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, ~5h40m**.

## Definition of done

1. On dev-2, an Admin of a Scale workspace sets a redirect, edits it and resets it from the Info page of a Postgres, of one of its read replicas and of a Key Value; GraphQL `logStreamSettings` lists each by `resource.id` after each step, and the Observability page's Overrides list links each row to its section.
2. On Pro only "Don't forward this service's logs" is offered; on Hobby the section is absent; a non-Admin's menu is disabled with Render's tooltip.
3. A one-off job past the plan's log retention shows Render's Log Streams sentence, linking to `/observability#log-streams`.
4. `postgres-dashboard.md`, `key-value.md` and `one-off-jobs-page.md` describe what was built and no longer call it a non-goal; the ADR018 _Log streams (external drains)_ row names the datastore sections. `yarn lint && yarn test` in `dashboard/` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-13), item 2, filed by `/pm to w2`.
- **Render:** Postgres Info has "a log stream override" after Networking ([postgres-dashboard.md:48](../../../docs/render-artifacts/postgres-dashboard.md)), and so does Key Value Info ([key-value.md](../../../docs/render-artifacts/key-value.md) § Info, item 5); Render's Overrides list links a Postgres or Key Value to its own page with `settings#service-log-stream` ([observability-page.md](../../../docs/render-artifacts/observability-page.md)). Render's jobs notice ends "Use Log Streams to ship logs in real time to your logging provider." ([w6/265](../../w6/done/265.md)).
- **Verified in code (`92d4cfffb2`):** only `routes/services.$serviceId.settings.tsx` renders `ServiceLogStreamSection`; `databases.$databaseId.info.tsx` and `keyvalue.$keyValueId.info.tsx` have none. The API takes datastore and replica ids since w22/m1041 (ADR129 D8c, D8d), and w6/280 removed editing from the Overrides list, so an override set over the API or Terraform on a datastore cannot be changed or reset in the dashboard.
- **Stale omissions:** `postgres-dashboard.md:90`, `key-value.md:33` and `:75` still omit the override as a DO_NOT_DO non-goal, and `one-off-jobs-page.md:30` skipped the sentence because bex had no Log Streams page; external drains were reopened on 2026-12-10 ([DO_NOT_DO.md](../../DO_NOT_DO.md)) and w6/m1004 built the page.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR129](../../../docs/ADR129-telemetry-streams.md) D8, D8c, D8d.
- **Expected outcome:** every override bex stores can be seen and changed where Render's dashboard puts it.
- **Why now:** Render's Terraform provider sets `log_stream_override` on datastores against bex already (ADR129, Run Q), so such overrides exist with no dashboard home; the stale omissions would make a later brainstorm reject this as a non-goal.
- **Render parity task:** included (t007). The dashboard changes; the GraphQL, REST and MCP override surfaces it reads must agree with it.

## Gate correction (2026-12-26)

- **Source:** existing rule, not a user decision. AGENTS.md pre-approves local dev environments, `scripts/dev-env.sh <N>` and `scripts/mock-cluster.sh`, destructive recovery included, so this gate was never the user's: a worker runs `bash scripts/dev-env.sh 2 up` until `bash scripts/dev-env.sh 2 status` shows no FAIL, then walks.
- **State on 2026-12-26:** the shared kind cluster `bex` was up with a default StorageClass (`local-path`, `[ok]` in the status), and `dev-env.sh 2 up` refreshed dev-2's kubeconfig, whose stale API port had caused the earlier `cluster API not answering` FAIL. Its remaining FAILs were the cluster's API server timing out while the host's load average was about 150; rerun `up` when the host is quieter.

## Unblock record (2026-12-26)

- **Source:** verified finding, not a user decision. `bash scripts/dev-env.sh 2 up` exited 0, and `bash scripts/dev-env.sh 2 status` shows no FAIL: the cluster answers with every node Ready, the default StorageClass is present, and CNPG, Loki, Prometheus and bex-api are ready.
- **Decision:** none needed, and no scope change.
- **Next:** t006's walk, then t010, on dev-2. If dev-2 fails again before the walk, run `bash scripts/dev-env.sh 2 up` (pre-approved) before parking.
