# w22 · m904 — The render-schema drift job notices Render SDK and Terraform releases and the enum values and fields their generated clients add

**Worker:** worker22 **Goal:** a Render SDK or Terraform provider release past bex's pins, or a new enum value or field in Render's generated clients for an operation bex serves, turns the drift job red within a day, naming the source. **Status:** blocked (t001–t003, t005, t006 done; t004's green dispatch on `main` and t007 wait for w2/m910's re-pin of Render's 2026-12-09 OpenAPI and w22/054's Terraform provider pin)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Fail when the SDK harness pins or the Terraform provider pin trail Render's latest release, as the CLI check does, with `.test.sh` cases — **DONE** | 1h | — |
| [t002](done/t002.md) | For operations bex serves, compare the latest SDK's and the pinned CLI's generated enum values, parameters and fields with the pinned OpenAPI, and list those not yet acknowledged — **DONE** | 2h | t001 |
| [t003](done/t003.md) | Acknowledge the 2026-12-09 findings in the client ledger, each pointing at its board item — **DONE** | 30m | t002 |
| [t004](t004.md) | Run the job daily; dispatch it on `main` with injected drift (red) and without (green) | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h**.

## Definition of done

1. `scripts/render-schema-drift.test.sh` has cases where a trailing SDK harness pin, a trailing Terraform provider pin, a new enum value and a new field each make the script exit non-zero with an `::error` naming the client, the release and the value; each passes once acknowledged.
2. Run against today's upstream with t003's acknowledgments, the script exits 0; with one acknowledgment removed it exits non-zero naming that value.
3. `.github/workflows/render-schema-drift.yml` runs daily, and a `workflow_dispatch` run on `main` is green, its run id recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of w22` (2026-12-09, item 2), filed by `/pmx them to w22`. `scripts/render-schema-drift.sh` (weekly, `cron: "17 6 * * 1"`) compares the Blueprint schema, the webhook enum, REST operations, the CLI release (`lego/cli/UPSTREAM_RENDER_CLI.md`) and client-only operations (`:241`–`:393`, ledger `docs/render-artifacts/render-client-operations.md`). It never reads `scripts/render-sdk-compat.sh:38-39` (`python_sdk_version=1.13.0`, `typescript_sdk_version=1.13.0`) or `scripts/terraform-provider-verify.sh:32` (`provider_commit=06af456d…`, tip on 2026-11-16), and it compares operations only, not the enum values and fields inside them.
- **Missed this week:** the `session` run operation in the SDK's generated client (2026-12-03; w22/053); Terraform provider v1.9.2 (w22/054); SDK Python v1.14.0 and TypeScript v1.14.0/v1.15.0 (w22/052); four audit-log events in SDK v1.14.0 (w22/m903).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) gap 15 (drift watch); ADR018's Render client rows.
- **Expected outcome:** Render's client releases reach the board within a day instead of being found by a brainstorm.
- **Why now:** Render shipped three SDK releases in six days (2026-12-03 to 12-09), and four of their changes went unnoticed.
- **Render parity task:** omitted. This is CI tooling with no REST, GraphQL, MCP or dashboard change.
