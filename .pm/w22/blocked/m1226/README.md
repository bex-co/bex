# w22 · m1226 — The operator drops the code it kept for objects that operators before the 2026-12-18 rebuild wrote

**Worker:** worker22 **Goal:** a reconcile walks only the paths an object on the cluster can take, and nobody maintains the others. **Status:** blocked (t001 to t007 done in stash `loopx/w22/m1226`, unpushed: the pre-push gate refused to start its suites on this host with under 20 GiB free; t008 waits for the push)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Pin today's fingerprint with a golden, settle the three open sites, recount production — **done in stash `loopx/w22/m1226`, unpushed** | 20m | — |
| [t002](t002.md) | Delete the three adapters for older release fingerprints — **done in stash `loopx/w22/m1226`, unpushed** | 20m | t001 |
| [t003](t003.md) | Delete the Ready-only build verdict, the old Traefik key and the older cron Job name — **done in stash `loopx/w22/m1226`, unpushed** | 20m | t001 |
| [t004](t004.md) | Delete the stored-template branches for shapes no Deployment has — **done in stash `loopx/w22/m1226`, unpushed** | 25m | t001 |
| [t005](t005.md) | Delete the older Key Value and Postgres leftovers, and update the ADRs — **done in stash `loopx/w22/m1226`, unpushed** | 15m | t001 |
| [t006](t006.md) | Simplify — **done in stash `loopx/w22/m1226`, unpushed** | 10m | t002, t003, t004, t005 |
| [t007](t007.md) | Test coverage — **done in stash `loopx/w22/m1226`, unpushed** | 15m | t002, t003, t004, t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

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

- **Code, unpushed.** t001 to t007 are one commit, kept in stash `loopx/w22/m1226` in worker22's clone, with a copy as `0001-refactor-operator-drop-the-code-kept-for-objects-onl.patch` and its message as `commit-message.txt` in `~/.local/state/bex-w22-m1226/` on that host: +515 and −2,733 lines over 52 files in `lego/operator`, `lego/types`, `lego/backend` and four ADRs.
- **Recount (t001), read-only.** 57 Apps, 164 release records, 49 App Deployments, 62 Ingresses, 4 Key Value StatefulSets and 13 disk claims: every marker of a "delete" row counts 0, every App fingerprint and every record's settings fingerprint match today's code directly, and 2 Deployments still carry the 10 s startup period this milestone keeps.
- **Checks.** The golden passes unchanged after every deletion, and fails on an added fingerprint field and on a dropped spread. `make lint` passes; the operator's envtest suite passed 596 of 596 and its unit tests pass; `lego/types` and bex-api's `internal/apps` pass. The real-database bex-api suite has not run.
- **The gate.** `bash scripts/ship-gates.sh` refused to start its suites at 19.0 GiB free on `/System/Volumes/Data` (gate 29 needs 20), and the disk then held 15 to 17 GiB. What to delete there is the user's choice.
- **Resume.** Once the disk has room: `git stash pop` the stash, commit it with that message, run the gate and push, then park this milestone again for t008 with the pushed commit as its gate. `before.json` in the same folder is t008's first snapshot; take it again just before the roll.

## Risk

Restoring an etcd snapshot from before 2026-12-18 would bring older objects back to an operator that no longer reads them. Snapshots taken since then hold none of them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm deletion and cleanup, simplification opportunities` 2026-12-26, item 1, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request.
- **Goal linkage:** reliable deploys on the operator ([ADR004](../../../../docs/ADR004-app-deployment.md), [ADR008](../../../../docs/ADR008-vision.md)): fewer branches decide whether a release opens or a pod rolls.
- **Expected outcome:** about 1,700 fewer lines in `lego/operator`, and three fewer comparisons on every reconcile of every App.
- **Why now:** [ADR058](../../../../docs/ADR058-release-engineering.md) starts upgrade obligations when the self-host release train launches, "not before". Until then no cluster but production runs an operator, and production holds none of these objects. After the launch each deletion needs a migration.
- **Render parity:** omitted; no REST, GraphQL, MCP or dashboard surface changes.
