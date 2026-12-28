# w7 · m1098 — A service save returns the deploy it opened, and the dashboard opens it where Render does

**Worker:** worker7 **Goal:** after a save that deploys, the owner lands on that deploy instead of a page that has not noticed it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Which saves open the new deploy on Render | 30m | — |
| [t002](t002.md) | Settings saves report the deploy they opened | 1h | — |
| [t003](t003.md) | Disk saves report the deploy they opened | 45m | t002 |
| [t004](t004.md) | The dashboard opens the deploy where Render does | 1h30m | t001, t002, t003 |
| [t005](t005.md) | ADR018 records it, and production is checked | 45m | t004 |
| [t006](t006.md) | Render parity | 30m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 15m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~5h40m**, estimated.

## Definition of done

1. Every in-scope save returns the deploy it opened, and none when it opened none.
2. The dashboard opens that deploy where Render does.
3. A test refuses a new deploying mutation that reports nothing, unless it is exempt with a reason.
4. ADR018 is current, and a production check is recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 2 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **In scope:** `SetHealthCheckPath`, `SetStartCommand` (except a native cron), `SetBuildCommand`, `SetDockerfilePath`, `SetDockerContext`, `SetPreDeployCommand`, `SetRootDir`, `SetPublishPath`, `UpdateCronJob` (a Docker or image cron's command only), `AddDisk`, `DeleteDisk`, and `UpdateServicePlan` on the Compute page.
- **Exempt, already reports:** `SetRepo`, `SetImage`, `LinkBuildSource`, `ResumeService`, `CreateService`, `PatchServiceEnvironment`. **Held, no deploy:** `SetBranch`, `SetRegistryCredential`. **No deploy:** scale, autoscaling, maintenance, routes, headers, IP rules, cache, domains, build filter, auto-deploy, disk restore.
- **Goal linkage:** Render parity first (ADR008).
- **Expected outcome:** an owner who saves a setting sees its deploy at once. Until now the page could lag by up to one 25 s poll; that figure comes from reading the code, not from a reproduction.
- **Why now:** [w3-routine/280](../../w3-routine/blocked/280.md) and [w3-routine/283](../../w3-routine/done/283.md) fixed this one save at a time.
- **Open sign-off:** keeping the undeployed-changes notice. The proposal recommends keeping it; the user has not answered.
- **Render parity:** included: GraphQL and the dashboard change.
