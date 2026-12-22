# w1 · m759 — A sandbox's Cost in its details drawer, priced from the rows its bill charges

**Worker:** worker1 **Goal:** a sandbox group's drawer shows each sandbox's Cost beside its Duration, live and ended: what bex's bill charges for that sandbox so far, in USD, read from the same billed usage rows and priced by the same function as an agent session's `outcome.cost` (ADR094 D7). A member or key that cannot read billing sees no Cost. **Status:** done (2026-12-04: every task done; t005's production walk on pin `5eeb1d06dec8` read a disposable sandbox's Cost in `bex-canary` while it ran and after it ended, equal to its billed rows priced and within half a cent per line of its usage line)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api: a sandbox's billed usage, priced by the agent session's sandbox pricing — **DONE** | 1h30m | — |
| [t002](done/t002.md) | GraphQL `Sandbox.cost` on the single sandbox read, withheld without a billing read — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Dashboard: Cost above Duration in the drawer's Details, and its loading frame — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Docs: what bex shows for a sandbox's cost — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Verify: locally, and on production in `bex-canary` — **DONE** | 1h30m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h25m**.

## Definition of done

1. GraphQL `sandbox(id, ownerId) { cost { amountUsd currency } }` answers what the bill charges for that sandbox so far: the sum of its billed usage rows (`resource_kind` sandbox, `service_id` the sandbox id), in `usage_hourly` and `usage_monthly` alike, each kind at the `pricing.yaml` rate the usage estimate rates it at, as an exact decimal string rounded once to the micro-dollar, with `currency` `"USD"` (the only currency bex bills in, `lego/backend/internal/billing/read.go`). It prices through the function an agent session's `outcome.cost` uses (t001); nothing else prices a sandbox.
2. A real-Postgres test pins the figure against the billed rows: rows shown but not billed (CPU and memory before `sandboxUsage.billedFrom`, rows marked `unbilled`), other sandboxes' and other workspaces' rows count for nothing; a compacted month (`CompactUsage`) leaves the figure unchanged; and the figure equals the sum of quantity × rate over that sandbox's charge lines in the usage estimate (`UsageMonthToDate` + `EstimateIncluding`) over the same rows. The estimate shows each line rounded to the cent, so its cents can differ from the figure by up to half a cent per line; the test states that bound rather than comparing rounded cents.
3. `cost` is null, not a refusal, for a caller who cannot read billing: a member without `can_view_billing` (Contributor, Viewer) and an API key whose grant lacks Workspaces Read (`core.KeyWorkspaceSettings`, what `usage` needs). The rest of the sandbox read is unchanged. List reads (`sandboxesForGroup`, `sandboxes`) answer `cost` null: it is computed on the single read, as an agent session's cost is. Tests cover each role and key case. `lego/backend/internal/api/key_permission_ops.go`'s comment says so beside the members-email rule.
4. The drawer's Details show **Cost** directly above **Duration** for a running and for an ended sandbox, in all eight locales, formatted as Render's drawer formats it (USD, two fraction digits, in the reader's number format); the row is absent when `cost` is null. A running sandbox's Cost updates with the drawer's 5 s read. The list's 5 s poll does not ask for `cost`.
5. The Details loading frame has the Cost row exactly when the ready tab will (the caller's `canViewBilling`), at 1440 and 390 px in en, de, es, ja, ko, pt, ru and zh, after a hover, with the read held and on a direct load; nothing moves after mounting, and the window cannot scroll sideways.
6. [sandbox-groups.md § What bex does](../../../../docs/render-artifacts/sandbox-groups.md#what-bex-does-w1m658) no longer says Duration only; [ADR018/bex-ahead-of-render.md](../../../../docs/ADR018/bex-ahead-of-render.md), [ADR023 § Sandbox CPU billed on use](../../../../docs/ADR023-usage-metering.md#sandbox-cpu-billed-on-use-w22m314-adr104-d8) and [ADR094 D7](../../../../docs/ADR094-coding-agent-mcp.md) record what t001–t003 built.
7. `cd lego/backend && go test ./...`, `make lint`, `yarn lint` and `yarn test` pass. Production serves the commits, and the QA user has read a disposable sandbox's Cost in `bex-canary` while it ran and after it ended, matching the usage read's line for it.

## What Render does

- **The drawer has a Cost row and fills it with nothing.** Render's public dashboard bundle (`index-BssDr5Fb.js`, read 2026-12-03 with `scripts/lib/render_dashboard_ops.py`'s crawler) renders the sandbox drawer's General section as Sandbox ID, Group, Plan, then `r.costCents!=null&&(…{label:"Cost",children:Ut(r.costCents)})`, then Duration, Timeout and Idle timeout. The drawer's only model builds it with `costCents:null` (beside `tags:[]` and a source whose `trigger`, `userEmail` and `apiKeyName` are null), so a Render user sees no Cost row today. No GraphQL operation in the bundle reads a sandbox's cost.
- **How it would show one.** `Ut` is `currency-C31S_7NG.js`: `(cents/100).toLocaleString("en-US",{style:"currency",currency:"USD",minimumFractionDigits:2})`, so a cost reads `$0.00`, `$1.23`. The workflow task runs' Cost column uses the same function with seven fraction digits (`Ut(priceCents,7)`).
- **What a sandbox is billed.** Used CPU and allocated memory while it runs, and snapshot storage while suspended ([ADR104 D8](../../../../docs/ADR104-sandbox-render-parity.md), `pricing.yaml` `sandboxUsage` and `sandboxSnapshot`, Render × 0.70).
- **Who may see money.** Render's "View billing details" is Admin, Developer and Billing; its Contributor and Viewer "can't view sensitive fields (billing info, …)" (the w9-routine/m620 reading that `usage.monthToDateAt` cites).

## bex today

Verified 2026-12-03 on main `251457c194`.

- **What the bill charges a sandbox.** The meters write `usage_hourly` rows keyed `(resource_kind sandbox, service_id <sbx-…>)`: `sandbox_cpu_seconds` and `sandbox_memory_gb_seconds` from `sandboxUsage.billedFrom` (2026-11-18T00:00Z), `sandbox_compute_seconds` (weighted) before it, and `sandbox_snapshot_gb_seconds` for the image a suspended sandbox retains (`sandbox_storage_objects` kind `rootfs`, `object_id` the sandbox id, migration 0228). `UsageMonthToDate` (`lego/backend/internal/store/usage.go:792`) classifies what is shown but not billed: a row marked `unbilled`, and CPU and memory before the switch (`sandboxUsageKinds`, `usage.go:835`). `CompactUsage` (`usage.go:887`) folds hours older than the hot window (`BEX_USAGE_RETENTION_MONTHS`, default 3) into `usage_monthly` and drops the shown rows, so a sandbox's total is the sum of both tables (ADR023 § Retention). The estimate rates each kind in `Sheet.rateFor` (`pricing.go:928`) and rounds each charge line to the cent (`pricing.go:785-810`). No plan allowance covers a sandbox kind (`Sheet.IncludedFor`).
- **The pricing to reuse.** `Sheet.SandboxSessionMicroUSD` (`lego/backend/internal/pricing/pricing.go:237`) prices weighted milli-seconds, CPU-seconds and GiB-seconds as an exact rational on each rate's shortest decimal, rounded once to the micro-dollar; `agentsessions.outcomeCost` (`outcome.go:72`) feeds it `store.AgentSessionSandboxUsage` (`sandbox_meter.go:462`) and writes `microUSDDecimal`. It has no snapshot-storage part, which an agent session never needed.
- **Timing.** Memory accrues as the phase cursor advances; a running interval's CPU is read a minute after each UTC hour closes, or after the interval ends. A running sandbox's billed cost therefore trails its CPU by up to an hour, as its bill does, and an ended one settles within minutes.
- **The read and its shape.** GraphQL `sandbox(id, ownerId)` resolves through `Service.GetDetailed` (`lego/backend/internal/sandbox/group_sandboxes.go:336`), which fills the drawer-only `sandboxDetails` (`group_pages_surfaces.go`, `sandboxDetailFields`); list pages fill them through `withDetails` too. Its key catalog entry is `"GQL Query.sandbox": {core.KeySandboxesView}`; `usage` needs `core.KeyWorkspaceSettings`. The billing gate to copy is `agentsessions.spendFor` (`spend.go:205`): `CanDecisionOn(ctx, core.RelCanViewBilling, core.WorkspaceObject(ws))` and `KeyGrantAllows(ctx, core.KeyWorkspaceSettings)`, failing closed.
- **Dashboard.** `DetailsTab` (`dashboard/src/features/sandbox-group-pages/components/sandbox-drawer.tsx:518`) shows Sandbox ID, Group, Plan, Created, Ended (ended only), Duration, Timeout, Idle timeout, Network, Region, Source, Trigger and User. Its frame is `SANDBOX_DETAIL_ROWS` (`drawer-frames.tsx:263`). `SandboxDetails` (`dashboard/src/features/sandbox-groups/api/sandbox-group-pages.graphql:90`) spreads `SandboxListFields`, which the list's 5 s poll spreads too, and re-reads every 5 s while the sandbox is live. The dashboard's other cost display is `formatPreciseUsd` (`dashboard/src/features/agent-sessions/lib/spend-limit.ts`, two to six fraction digits).

## Decisions (open to the user; each is reported in the result that ships it)

- **Shown ahead of Render.** Render's drawer has the row but passes `costCents:null`. bex fills it from its own billed rows, as w1/m658 already fills the Details' Trigger and User that Render's model leaves null. Recorded in ADR018/bex-ahead-of-render.md. Alternative: hide it until Render's bundle fills `costCents`.
- **What Cost covers.** Every billed row keyed to the sandbox: CPU and memory from the switch, the weighted compute of hours before it, and the retained image while suspended. So Cost is the sandbox's own line on the usage page, gross before credits. Alternative: CPU and memory only.
- **Who sees it.** Only a caller who can read billing (above). Alternative: anyone who can read the sandbox, as an agent session's `outcome.cost` is (Devin's per-session figure).
- **How it reads.** Render's drawer formatter: two fraction digits, so a short run reads `$0.00`. Alternative: `formatPreciseUsd`'s sub-cent digits, as an agent session's cost reads.
- **Where.** Directly above Duration, keeping Render's Plan → Cost → Duration order around bex's Created and Ended rows.

## Source + Goal linkage

- **Source:** [w1/163](../163.md), filed by w1/m658 t001 (2026-11-26). Promoted 2026-12-03 by `/loopx w1`: a store read over two tables with the bill's own classification, a shared pricing function, a billing-gated GraphQL field with role and key tests, a drawer row and frame in eight locales, docs and a production walk, more than one sitting.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)), on Render's sandbox drawer ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md), w1/m658); and billing that a customer can check against their bill ([ADR023](../../../../docs/ADR023-usage-metering.md)).
- **Expected outcome:** a person who can read billing opens a sandbox and sees what it has cost so far, the same figure its usage line bills.
- **Why now:** w1/m658 shipped the drawer with Duration only and recorded Cost as this follow-up; the per-sandbox meters it needs have billed since 2026-11-18, and the agent session's pricing path (w9-routine/m178, w6/m566) is in place to reuse.
- **Render parity task included:** the milestone changes GraphQL and the dashboard; t006 checks REST and MCP stay Render's shape (Render's sandbox has no cost there) and the drawer against Render's bundle.
- **Not duplicated (checked 2026-12-03 across every workstream, open, blocked and done):** no other item prices one sandbox. [w1/m757](../m757/README.md) (the Logs tab) and w1/164 (renaming a group) are the drawer's other follow-ups; the agent session's `outcome.cost` (w9-routine/m178, w6/m566) prices sessions, not a sandbox group's sandboxes.

