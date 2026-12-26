# w2 · m1205 — An awaited commit still deploys when its checks pass after a newer push the service ignored

**Worker:** worker2 **Goal:** on a service set to After CI Checks Pass, a commit that passed the service's filters and its checks deploys, whatever ignored push came after it; and no late result deploys an older commit over a newer one. **Status:** done (2026-12-26: the production walk passed on pin `86912a58e32f`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The GitHub client says how two commits of a repository relate](done/t001.md) — **DONE** | 10m | — |
| t002 | [Checks pass on a commit behind the branch head: deploy it, never over a newer one](done/t002.md) — **DONE** | 20m | t001 |
| t003 | [A newer push is accepted even when an ignored one is already the head](done/t003.md) — **DONE** | 10m | t001 |
| t004 | [The CI-checks artifact and the ledger state the new rule](done/t004.md) — **DONE** | 5m | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 10m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 10m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 15m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~1h30m**. `est` is a `/loopx` worker's own execution time, with focused test runs. It leaves out CI, the production pin and the waits for them.

## Definition of done

1. Push A passes the filters and waits. Push B is ignored (Build Filters, Root Directory or a skip phrase) and becomes the head. When A's checks pass, A's own SHA deploys. The webhook path and the recovery worker both do so, and so does a failed check re-run to success (tests).
2. A does not deploy when a force push removed it from the branch, or when the commit the service already runs, or has queued, is A or contains A. A manual deploy of B followed by A's passing checks leaves B (tests).
3. With A waiting, a deployable push C is accepted when an ignored push D is already the head, and a late delivery of an older push still never replaces a newer one (tests).
4. When GitHub cannot say how two commits relate, A stays pending and the recovery worker tries again (test).
5. On production, a bex-owned fixture repository with GitHub Actions runs the first line once: code push, docs-only push, checks pass, code push deployed.
6. `auto-deploy-checks-pass.md` and `docs/ADR018/services-lifecycle.md` state the rule and mark what is inferred; `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-24), item 1. Verified against Render and bex by an independent agent on 2026-12-25 and filed by `/pm to w2`.
- **Render, documented:** [deploys](https://render.com/docs/deploys): "If _all_ checks pass, Render proceeds with the deploy." It does not describe overlapping commits.
- **Render, observed (2026-12-25, public GitHub deployment records of repositories that deploy on Render):** a commit whose checks passed at 18:48:48 while a docs-only commit was the head got a Render deploy at 18:48:52, before the head's checks finished. Five more cases agree, so Render does not drop the commit.
- **Render, inferred:** that the deploy builds the commit that passed, not the head. The records name only the branch head, and one public issue claims the opposite. bex deploys the commit that passed: the head's checks may be failing or missing, and a skip phrase asks not to ship it.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Build Filters row of [ADR018 services](../../../../docs/ADR018/services-lifecycle.md).
- **Expected outcome:** in a monorepo, a docs commit pushed while CI runs no longer costs the code commit before it its deploy.
- **Why now:** the loss is silent. The only event is `commit_ignored` for the later push, and the service keeps running the old version until someone pushes again.
- **Reproduced on 2026-12-25** at `d0e1caa77c`: Build Filters, Root Directory, `[skip render]`, failed-then-re-run and the recovery worker all ended with no pending commit and no deploy.
- **Render parity task included** (t005): a tenant-facing fix, with no new field.
- **Not here, for the user to decide:** whether a newer _deployable_ push should still replace the waiting one. bex keeps only the newest, so when the newest fails CI neither deploys; public records show Render opening a deploy for each of three overlapping commits. Nor the redelivery pass, which gives up on a failed push once its branch has moved, even when the later push was ignored (`webhook_redelivery.go`, `superseded`).

## Progress (2026-12-25)

- **Shipped:** w2/m1205/t001 to w2/m1205/t007. A checksPass commit behind the branch tip deploys its own SHA when the branch holds it and the service requests and queues nothing that is it or holds it (`checkedCommitDeployable`), and a push behind an ignored tip replaces the awaited commit when it holds it or the branch dropped it (`checkedCommitReplaces`), both in `lego/backend/internal/apps/checks_pass.go`, through GitHub's compare (`github.Service.commitContains`).
- **Tests per definition-of-done line:**
  1. `TestCheckedCommitBehindAnIgnoredPushDeploys` (Build Filters, Root Directory, skip phrase, each by the suite webhook and the worker) and `TestCheckedCommitRerunToSuccessDeploysBehindAnIgnoredPush`.
  2. `TestCheckedCommitForcePushedAwayIsDiscarded`, `TestCheckedCommitBehindTheTipNeverRollsBackPastIt` (B or A deployed by hand, B's deploy waiting or building) and `TestCheckedWorkerRejectsDelayedOldPushAndAcceptsForcePush`.
  3. `TestCheckedAcceptanceBehindAnIgnoredTip`, `TestCheckedLateDeliveryNeverReplacesTheDeployedTip` and `TestCheckedAcceptanceDoesNotReplaceBranchTipWithDelayedPush`.
  4. `TestCheckedCommitWaitsWhileGitHubCannotSay` and `TestCheckedAcceptanceRetriesWhenGitHubCannotSay`.
  5. Met on 2026-12-26 by the production walk in [w2/m1205/t008](done/t008.md).
  6. The artifact and ADR018 are amended; the ship gate ran the backend packages the change reaches.
- **Render parity (w2/m1205/t005):** Render's page still says "If _all_ checks pass, Render proceeds with the deploy" and describes no overlapping commits. A's deploy is the same row every checked deploy writes (`EnsureCheckedDeploy`: trigger `new_commit`, A's SHA, message and author time from A's push), so REST `GET /v1/services/{id}/deploys`, GraphQL, MCP `list_deploys` and the dashboard's Events and Deploys read it as an auto-deploy of A's commit, with no field changed. B's `commit_ignored` event is unchanged. **Still inferred:** which commit Render builds. Its page says automatic deploys "_always_ use the most recent commit from your service's linked branch" (§ Deploying a specific commit), and the public deployment records name the head, so Render may build B; bex builds A, as this milestone decided. That question is [w2/148](../../blocked/148.md), parked for a live Render probe.

## Unblock record (2026-12-26, `/pm unblock w2/m1205`, verified evidence)

- **Affected:** t008. **Source:** verified evidence, not a user decision.
- **Gate cleared:** the newest production pin on `origin/main` is `50ad679e85` (`chore(deploy): pin platform images to 86912a58e32f`, 2026-12-26 02:58Z), and `git merge-base --is-ancestor a8300783e5 86912a58e32f` succeeds. Production serves it: Argo's `bex-platform-prod` reads `Synced`, `Healthy`, its last sync `Succeeded` at 03:00Z, and both `bex-api` pods run `ghcr.io/bex-co/bex-operator@sha256:241f9a95…`, the digest that pin wrote.
- **Fixture:** `bex-canary` still has no Git connection (`GET /v1/git/connections` answers `[]`), so no push can reach a service there and connecting one takes a GitHub OAuth sign-in. The walk runs in workspace `bex` (`tea-d98210cbbpdc73dcrkvg`), which holds the bex-co installation `90623475` (all repositories, `check_suite` and `push` events, Checks read), on a Free service, as w1/m181/t006 and w7/m428/t004 did. It costs nothing, so the `bex-canary` limit for paid fixtures does not apply. `gh` holds `delete_repo`, so the repository is deleted with `gh`.
- **Next:** t008's walk, then close.

## Closeout (2026-12-26)

Every definition-of-done line holds. Lines 1–4 and 6 were met at ship (tests above, the artifact and ADR018). Line 5 is the production walk in [w2/m1205/t008](done/t008.md), on pin `86912a58e32f`: on a Free checksPass service in workspace `bex` with Build Filters `ignoredPaths: [docs/**]`, code push A waited for its check, docs-only push B was ignored (`commit_ignored`, `build_filter`) and became the head, and when A's check passed bex deployed A's own commit `7c0856c` (`new_commit`), built from that SHA and served it; B's passing check deployed nothing. The repository and the service (both disposable) were deleted and answer 404.
