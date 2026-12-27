# w22 · m1226 — The operator drops the code it kept for objects that operators before the 2026-12-18 rebuild wrote

**Worker:** worker22 **Goal:** a reconcile walks only the paths an object on the cluster can take, and nobody maintains the others. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin today's fingerprint with a golden, settle the three open sites, recount production — **DONE** | 20m | — |
| [t002](done/t002.md) | Delete the three adapters for older release fingerprints — **DONE** | 20m | t001 |
| [t003](done/t003.md) | Delete the Ready-only build verdict, the old Traefik key and the older cron Job name — **DONE** | 20m | t001 |
| [t004](done/t004.md) | Delete the stored-template branches for shapes no Deployment has — **DONE** | 25m | t001 |
| [t005](done/t005.md) | Delete the older Key Value and Postgres leftovers, and update the ADRs — **DONE** | 15m | t001 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 15m | t002, t003, t004, t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

Total: **8 tasks, ~2h20m**.

## Definition of done

1. Every site the table marks "delete" is gone from `lego/`, and every "keep" stays.
2. A golden for the release-v2 fingerprints, computed before the first deletion, passes unchanged.
3. The tests of `lego/operator`, `lego/types` and `lego/backend` pass, and so does `make lint`.
4. On a production pin that carries this, no App that was not deployed in between has a new `releaseGeneration` or a new pod template hash.

## What verification found (2026-12-26, at `d6f5f347ab`)

The production cluster was rebuilt on 2026-12-18 and first ran the operator of `8332ebf9be91` (2026-12-15). bex-api made the Apps again from its rows, so a marker that only an older operator wrote into a cluster object is on none of them. "Covered" means the commit that stopped writing the marker is an ancestor of `8332ebf9be91`.

| Site | Writer stopped | Covered | Decision |
| --- | --- | --- | --- |
| release-v1 adapter, `release_identity.go:509` | `c0cd45bd89` | yes | delete |
| Cache-profile adapter, `:457` | `c6bab1b928` | yes | delete |
| Cron-command adapter, `:399`, and its matchers | `a9d7cd19f0` | yes | delete |
| `emptyCredentialSettingsFingerprint`, `:338` | `8fef3e33bd` | **no** | keep |
| Ready-only build verdict, `app_controller.go:1782, 1815, 9458` | `5e7187346f` | yes | delete |
| Old Traefik key, `:688, 719` | by 2026-08-15 | yes | delete |
| Older cron Job name, `:6911, 7089, 7557` | `c1cc477b85` | yes | delete |
| `inheritLegacyRunKeys`, `:7421` | `d4d1054155` | yes | delete |
| `spec.cancelRun` | **still written** | no | keep |
| Older drain, readiness period, installer CPU, private health path, User-Agent, spread | 2026-10-22 to 12-10 | yes | delete |
| Edge-cache sidecar in a stored template | `a6b1658fb0` | yes | delete |
| Second mount of an older disk, `disk.go:203` | `120b646168` | yes | delete: a restore fills the existing claim and only `createDiskPVC` makes one, always marked; 13 of 13 claims carry the mark |
| Startup period of 10 s | `fe9168f6a6` | **no** | keep |
| `servesImageProgram` | `d783a3cd09` | **no** | keep |
| Headless Key Value Service | `d06c8f4507` | yes | delete |
| `legacyKeyValueWorkloadUnchanged` | `5a7bed9a77` | yes | delete |
| `-pooler-ro` | `936b61bab2` | yes | delete |
| Version-0 record branch of `adoptLegacySpec` | `a5cabeb67c` | yes | delete; 0 of 164 records are version 0 |
| `adoptLegacySpec` itself | still read | no | keep, renamed `specFromTemplate`: `liveConfigurationRecord` reads it while a serving release's record, written after its template, is missing |
| `adoptUnscopedSnapshots` | `3dc3c52c3f` | yes | delete |
| `legacyHookStep` with `ranHookAsStep` | `d098bb0978` | yes | delete |

- Production, read-only: 57 Apps, 154 release records, 48 App Deployments, 62 Ingresses, 4 Key Value StatefulSets, 13 disk claims. Every marker of a "delete" row counts 0.
- A trial deletion compiled in all three modules and passed `go vet`: about 800 lines of code and 865 of tests, with up to 350 more in 12 tests that assert the older behavior. The envtest suite was not run on it.
- No runbook of the rebuild was found, so a step done by hand then is unknown. t001 counts again for that reason.

## Progress (2026-12-26)

