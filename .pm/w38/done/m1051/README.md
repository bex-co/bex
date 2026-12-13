# w38 · m1051 — Enforce billing, protected-environment, and sensitive-access gates on one-off jobs, ephemeral shells, and cron shells

**Worker:** worker38 **Goal:** ensure one-off jobs, ephemeral shells, and cron dashboard shells enforce billing/payment-method gates, Protected Environment Admin restrictions, uncached `RelCanViewSensitive` / `OpClassSensitive` / `KeyServicesEnv` boundaries, and authz-before-decode / chunked empty-body REST framing before creating any `store.Job` or `AppJob`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Wire `ProtectionGuard` into `jobs.Service` and align `CreateEphemeralShell` + `ActionShell` + REST framing with `CreateShellSession`](done/t001.md) — **DONE** | 1h15m | — |
| t002 | [Wire `RequirePlanBilling` into `jobs.Create`, `jobs.CreateEphemeralShell`, `jobs.startCronShell`/`apps.CreateShellSession`, and cron `ActionShell` in `actioncaps.go`](done/t002.md) — **DONE** | 1h15m | t001 |
| t003 | [Add end-to-end backend and API regression tests for Protected Environments, `OpClassSensitive`, scoped API keys, chunked empty-body framing, and billing/payment refusals](done/t003.md) — **DONE** | 1h | t001, t002 |
| t004 | [Render parity — verify access, Protected Environment, scoped-key, framing, and billing gates across REST, GraphQL, MCP, CLI, and dashboard](done/t004.md) — **DONE** | 25m | t001, t002, t003 |
| t005 | [Simplify — run `/simplify` over changed jobs, apps, and api code](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage — verify failure-mode tests fail pre-fix and pass all suites](done/t006.md) — **DONE** | 25m | t005 |
| t007 | [Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- A Developer targeting a Protected Environment service with `POST /v1/services/{id}/ephemeral-shell` receives `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` with zero `store.Job` rows and zero `AppJob` objects created.
- `POST /v1/services/{id}/ephemeral-shell` enforces `OpClassSensitive`, requires `{core.KeyServicesJobs, core.KeyServicesEnv}` in `key_permission_ops.go`, runs uncached `RelCanViewSensitive` authorization before JSON decoding (unauthorized + invalid JSON returns `403`/`404`), and succeeds (`201`) on chunked/HTTP2 requests with an empty body (`ContentLength == -1`). `ActionShell` in `actioncaps.go` requires both `KeyServicesJobs` and `KeyServicesEnv` (matching `apps.ShellKeyActions`).
- A billing-enforced workspace (`409 BILLING_ENFORCED`) or card-less workspace launching paid compute (`402 PAYMENT_REQUIRED`) is refused before writing any `store.Job` or `AppJob` on `POST /v1/services/{id}/jobs`, GraphQL `createJob`, MCP `create_job`, `POST /v1/services/{id}/ephemeral-shell`, and cron `CreateShellSession` (and cron `ActionShell` reports the billing precondition).
- `cd lego/backend && go test ./internal/jobs/... ./internal/apps/... ./internal/api/...` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 1), verified against `origin/main` `dcfaac9296`, [services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md#L61-L62), [protected-environments.md](../../../../docs/render-artifacts/protected-environments.md#L15), and `render.com/docs/projects`.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR024](../../../../docs/ADR024-members.md), [ADR030](../../../../docs/ADR030-pricing.md), and [ADR035](../../../../docs/ADR035-ssh.md) — closes security and billing gaps on **One-off jobs (run a command)** and **SSH into a running instance** (ephemeral & cron shells).
- **Expected outcome:** No unauthorized Developer, under-scoped OAuth/API key, or billing-enforced/card-less workspace can launch billed `AppJob` compute or strand 10-minute orphan ephemeral-shell pods, and HTTP/2 or chunked CLI calls without `Content-Length: 0` succeed cleanly.
- **Why now:** `w6/m998`–`w6/m1001` just opened `AppJob` compute creation to every workspace; closing the live billing-enforcement bypass and 10-minute orphan-pod leak before wider customer adoption prevents abuse and surprise charges.
- **Open product-decision record (recommendation, not user sign-off):** Under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), this milestone keeps `POST /v1/services/{id}/jobs` gated on `can_create` (Developer and up) in Protected Environments because Render's [Protected Environments](https://render.com/docs/projects) documentation restricts Shell/SSH and viewing/editing environment variables to Admins and does not list one-off jobs; only `POST /v1/services/{id}/ephemeral-shell` enforces `requireUnprotected("shell")`. Restricting `jobs.Create` to Admin in Protected Environments is a stricter security variant that requires explicit user sign-off before changing.
- **Render parity closing task:** Included (`t004`) because this milestone enforces customer-facing access, Protected Environment, scoped-key, framing, and billing boundaries across REST, GraphQL, MCP, CLI, and dashboard capability reads.
