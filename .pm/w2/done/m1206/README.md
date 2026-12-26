# w2 · m1206 — A push whose file list GitHub cut, or a force push that drops commits, still deploys and syncs what it changed

**Worker:** worker2 **Goal:** Root Directory, Build Filters and Blueprint auto-sync judge what a push really changed, not only the files its payload lists. **Status:** done (2026-12-26: the production walk passed on pin `86912a58e32f`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A cut file list never makes a service ignore a push](done/t001.md) — **DONE** | 10m | — |
| t002 | [A force push also counts the files of the commits it dropped](done/t002.md) — **DONE** | 15m | — |
| t003 | [A Blueprint syncs when its file changed, even if the push does not list it](done/t003.md) — **DONE** | 15m | t001, t002 |
| t004 | [The filters artifact and the ledger state both cases](done/t004.md) — **DONE** | 5m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 10m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 10m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 15m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~1h30m**. `est` is a `/loopx` worker's own execution time, with focused test runs. It leaves out CI, the production pin and the waits for them.

## Definition of done

1. A push with a commit of 3,000 listed files, or with 2,048 commits, deploys every service whose verdict would have been `root_directory` or `build_filter`, with no GitHub request (tests).
2. A force push whose dropped commits touched the Root Directory deploys the service. An amended docs-only commit is still ignored (tests).
3. In both cases a Blueprint whose file differs between `before` and `after` syncs, and one whose file is the same does not (tests).
4. When GitHub cannot answer, or answers with its 300-file limit, the push deploys and syncs (tests).
5. An ordinary push makes no extra GitHub request, and a skip phrase still skips every push (tests).
6. On production, a force push that drops a Root Directory commit deploys a bex-owned fixture service, and an amended docs-only push does not.
7. `auto-deploy-filters.md` and both ADR018 rows state the two cases and mark Render's part as inferred; `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-24), item 2. Verified against Render and bex by an independent agent on 2026-12-25 and filed by `/pm to w2`.
- **Render, documented:** [monorepo support](https://render.com/docs/monorepo-support): "Render only triggers an autodeploy if your changes affect files anywhere under that directory"; [Blueprints](https://render.com/docs/infrastructure-as-code): each push to the linked branch that modifies the Blueprint file triggers a sync.
- **Render, inferred:** that both rules cover dropped commits and very large pushes. Nothing was found on how Render works out the changed files, on force pushes or on limits.
- **GitHub, documented:** the push schema in [rest-api-description](https://github.com/github/rest-api-description) says "A maximum of 3000 changed files will be reported per commit" and "The array includes a maximum of 2048 commits"; [compare](https://docs.github.com/en/rest/commits/commits) returns "up to 300 changed files for the entire comparison".
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Build Filters row of [ADR018 services](../../../../docs/ADR018/services-lifecycle.md) and the Blueprint row of [ADR018 deployment sources](../../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** a wide refactor or a reset of the branch reaches every service it changes, and the Events page stops naming a false reason.
- **Why now:** both cases are reachable today. A 3,000-file commit is about 240 KB of payload, under the webhook's 1 MiB cap, and a force push is any size. Only the 2,048-commit case also needs w2/m1207.
- **Reproduced on 2026-12-25** at `d0e1caa77c`: a 3,000-file commit and a force push were both recorded as `commit_ignored/root_directory`, with no Blueprint sync.
- **Supersedes** the out-of-scope line of w1/m18/t004, which left a compare fallback out on an outdated 20-commit cap.
- **Render parity task included** (t005): a tenant-facing fix, with no new field.
- **Not here:** the empty file lists GitHub's schema allows for very large commits. No GitHub document says when that happens, and an empty push already deploys. Nor bex's `commit_ignored` events for Root Directory and Build Filters, which Render seems to record only for skip phrases (w2/147).

## Progress (2026-12-25)

- **Shipped:** w2/m1206/t001 to w2/m1206/t007. `pushChanges` (`lego/backend/internal/apps/push_changes.go`) decides each service's Root Directory and Build Filters and each Blueprint's auto-sync on what a push really changed: a push at GitHub's 3,000-file or 2,048-commit cap deploys with no request, a force push adds the files of the commits it dropped from one compare of `after...before` per delivery (deploying when GitHub cannot list them), and a Blueprint file those lists leave out is read at `before` and `after`.
- **Tests per definition-of-done line:**
  1. `TestCutFileListNeverIgnoresAPush` and `TestCutFileListCountsEveryKindOfChange`.
  2. `TestForcePushCountsTheFilesItDropped` (a dropped commit and a dropped rename under the Root Directory deploy, an amended docs-only commit stays ignored, for both triggers).
  3. `TestBlueprintSyncsWhenItsFileChangedUnlisted` (changed, the same, added, deleted, missing at both, for a cut list and a force push).
  4. `TestForcePushCountsTheFilesItDropped` (300 files, a 404, a timeout), `TestPushFilesChangedFiles` (300 entries refused, 299 files and a rename kept) and the failed read of `TestBlueprintSyncsWhenItsFileChangedUnlisted`.
  5. `TestForcePushComparesOncePerDelivery` (ten services, one request; an ordinary push, a new branch and a manual webhook, none), `TestBlueprintSyncReadsNoFileForTrustedLists` and `TestSkipPhraseSkipsACutOrForcedPush`.
  6. Met on 2026-12-26 by the production walk in [w2/m1206/t008](done/t008.md).
  7. The artifact and both ADR018 rows are amended; the ship gate ran the backend packages the change reaches.
- **Render parity (w2/m1206/t005):** re-read on 2026-12-25, [monorepo support](https://render.com/docs/monorepo-support) still says "Render only triggers an autodeploy if your changes affect files anywhere under that directory" and [Blueprints](https://render.com/docs/infrastructure-as-code) "Each push to the linked branch that modifies your Blueprint file triggers a deploy"; neither says how Render finds the changed files, or anything about force pushes, large pushes or limits. bex now deploys and syncs on every file a push changed, which is what both sentences say, so where they apply to these pushes stays **inferred**. Surfaces: the webhook is the only writer of `commit_ignored` (`recordCommitIgnored`), so a push it now deploys records no ignored event on REST, GraphQL, MCP or the dashboard's Events, and its deploy is the ordinary `new_commit` row `redeployFetched` (or the checked path) opens, read the same on every surface. A Blueprint's sync is the same auto-sync intent and run as before. No field changed.

## Unblock record (2026-12-26, `/pm unblock w2/m1206`, verified evidence)

- **Affected:** t008. **Source:** verified evidence, not a user decision.
- **Gate cleared:** the newest production pin on `origin/main` is `50ad679e85` (`chore(deploy): pin platform images to 86912a58e32f`, 2026-12-26 02:58Z), and `git merge-base --is-ancestor 59d83bc7e9 86912a58e32f` succeeds. Production serves it: Argo's `bex-platform-prod` reads `Synced`, `Healthy`, its last sync `Succeeded` at 03:00Z, and both `bex-api` pods run `ghcr.io/bex-co/bex-operator@sha256:241f9a95…`, the digest that pin wrote.
- **Fixture:** the gate named a `bex-canary` service, but `bex-canary` still has no Git connection (`GET /v1/git/connections` answers `[]`), so no push can reach a service there and connecting one takes a GitHub OAuth sign-in. The walk runs in workspace `bex` (`tea-d98210cbbpdc73dcrkvg`), which holds the bex-co installation `90623475` (all repositories, `push` events), on a Free service, as w1/m181/t006, w7/m428/t004 and w2/m1205/t008 did. It costs nothing, so the `bex-canary` limit for paid fixtures does not apply. `gh` holds `delete_repo`, so the repository is deleted with `gh`.
- **Next:** t008's walk, then close.

## Closeout (2026-12-26)

Every definition-of-done line holds. Lines 1–5 and 7 were met at ship (tests above, the artifact and both ADR018 rows). Line 6 is the production walk in [w2/m1206/t008](done/t008.md), on pin `86912a58e32f`: on a Free service in workspace `bex` with Root Directory `app`, a force push that dropped commit X (`app/index.html`) and added a docs-only commit Y deployed Y (`new_commit`, built from `62dbebc`, serving v0's page again), and an amended docs-only force push Y′ was ignored (`commit_ignored`, `root_directory`) with no deploy. The repository and the service (both disposable) were deleted and answer 404.
