# w7 · m1098 — A service save returns the deploy it opened, and the dashboard opens it where Render does

**Worker:** worker7 **Goal:** after a save that deploys, the owner lands on that deploy instead of a page that has not noticed it. **Status:** blocked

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
- **Why now:** [w3-routine/280](../../../w3-routine/blocked/280.md) and [w3-routine/283](../../../w3-routine/done/283.md) fixed this one save at a time.
- **Open sign-off:** keeping the undeployed-changes notice. The proposal recommends keeping it; the user has not answered.
- **Render parity:** included: GraphQL and the dashboard change.

## State 2026-12-28: finished code in a stash, stopped by the disk

The code, tests and docs of w7/m1098/t001 to w7/m1098/t008 are written, but none is on `origin/main`. The ship gate refused to start its suites: the Mac had 19.6 to 20.0 GiB free for 35 minutes and they need 20. Its fast checks passed. The tasks therefore stay `todo` here.

- **Where:** the stash `loopx/w7/m1098` in the checkout `bex7`, under `dashboard/`, `lego/backend/`, `docs/` and `.pm/`. The unpushed commit `b1f0c394e6` in the same checkout holds the same work with its commit message and the board changes (tasks moved to `done/`, what holds each point of the definition of done).
- **Checked:** `go test` on `internal/apps`, `internal/rollout` and `internal/api` (the new composed-server case on real PostgreSQL), `yarn lint`, and the 1527 dashboard tests the change reaches all pass. Deliberate breaks of the code were each caught.
- **To resume:** `git stash apply` it on an up-to-date `main`, mark w7/m1098/t001 to w7/m1098/t004 and w7/m1098/t006 to w7/m1098/t008 done, commit with that message, run the gate and push. The stash also files the sign-off note 119 in `blocked/`: take the next free number if it is gone. Then w7/m1098/t005's production check needs the deploy: park again on the pushed commit.
- **Choices already made, for that commit's `Decision:` lines:** `removeDisk` beside a deprecated `deleteDisk`; the deploy opens only while the owner is still on the page they saved from; a plan saved while another deploy runs opens the waiting deploy.