- **Code.** t001 to t007 are one commit, kept in stash `loopx/w22/m1226` in worker22's clone until 2026-12-27, when it shipped as `efee3462f1` (see the decision record below).
- **Recount (t001), read-only.** 57 Apps, 164 release records, 49 App Deployments, 62 Ingresses, 4 Key Value StatefulSets and 13 disk claims: every marker of a "delete" row counts 0, every App fingerprint and every record's settings fingerprint match today's code directly, and 2 Deployments still carry the 10 s startup period this milestone keeps.
- **Checks.** The golden passes unchanged after every deletion, and fails on an added fingerprint field and on a dropped spread. `make lint` passes; the operator's envtest suite passed 596 of 596 and its unit tests pass; `lego/types` and bex-api's `internal/apps` pass. The real-database bex-api suite has not run.
- **The gate.** `bash scripts/ship-gates.sh` refused to start its suites at 19.0 GiB free on `/System/Volumes/Data` (gate 29 needs 20), and the disk then held 15 to 17 GiB. What to delete there is the user's choice.
- **Resume.** Done 2026-12-27; see the decision record below.

## Decision record (2026-12-27): the disk gate cleared, the code shipped

- **Affected:** w22/m1226/t001 to w22/m1226/t007 (done), w22/m1226/t008 (still gated).
- **Source:** verified evidence. The user freed the space on worker22's host themselves: `df -h /System/Volumes/Data` read 101 GiB free, over the gate's 20 GiB.
- **What was done.** The stash `loopx/w22/m1226` was applied on `8673d74901`, 125 commits past its base `5e8b9ccc37`. Four conflicts were resolved toward main. bc9c969e17 had moved the fingerprints into `lego/types/v1alpha1/release_fingerprint.go` so that bex-api compares them too, so the release-v1, cache-profile and cron-command fingerprints and their matchers in `RecordedSettingsMatch` were deleted there, and `ReleaseIdentityWith` became `ReleaseIdentity`. `storedDrain` stays in the operator, because main's `routeBeforeSuspend` (4bf47c1206) reads the live template's drain. Every deleted identifier was searched for again in `lego/`, `scripts/`, `dashboard/` and `docs/`, and none is still referenced. Both goldens pass unchanged on the result, and also on origin/main's code before the deletions. The ship gate passed: golangci-lint and deadcode on the three modules, the real-database bex-api suite, the operator's Ginkgo suite and the other operator tests. The code shipped as `efee3462f1`.
- **Remaining gate:** production's pin must carry `efee3462f1`. `/loopx` resumes this milestone when the pin carries it, with nobody touching the board.
- **Next:** w22/m1226/t008. Compare `~/.local/state/bex-w22-m1226/before.json` (taken again on 2026-12-27, after the push and before the roll) with a fresh snapshot (`snapshot.py` beside it). Leave out the Apps deployed in between, and check that no other App has a new `releaseGeneration` or pod template hash. Then close the milestone.

## Decision record (2026-12-27): production's pin carries the code, the milestone closes

- **Affected:** w22/m1226/t008.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images` on `origin/main`, `d5d63b6d1e`, pins `0b50592a0e70`, and `git merge-base --is-ancestor efee3462f1 0b50592a0e70` succeeds. Production's `bex-controller-manager` runs that pin's operator digest (`sha256:0c7574f7…`, `deploy/gitops/base/bex.yaml`), started 2026-12-27T19:10:34Z. The pin before it, `5205eb1209d2`, does not carry `efee3462f1`, and `before.json` was taken under it (12:52Z), so the comparison spans exactly this roll.
- **What was done.** The milestone moves from `blocked/` straight to `done/`, because the check ran in the same sitting. w22/m1226/t008 compared the two snapshots and found definition-of-done point 4 holds; the evidence is in [t008](done/t008.md). Points 1 to 3 were verified when `efee3462f1` shipped, and a recount on `origin/main` (`84cb315869`) still finds none of the deleted identifiers in `lego/` and every kept one in place.
- **Remaining gate:** none.

## Risk

Restoring an etcd snapshot from before 2026-12-18 would bring older objects back to an operator that no longer reads them. Snapshots taken since then hold none of them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm deletion and cleanup, simplification opportunities` 2026-12-26, item 1, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request.
- **Goal linkage:** reliable deploys on the operator ([ADR004](../../../../docs/ADR004-app-deployment.md), [ADR008](../../../../docs/ADR008-vision.md)): fewer branches decide whether a release opens or a pod rolls.
- **Expected outcome:** about 1,700 fewer lines in `lego/operator`, and three fewer comparisons on every reconcile of every App.
- **Why now:** [ADR058](../../../../docs/ADR058-release-engineering.md) starts upgrade obligations when the self-host release train launches, "not before". Until then no cluster but production runs an operator, and production holds none of these objects. After the launch each deletion needs a migration.
- **Render parity:** omitted; no REST, GraphQL, MCP or dashboard surface changes.
