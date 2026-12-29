# w7 · m1098 — A service save returns the deploy it opened, and the dashboard opens it where Render does

**Worker:** worker7 **Goal:** after a save that deploys, the owner lands on that deploy instead of a page that has not noticed it. **Status:** done (2026-12-28; checked on production in `bex-canary`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Which saves open the new deploy on Render — **DONE** | 30m | — |
| [t002](done/t002.md) | Settings saves report the deploy they opened — **DONE** | 1h | — |
| [t003](done/t003.md) | Disk saves report the deploy they opened — **DONE** | 45m | t002 |
| [t004](done/t004.md) | The dashboard opens the deploy where Render does — **DONE** | 1h30m | t001, t002, t003 |
| [t005](done/t005.md) | ADR018 records it, and production is checked — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 15m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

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
- **Why now:** [w3-routine/280](../../../w3-routine/done/280.md) and [w3-routine/283](../../../w3-routine/done/283.md) fixed this one save at a time.
- **Open sign-off:** keeping the undeployed-changes notice. The proposal recommends keeping it; the user has not answered. [w7/120](../../blocked/120.md) puts it to the user.
- **Render parity:** included: GraphQL and the dashboard change.

## What shipped (2026-12-28)

- **Backend:** `patchFetchedLocked`, which every settings save goes through, answers the deploy its patch opened and that it applies the save (`rollout.Tracker.SettleOpenedChange`). GraphQL gains `Disk.latestDeployId` and `removeDisk`; `deleteDisk` is deprecated.
- **Dashboard:** `useOpenStartedDeploy` opens the deploy after a health check path, start, Docker, build and pre-deploy command, root and publish directory, container cron command and plan save. Dockerfile Path, Docker Build Context Directory and disks stay, with fresh state, and so does any save whose deploy waits for the one in progress (`latestDeployWaits`), a plan's with Render's toast. The table is in [service-settings-page.md](../../../../docs/render-artifacts/service-settings-page.md#which-saves-open-their-deploy).
- **Parity:** on the composed test server, a GraphQL save names the deploy that REST lists first; a REST or MCP save opens none and has no such field. What differs from Render awaits the user in [w7/120](../../blocked/120.md); a source save behind another deploy is filed as [w7/121](../121.md).

What holds each point of the definition of done:

1. `TestASettingsSaveAnswersTheDeployItOpened`, `TestADiskSaveAnswersTheDeployItOpened` (`lego/backend/internal/apps`), `TestSettleOpenedChange` (`internal/rollout`) and `TestPGASaveAnswersWhetherItWaitsForADeploy/the_deploy_a_save_opened` (`internal/api`).
2. `use-open-started-deploy.test.tsx` and `compute-plan-save-answer.test.tsx` in the dashboard.
3. `started-deploy-census.test.ts` for the dashboard's mutations, `TestEveryServiceMutationCanNameItsDeploy` for the API's.
4. `docs/ADR018/deploys.md` ("A save opens its deploy"). The production check is recorded in [t005](done/t005.md).

Ten deliberate breaks of the code were each caught by one of these tests.

## Resumed 2026-12-28

- **Gate cleared (verified):** the date gate 2026-12-28T11:56Z passed and the disk had 48 GiB free.
- **Changed from the first version:** a save whose deploy waits for another opened that deploy's page. Render's public bundle, read again on 2026-12-28, stays: a plan save that answers `deploy: null` toasts "Deploy will start after the current deploy completes. View service events.", and the other rows open a deploy only when one is answered. No sign-off covered the difference, so bex now does the same.
- **Renumbered:** the sign-off note is [w7/120](../../blocked/120.md); w7/119 is another item.
- **Left:** the shipped code is `41a7ba9def`. Once production runs it, a worker does w7/m1098/t005's step 2, then w7/m1098/t009.

## Unblocked 2026-12-28

- **Source:** verified evidence, `/loopx w7`; no user decision was needed. Affects w7/m1098/t005 and w7/m1098/t009.
- **Gate cleared:** production's pin `84d77a001cb5` carries `41a7ba9def` (`git merge-base --is-ancestor`).
- **Next, done the same day:** t005's step 2 on production, then t009.

## Closed 2026-12-28

- **t005:** on production, a health check path and a plan saved with nothing deploying opened their deploy, and both stayed on the page behind another deploy, the plan with Render's words and a link to Events ([the record](done/t005.md#production-check-2026-12-29t0001z)).
- **Definition of done:** points 1 to 3 hold through the tests named under "What shipped"; point 4 through ADR018 and that record.
- **Filed:** a settings save that waits still says that a new deploy has started, [w7/122](../../122.md).