## Unblock (2026-12-04)

- **Affected:** t005 (its production step), then t009.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to 5eeb1d06dec8` (`02f7425490`), carries `c1631b2b00` (`git merge-base --is-ancestor c1631b2b00 5eeb1d06dec8` succeeds). Its `deploy.yml` run 47295840636 ran `build` (08:15–08:39Z) and `deploy` (08:43:15–08:50:22Z), both successful; the four later runs built and deployed nothing.
- **Next:** t005's production check as its step 3 says, in `bex-canary`, then t009. No user decision is open.

## Closeout (2026-12-04)

t005's production walk ran on pin `5eeb1d06dec8` (`c1631b2b00`), recorded in [t005](done/t005.md#production-walk-2026-12-04-pin-5eeb1d06dec8). A disposable sandbox on `starter` read a Cost of $0.0002 while it ran on memory alone, $0.0152 once its first hour's CPU was read, and $0.0154 after it ended. Each figure equalled its billed rows in the usage read, priced. The drawer read $0.00, then $0.02 and $0.02; the usage line read $0.00, then $0.01 and $0.01, because the line rounds each charge to the cent (DoD 2's bound). The Details frame had the Cost row where the ready tab has it at 1440 and 390 px. Nothing moved after mounting, and nothing scrolled sideways. The milestone closed (t009).
