# w10 · m1182 — The QA workspace emails no one for the failures its runs cause on purpose

**Worker:** worker10 **Goal:** the bex-canary QA workspace's notification default is None, as Render lets a workspace set, so deliberate QA failures send no email to its one human member; the Terraform and MCP QA runs leave that setting as they found it, and a journey that needs an email opts its own service in. **Status:** done (t001, t002, t004, t005 done 2026-12-20; t003 and t006 done 2026-12-22: a Terraform, a CLI and an MCP deploy failure each showed in its service's events, and bex-canary sent its member no email)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-canary's workspace notifications are None, and the Terraform suite brackets its notification test — **DONE** | 45m | — |
| [t002](done/t002.md) | MCP QA runs restore the previous notification setting, and a journey that needs email opts its own service in — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Production: one cli-qa, one MCP QA and one Terraform run send no email to the member — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 40m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

Total: **6 tasks, ~2h55m**.

## Definition of done

1. bex-canary's notification setting reads `none` after a Terraform run and an MCP QA run, and `TestNotificationResource` still fails only at step 2.
2. Across one cli-qa, one MCP QA and one Terraform run, the workspace's member receives no email while the runs' failures still appear in the services' events.

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14), item 2; the verifier disproved two of its claims (the Terraform test does not rewrite the setting; the timeout-close bug never fired) and found the workspace default the simpler, race-free fix. The timeout-close bug is filed separately as w10/082.
- **Verified on production:** 240 `alert_email_events` rows in the last 30 days, all to the workspace's one human member (weekly 8/90/85/26/31), from 135 mailed streams; the owner's emails "Deploy failed: qa-…", "Deploy failed: tf-provider-options-web" (`scripts/terraform-provider-verify/provider-options/main.tf:7,36,55`, a deliberate failure) and "Service unavailable: w7-wake-…" came from this workspace.
- **Goal linkage:** [ADR010 § Three tiers](../../../../docs/ADR010-observability.md) (an inbox that real alerts must survive); Render's workspace-level notification default can be None ([notifications](https://render.com/docs/notifications)).
- **Expected outcome:** the owner's inbox stops receiving the QA runs' deliberate failures (the largest share of the alert emails).
- **Why now:** the QA routines run daily and keep adding to the inbox.
- **Render parity task:** omitted. It uses Render's existing setting; no REST, GraphQL, MCP or dashboard behavior changes.

## Unblock record (2026-12-21)

- **Affected:** w10/m1182 t003, then t006.
- **Source:** the user's action and verified evidence. On 2026-12-21 the user put a new `HCLOUD_TOKEN` in `.env` and asked the loop to continue. The `/loopx w10` orchestrator, and then this worker, ran `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`. It succeeded with the control-plane host key pinned (fail closed), and 20 nodes are Ready. w10/m1179 read production with it the same day.
- **Decision:** none. The milestone's scope and definition of done are unchanged.
- **Remaining gates:** none. The credentials gate is clear.
- **Next:** t003 takes the first cli-qa and mcp-qa runs after 2026-12-20T21:58:08Z from the audit log, runs one Terraform run whose tests fail on purpose, and counts the emails to `bex-canary`'s one human member across them from production's database. Then t006 closes.
