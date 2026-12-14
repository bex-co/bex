# w38 · m1054 — Align the dashboard One-Off Jobs page, Billing-role nav/page gate, embedded job logs, and GraphQL job timestamps with Render's bundle

**Worker:** worker38 **Goal:** match Render's One-Off Jobs bundle by gating the sidebar entry and page on activity access (`Billing` role hidden), removing the Instance filter and live-tail stall from embedded job logs, gating Free upgrade prompts behind access checks, and returning `null` for unset GraphQL `Job.startedAt`/`finishedAt`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add `"services.navJobs"` to `ACTIVITY_TABS`, wrap `ServiceJobsPage` in `<ActivityGate>`, and check access before showing `ServiceUpgradeDialog` on Free services](done/t001.md) — **DONE** | 45m | — |
| t002 | [Add `hideInstanceFilter` to `LogViewer`/`LogFilterBar` and transition `JobLogs` off `LIVE_TAIL` to `[createdAt - 1m, finishedAt + 1m]` once `job.finishedAt` arrives](done/t002.md) — **DONE** | 1h | — |
| t003 | [Return `nil` instead of `""` for unset `Job.startedAt`/`finishedAt` in `lego/backend/internal/jobs/graphql.go` and update GraphQL/dashboard tests](done/t003.md) — **DONE** | 30m | — |
| t004 | [Render parity — verify One-Off Jobs page, Billing-role nav/page gating, embedded job logs, and GraphQL timestamps against `one-off-jobs-page.md`](done/t004.md) — **DONE** | 25m | t001, t002, t003 |
| t005 | [Simplify — run `/simplify` over changed dashboard jobs/logs and backend GraphQL code](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage — verify Billing-role gating, embedded log range transition/no-instance query, and GraphQL null timestamps fail pre-fix and pass all suites](done/t006.md) — **DONE** | 25m | t005 |
| t007 | [Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- With `activityDenied = true` (`Billing` role), the service sidebar omits **One-Off Jobs** and navigating directly to `/services/$id/jobs` renders `<ActivityGate>`'s permission state rather than a load-error alert or Free upgrade modal.
- Opening a job row on the One-Off Jobs page issues zero `logLabelValues(label: "instance")` queries and renders no Instance filter control; opening a running job starts on Live Tail and automatically switches to `[createdAt - 1m, finishedAt + 1m]` once `finishedAt` arrives (preserving a user-selected custom range).
- GraphQL `jobs(serviceId)` and `cancelJob` return `null` (not `""`) for unset `startedAt`/`finishedAt`, matching REST/MCP omission.
- `cd lego/backend && go test ./internal/jobs/...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 4), verified at `origin/main` `dcfaac9296` against [one-off-jobs-page.md](../../../../docs/render-artifacts/one-off-jobs-page.md) and coordinated with open backend milestone [w33/m1049](../../../w33/done/m1049/README.md) (whose `t004` explicitly left dashboard tabs out of scope).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) — completes the dashboard and GraphQL cells of **One-off jobs (run a command)** ([services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md#L62)).
- **Expected outcome:** The One-Off Jobs page matches Render's bundle on role gating, embedded log controls, live-to-finished log handoff, and GraphQL nullability.
- **Why now:** [w33/m1049](../../../w33/done/m1049/README.md) is denying `Billing` reads on `jobs` in `bex-api`; landing the matching dashboard gate immediately avoids a broken error screen for `Billing` users while closing the two embedded-log bugs from `w6/m999`.
- **Render parity closing task:** Included (`t004`) because this milestone changes customer-facing GraphQL response nullability and dashboard navigation/UI behavior.
