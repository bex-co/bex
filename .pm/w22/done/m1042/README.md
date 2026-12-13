# w22 · m1042 — Run O, and every resource, data source, registry example and provider option of Render's Terraform provider graded live

**Worker:** worker22 **Goal:** the Terraform checklist grades the pinned `render-oss/render` provider against what production runs now, and also grades the parts no run has touched: the registry's examples, `render_static_site`, the data sources upstream never tests live, and the two provider options that change how `apply` waits and deploys. **Status:** done (2026-12-13: Run O passes 28 of the 47 recorded tests at production's pin `f671026b8f7f`, one more than Runs K–M, with no regressions. The 11 registry examples pass 8 as written and 10 stripped. The supplementary configurations and both provider options were graded on production. New items: [w22/078](../../078.md) and [w22/079](../../079.md))

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Run O: the whole suite, 16 packages, on `dev-10` built from production's pin — **DONE** | 1h30m | — |
| [t002](done/t002.md) | The harness runs the registry's examples: apply, an empty second plan, `import.sh`, destroy, each example as written and without its recorded omissions — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Supplementary configurations: `render_static_site` without previews, `render_env_group_link` live, and the data sources upstream never tests live — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | The provider options: `wait_for_deploy_completion` and `skip_deploy_after_service_update` — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Grades in the checklist and ADR018, and each bex-side failure filed — **DONE** | 30m | t002, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~6h25m**.

## Definition of done

1. `docs/terraform-compatibility-checklist.md` has a Run O entry: the date, `dev-10`'s commit (the one production pins at the time), each of the 47 tests' result and the recordings' sha256. Every test that passed in Runs K–N and fails in Run O links a board item.
2. The checklist grades the 11 resource examples under `examples/resources/` (all but `render_dedicated_ip`, a recorded non-goal) twice: as written, and with the recorded omission attributes removed. Each grade says apply, second plan, import and destroy.
3. `render_static_site` has a live grade (today `[-]`: its one upstream test sets `previews.generation: automatic`). So do `render_env_group_link`, the six data sources upstream never tests (background worker, cron job, private service, project, static site, webhook) and the two env-group data sources upstream tests only against a fake server.
4. The checklist records what `wait_for_deploy_completion = true` and `skip_deploy_after_service_update = true` do against bex. The first `apply` returns once the deploy is `live` and fails on a failed build. The second `apply` starts no deploy after an update.
5. ADR018's Terraform row cites Run O's count.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-11 (Terraform provider run), item 2. Checked again and filed by `/pm them to w22` on 2026-12-12 at `origin/main` `5f66615a4b`.
  - The last whole-suite run is Run K (w22/m605, 2026-11-24, `ff5de0a130e6`), with Runs L–N rerunning parts of it. Since `ff5de0a130e6`, 715 commits have touched `lego/backend` and 343 `lego/operator`. Among them: w2/m812's environment access, w35/m915's required first environment, and the log and metrics streams the provider refreshes on every service (w6/m1002, w6/m1003).
  - The checklist's `staticsite` row is `[-]` with "nothing else of the resource is exercised". Six rows say "data source untested upstream", and `envgroup` says the link resource and both data sources are "tested only against a fake server upstream".
  - The provider's registry examples (`examples/resources/*/resource.tf`, `import.sh`) are what a user copies, and no run has applied them. Upstream #125 (2026-12-11) moved every example to `auto_deploy_trigger`.
  - `wait_for_deploy_completion` and `skip_deploy_after_service_update` (`internal/provider/provider.go:165–175`) appear nowhere in the repository. `WaitForService` (`common/client.go:462`) polls the deploy list and knows Render's deploy statuses. On any status it does not list, it keeps polling for up to 3 hours.
  - `python3 scripts/pm-search.py "registry example"` and `"Run O"` find no item.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); Render's Terraform provider is a client bex is verified against ([ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md)).
- **Expected outcome:** the Terraform row's grade is measured at production's current pin. Every surface of the provider has a live grade, and each regression has its own item.
- **Why now:** the grade is 18 days and over a thousand commits old. The examples changed upstream on 2026-12-11. The log and metrics stream routes went live on production on 2026-12-12 and are read on every refresh.
- **Overlap:** [w22/m1041](../../blocked/m1041/README.md) fixes and grades the log stream tests. Run O grades them as production runs them, and t005 files nothing m1041 already owns.
- **Render parity task:** omitted. This milestone changes the harness and the ledgers only, and each failure it finds is filed as its own item with its own parity check.
- **Ship gate:** none. Nothing here touches `lego/backend`, so it ships while the shared colima VM is short of space.
