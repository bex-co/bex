# w37 · m1139 — A static site goes live within seconds of its build command's end, as Render's does

**Worker:** worker37 **Goal:** a static site's deploy goes from the end of its build command to `==> Your site is live` in under 8 s, cold and cached, against 34 s and 20.6 s on production pin `ef22e67e8d9f` and Render's 4 s. A cold push sends only the layers its build made, each registry request stops waiting about half a second, and the operator learns that a build or a publish Job has finished when it finishes, not on its next poll. **Status:** done (t005 cites w37/m1146/t005's walk on production pin `c021b2d71208`: the 30-byte site went live 7.7 s after its build command cold and 5.4 s and 4.8 s cached)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Find what each request of a cold static push waits on, and cut it — **DONE** | 2h | — |
| [t002](done/t002.md) | A static site's build links the pinned `busybox` layer from the platform repository, so its first push sends only its own layers — **DONE** | 1h30m | — |
| [t003](done/t003.md) | The App reconciler wakes when a build Job or a publish Job finishes, not on its 5 s and 3 s polls — **DONE** | 2h | — |
| [t004](done/t004.md) | Cut the publish Job's start and the steps from its completion to live — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Live check in `bex-canary`: the 30-byte site is live within 8 s of its build command, cold and cached — **DONE** | 45m | t001, t002, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t001, t002, t004 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t001, t002, t004 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t005, t006, t007 |

Total: **8 tasks, ~8h30m**.

## Definition of done

1. A pinned-Zot push test (beside `TestNativePushSendsOnlyItsOwnLayersOnceThePlatformBaseIsLinked`, `BEX_TEST_ZOT=1`) shows that a static site's first push to an empty App repository uploads only the layers its build made and its config, the pinned `busybox` layer linked from the platform repository before the build. The push still succeeds when the platform copy is missing or a mount is refused, a layer only another App's repository holds is still uploaded, and an App's credential still gets `403` on the platform repository. The test fails with t002 reverted. `TestZotNeverHydratesBlobsAcrossRepositoriesOnRead` is unchanged.
2. t001 names what each cold push request waited on, with its measurement, and the cut is pinned by a test that fails without it. Where the wait is production's alone (its node, volume or network), the README records the evidence and t005's figures show the cut.
3. An envtest shows that a build Job's completion creates the publish Job, and a publish Job's completion makes the release live, each within 1 s rather than on `buildObserveRequeue` (5 s) and `publish.ObserveInterval` (3 s). The polls stay as a backstop, and a Job's status changes short of its end do not reconcile the App.
4. On production, on a disposable free static site in `bex-canary`, the two-file, 30-byte site of w37/m1138's before figures goes live within 8 s of the end of its build command on its first deploy (a new repository) and on a cached redeploy. That is measured from the deploy's build log and its REST deploy row, recorded in `## Evidence` below and in [ADR029](../../../../docs/ADR029-static-sites.md)'s "Verified live" paragraph, and the site is deleted (`GET` 404).

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/039](../../done/039.md), filed by [w37/m1138](../../done/m1138/README.md)'s live check (`29ff874f63`, `3c342075ff`), 2026-12-22.
- **Findings at promotion** (`main` at `557d155225`, 2026-12-22):
  - **The figures** ([w37/m1138's Evidence](../../done/m1138/README.md#evidence-2026-12-22-pin-ef22e67e8d9f)). The 30-byte site read `Uploaded in 18.9s` cold and `1.2s` cached. Its cold push was about 20 sequential Zot requests 0.3–1 s apart: `HEAD` 404, `HEAD` 404, `POST`, `PATCH` and `PUT` per blob, then the manifest. Each was logged with `user profile successfully set`. Most `zot-htpasswd` entries are bcrypt cost 10. Neither is proven to be the wait. After `Build successful`, 1–9 s passed until the publish Job existed, 1–6 s until extract started, under a second each for extract and variants, 1 s (once 9 s) for the upload, and 2–6 s from the Job's completion to live.
  - **The `busybox` layer goes up every time.** The carrier is `FROM nativePreparerImage` (`lego/operator/internal/build/native.go:159`, `:657`), so every static carrier carries the same 2,211,514-byte layer (`sha256:68fe9bff2ad4…`). `linkNativeBase` (`lego/operator/internal/controller/native_base_link.go`, called at `app_controller.go:1557` for every native build, a static site's included) links the native common base (`build.NativeCommonBase()`), which a static carrier does not hold, and nothing links `busybox`.
  - **The operator polls both Jobs.** A running build is re-read every `buildObserveRequeue` (5 s, `app_controller.go:1324`) and a publish every `publish.ObserveInterval` (3 s, `lego/operator/internal/publish/publish.go:69`), and a first publish keeps its host on the activator for `staticHandoverDelay` (2 s, `app_controller.go:5902`). `SetupWithManager` (`app_controller.go:9695-9717`) owns Deployments and watches Pods by `labelApp`, but watches no `batchv1.Job`. Build-plane objects are read through an uncached client (`buildPlaneClient`, `app_controller.go:3208`), so a watch on build Jobs needs an informer of its own or a channel source such as `buildSlotFreed`'s.
  - **The shared mechanism is unproven in production.** [w8-routine/m985](../../../w8-routine/done/m985/README.md) is parked because its link did not take effect on pin `882ad4b76eee` (w8-routine/m985/t009, cause unknown, one candidate the shared transport's 3 s `ResponseHeaderTimeout`). t002 reuses that seed and link, so t005 reads whether the `busybox` link held, and t002 or w8-routine/m985/t009 fixes it, whichever finds the cause first.
  - **Production access from this host.** On 2026-12-22 `bash scripts/ops/fetch-app-kubeconfig.sh` stopped on `kubectl: command not found`. t001 and t004 work from the pinned Zot and skopeo and the envtest first, and read production only where a figure there decides the cut.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) (a deploy's timing is customer-facing behavior), [ADR029](../../../../docs/ADR029-static-sites.md) (the publish Job and the carrier), [ADR060 D1](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d1--non-blocking-build-state-machine-in-the-app-controller) (the non-blocking build state machine whose polls t003 backs with a wake) and [D4](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d4--registry-hardening-for-the-build-path) (the platform repository).
- **Expected outcome:** a static site's deploy is live within 8 s of its build command, cold and cached, where it took 34 s and 20.6 s, and every native build's push stops paying for the per-request wait t001 cuts.
- **Why now:** w37/m1138 took the bytes out of the carrier, so what is left after the build command is round trips and polls, about 16–30 s of the 20.6–34 s. Each is a few lines in code bex owns, and Render's 4 s is the bar every static deploy is compared with.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard field, error or shape changes. The parity is the timing itself, which t005 measures against Render's public log (1kz-ma1/HINANEX#373: build command ended 01:58:28 UTC, live 01:58:32 UTC).

## Findings (2026-12-22, production pin `ef22e67e8d9f`)

Read with production access from this host: `bash scripts/ops/fetch-app-kubeconfig.sh` works with `kubectl` from `/home/tp/.local/toolchains/bin` on `PATH`. The evidence is the operator's log since its last roll (22:37 UTC) and Zot's retained log (23:29 UTC on), which covers w37/m1138's second site, `qa-20261222-m1138-small` (disposable, already deleted), from creation to its first push. Times are UTC.

**Why w8-routine/m985's link never worked.** Both of w37/m1138's new static sites logged `native base not linked whole; the push uploads the rest`, `linked: 5`, `net/http: timeout awaiting response headers`. Zot's log for the second shows the link's mounts taking 0.9, 1.0, 0.9, 0.9, 1.2 and then 4.4 s, the sixth answered `201` after the operator had given up. The same mounts at 23:41, two minutes later, took 25–50 ms each. Zot was not slow at random:

- A new App's ACL is a write to Zot's `config.json` (its htpasswd entry is a separate, cheap reload). Each such write makes Zot stop and restart all its background tasks (`HotReloader.reloadConfig`, `StopBackgroundTasks` then `StartBackgroundTasks`, v2.1.22 and v2.1.24 alike). That means garbage collection of every repository, a dedupe pass over every digest (about 1,056, each walk of the whole store under its read lock, then its write lock), and a scrub that re-hashes every image's layers under the store's read lock. Each of the 11 reloads between 23:35 and 23:58 started a pass that lasted about 2.5 minutes of dedupe and scrub and up to 10 minutes of GC.
- With `dedupe: true`, every blob `HEAD` and mount takes the store's write lock (`ImageStore.CheckBlob`), so it waits for whichever image the scrub is reading. The 4.4 s mount ran while two scrubs held the lock (23:38:39.8–42.2).
- The site was created at 23:38:28. Its ACL reloaded Zot at 23:38:30, the link ran at 23:38:33–42 and the push at 23:39:47–23:40:05. Both landed inside the pass the site's own ACL had started. Every new App's first build does.
- The shared transport waits 3 s for response headers (`httpclient.newDirectTransport`), and `LinkPlatformBase` stopped at its first error. That was candidate (a) and (c) of w8-routine/m985's list together: the 3 s bound, met on the link's mounts, not the seed's. The seed itself had worked: `bex_native-base:linux-amd64-a29b7452…` was there.

**What each request of the cold push waited on (t001).** The push of `qa-20261222-m1138-small`'s 2.2 MB carrier was 21 requests in 17.3 s on one connection (per blob `HEAD`, `HEAD`, `POST`, `PATCH`, `PUT`, then the manifest). Zot logs when each request's authentication finished and when it answered, so each request splits in two:

| | sum over the push | per request |
| --- | --- | --- |
| from Zot's previous answer to this request's authentication done | 13.0 s | 0.5–1.0 s (20 gaps) |
| from authentication to Zot's answer | 4.3 s | 3 ms–1.4 s: the `busybox` `PATCH` 1.40 s and `PUT` 0.44 s, the manifest `PUT` 0.62 s, the lock waits above |

The first part is Zot's authentication. Zot runs one bcrypt compare of the request's password against its htpasswd entry on every request and caches nothing (`AuthnMiddleware.basicAuthn`), then records the user's groups in its metadata database. Every entry the operator wrote was at `bcrypt.DefaultCost` (10), 113 of the 114 on production. The builder's own entry is cost 5. In the same log, on one connection each:

| | Zot idle (00:09–00:23) | during a post-reload pass |
| --- | --- | --- |
| an App's credential (cost 10), answer → next authentication | about 100 ms | 0.5–1.0 s (p50 0.52 s over 268) |
| the builder (cost 5), answer → next authentication | about 30 ms per whole request (23:41) | 70–120 ms |
| blob `HEAD`, authentication → answer | p50 3 ms | p50 51 ms, max 0.19 s |
| mount, authentication → answer | p50 25 ms, max 48 ms | p50 23 ms, p90 0.93 s, max 4.4 s |

On the pinned Zot in the harness (`--cpus 2`, this host), an authenticated `GET /v2/` took p50 61 ms with a cost-10 entry and 6 ms with a cost-4 entry, and a carrier's first push took 1.9–2.1 s against 1.3–1.5 s. On production the compare is slower still during the pass, so the wait it adds there is most of the 13 s. Zot's CPU limit does not decide it: Zot's CPU was throttled in 0.4% of its periods over 4.6 days (14,537 of 3.35 M). The node is a shared 4-vCPU `cx33`, which the pass and the builds on it share.

**The cuts.**

- **t001:** every htpasswd entry the operator writes is at `bcrypt.MinCost` (`registry.zotCredentialCost`), and an entry at another cost is rehashed with the same password on its App's next pass (an htpasswd reload, which restarts no background task). The passwords are 128 random bits, so the cost protected nothing. [ADR022 § Registry access control](../../../../docs/ADR022-tenant-isolation.md#registry-access-control-w7m8) records the reasoning. Pinned by `TestEnsureCredsHashesAtTheCredentialCostAndMovesOlderEntries`, which fails with the migration reverted (`the older entry stayed at cost 10`). The kubelet's pull of the carrier for the publish Job's `extract` step authenticates the same way, so it gains too.
- **t002 and w8-routine/m985's cause:** the platform repository keeps the pinned `busybox` beside the common base (`build.NativeImageBases`, `BaseSeeder.Images`), and a native build links the base its image is built on (`build.NativeImageBase`: `busybox` for a static site's carrier). `LinkPlatformBase` lets each mount wait 30 s on a clone of the caller's transport and goes on past a failed mount, and `linkNativeBase` runs the mounts beside the reconcile for up to 2 minutes, since the App has two reconcile workers. Tests: `TestStaticCarrierPushSendsOnlyItsOwnLayersOnceBusyboxIsLinked` (`BEX_TEST_ZOT=1`) fails with `NativeImageBase` reverted to the common base (the push uploads `busybox`). `TestLinkPlatformBaseWaitsOutARegistryHeldBehindItsStoreLock` fails without the patience, with production's `timeout awaiting response headers`. `TestLinkPlatformBaseGoesOnPastARefusedMountAndClosesItsSession` and `TestLinkPlatformBaseStopsWhenItsContextEnds` cover the rest. `TestZotNeverHydratesBlobsAcrossRepositoriesOnRead` is unchanged.
- **t003:** the App controller enqueues the App when a build pod's image phase exits 0 (`build.PushedImage`, which is when a build succeeds; `cache-save` may run on for a minute) and when a build or publish Job turns `Complete` or `Failed` (`plane_wake.go`). Both come from the manager's existing cluster-wide Pod and Job informers. The polls stay as the backstop. The envtest `A static site's build and publish wake its App when they end (w37/m1139)` runs the build in its own namespace, as production does. It saw the publish Job 0.24–0.29 s after the push and the site live 1.2 s after its publish Job's end. With either watch removed it fails (`not on the build's 5s poll`, `not on its 3s poll`). `TestPlaneJobEndedPassesOnlyABuildOrPublishJobsEnd` and `TestBuildPodPushedPassesOnlyThePushsSuccess` show that status changes short of the end reconcile nothing.
- **t004:** `staticHandoverDelay` is 1 s, from 2 s. The static-server rebuilds at most every 250 ms after an App change (`appwatch.rebuildInterval`), so a second covers its reload, and a redeploy never waited on it. The envtest's bound of 2 s from the publish's end to live fails with 2 s restored. The publish pod's start is its scheduling and two pulls. The helper image is digest-pinned and pulled once per node. The carrier is new each deploy and comes from Zot with the App's pull credential, which t001 makes cheap.

**Step times, Job creation to live.** Before, from w37/m1138's evidence on pin `ef22e67e8d9f`: push → publish Job 1–9 s (the 5 s poll); Job created → `extract` started 1–6 s; `extract` and `variants` under 1 s each; upload 1 s (once 9 s, the store); Job complete → live 2–6 s (the 3 s poll and the 2 s handover). After, in the envtest: push → publish Job 0.3 s, Job end → live 1.2 s on a first deploy. The pod's own steps are unchanged, and t005 measures them with the push on production.

**Left as it is.** The post-reload pass itself is Zot's: every config write restarts it, and bex writes one per new App. Its lock waits remain in a first push's answers, 4.3 s of handler time on `qa-20261222-m1138-small`'s push, less the 1.85 s of the `busybox` blob the link now saves. Zot's scrub runs after every reload, not once a day as `interval: 24h` says, and re-reads every image's layers each time. Turning it off would change [ADR060 D4](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d4--registry-hardening-for-the-build-path)'s integrity tripwire, so t005's figures decide whether that is needed. bex-api's projector spaces watch-driven passes by `max(1 s, 3 × the last pass)` (`watchKickSpacing`), which may add to the time from the App's Running to the deploy row's `live`. Its pass duration could not be read from here: the API server's proxy to bex-api's metrics and to Prometheus timed out. t005 reads the whole interval from the build log.

## Parked (2026-12-22)

t001–t004, t006 and t007 shipped in `9f17c9ab37`. t005 measures the interval on production, so it needs a pin carrying that commit.

- **Gate:** pin must carry `9f17c9ab37`.
- **Next, once it does:** t005 as written. As the QA user in `bex-canary`, create the disposable free two-file, 30-byte static site of w37/m1138's before figures (`render-examples/express-hello-world@039c347`, publish directory `out`). Give it a first deploy, a new repository and so a cold push, then a cached redeploy, and read each interval from the build log and the REST deploy rows. Read the operator's log for `native base not linked` and Zot's log for the cold push: the `busybox` layer should be mounted, not uploaded, and an App's requests on one connection should be tens of milliseconds apart. Delete the site and confirm `404`. If either interval misses 8 s, record the remaining breakdown, and decide from it whether Zot's post-reload pass (§ Findings, "Left as it is") needs its own item.
- **Production access works from this host:** put `/home/tp/.local/toolchains/bin` on `PATH` before `bash scripts/ops/fetch-app-kubeconfig.sh`.

## Unblocked (2026-12-23)

- **Items:** w37/m1139/t005, w37/m1139/t008.
- **Source:** verified finding, the gate's own form. The newest `chore(deploy): pin platform images to 93e023a28f2b` (`593bfa5cea`, 2026-12-23 05:33 UTC) carries `9f17c9ab37`: `git merge-base --is-ancestor 9f17c9ab37 93e023a28f2b` succeeds. The `bex-controller-manager` pod runs that pin's operator digest (`sha256:b59cd739cd4c…`, rolled 05:36 UTC).
- **Remaining gates:** none. t005 runs its live check as § Parked says, in `bex-canary` with a free static site marked (disposable), and t008 closes the milestone if both intervals are within 8 s.

## Evidence (2026-12-23, pin `93e023a28f2b`)

Taken in `bex-canary` with one free static site, `qa-20261223-m1139-small` (`srv-dcln0q7ojpmc73diecig`) (disposable), created through the QA user's API key (revoked after the run) at 06:55:36 UTC and deleted at 07:05:51 UTC. It lived 10 minutes on the free plan ($0), and after it `GET /v1/services/srv-dcln0q7ojpmc73diecig` and its host both answer 404. It is the site of w37/m1138's before figures: `render-examples/express-hello-world@039c347`, publish directory `out`, and the build command `mkdir -p out && printf "<h1>hello</h1>" > out/index.html && printf 0123456789abcdef > out/data.txt` (14 and 16 bytes). Times are UTC. The build command's end is its `==> Uploading build...` line, 1 ms after `==> Running build command`, read with `bex logs -r <srv> --type build --direction forward`. Live is the REST deploy row's `finishedAt`, which equals the `==> Your site is live` line to the microsecond. Step times come from the Jobs' own container times (whole seconds) and from Zot's log.

| deploy | build command → live | `Uploaded in` | `Build successful` → live |
| --- | --- | --- | --- |
| before (pin `ef22e67e8d9f`), first, cold | 34 s | `18.9s` | 15.0 s |
| first, cold (`dep-dcln0q7ojpmc73diecj0`) | **48.3 s** | `34.8s` | 13.4 s |
| before, redeploy, cache hit | 20.6 s | `1.2s` | 19.4 s |
| redeploy, cache hit, inside Zot's pass (`dep-dcln2ju9gh4s73e1jdsg`) | **8.5 s** | `1.6s` | 6.9 s |
| redeploy, cache hit, after the pass's dedupe (`dep-dcln4hu9gh4s73e1jghg`) | **7.5 s** | `0.7s` | 6.8 s |
| Render (public log) | 4 s | | |

The cold deploy misses 8 s by 40 s, and the cached one sits on the bar, so definition of done 4 does not hold.

**What t001–t004 changed, as measured.**

- **t002: `busybox` is linked, not uploaded.** The link's mount (`POST …/blobs/uploads/?from=bex_native-base&mount=sha256:68fe9bff2ad4…`) answered 201 at 06:55:38.7, 0.8 s after the site's ACL reload, and the push's `HEAD` of that digest answered 200. The operator's log for the App from 06:55 to 07:06 has no `native base not linked` line; a link that worked logs only at V(1).
- **t001: authentication no longer waits.** From Zot's answer to the next request's authentication took 0.07–0.22 s over 15 gaps, 2.2 s in all, against 0.5–1.0 s and 13.0 s over 20 gaps before. That is not the tens of milliseconds an idle Zot gives, because the push ran inside the pass below.
- **t003: the Jobs wake their App.** In all three deploys the publish Job existed within a second of the push's manifest `PUT` (06:57:18.7 → 06:57:19, 07:00:22.0 → 07:00:22, 07:04:30.6 → 07:04:31), where it took 1–9 s before.
- **t004.** From the Job's `Complete` to live took 4 s on the first deploy and 0.9 s and 1.4 s on the redeploys, where it took 2–6 s before.

**Where the cold 48.3 s went.**

- **The push, 34.9 s** (06:56:43.8 → the manifest `PUT` at 06:57:18.7). Its 16 requests spent 2.2 s between requests and 32.0 s in Zot's handlers, against 4.3 s before. Two of the three `POST /blobs/uploads/` took 5.9 s each, the blob `PUT`s 8.0 s, 3.4 s and 0.9 s, the manifest `PUT` 2.2 s and the `HEAD`s up to 1.4 s. Each answer came as one of Zot's background tasks let go of the store: the first `POST` the moment the GC of `bex_native-base` ended (06:56:47.3–06:56:53.3), and most others right after a `deduping blobs for digest` step finished, one about every second.
- **Why Zot was busy.** Creating the site wrote its ACL to Zot's config. Zot logged `config file changed` at 06:55:37.9 and again at 06:55:38.9. The first reload restarted GC, dedupe and scrub at once. The second waited for those tasks to stop, loaded at 06:56:14.7 and restarted them again, 30 s before the push. Dedupe ran until about 07:02 and GC after it. A new App's first push always lands in this pass, because the App's own ACL write starts it (§ Findings, "Left as it is").
- **The publish Job, 13.4 s.** The push to the Job took 0.3 s. From the Job's creation to extract's start took 4 s, which is the pod's start and the carrier's pull; the pull's requests (06:57:20.8–06:57:23.1) ran inside the same pass. Extract, variants and upload started at 06:57:23, :24 and :25, one second apart. From upload's end to the Job's `Complete` took 3 s, and from there to live 4 s: the 1 s handover, then 3 s from the operator's `static site running` (06:57:29) to the row's `live` (06:57:32.05).

**Where the cached 7.5 s went** (07:04:29.9 → 07:04:37.4). The push took 0.7 s and the push to the Job 0.4 s. From the Job to extract took 1 s, and extract, variants and upload ran 07:04:32–07:04:34. From upload's end to the Job's `Complete` took 2 s. The pod's `PodReadyToStartContainers` turned `False` at 07:04:35, because the kubelet reports a pod's terminal phase only after its sandbox is torn down. From `Complete` to live took 1.4 s. The 8.5 s redeploy took the same steps: push 1.6 s, the three steps 07:00:23–07:00:25, the Job's `Complete` 3 s after upload's end (07:00:28), and live 0.9 s after that.

**Decision.**

- **Zot's post-reload pass gets its own item, [w37/044](../../done/044.md), promoted to [w37/m1146](../../done/m1146/README.md).** With the authentication wait gone, it is nearly all of the cold push: 32.0 of its 34.9 s.
- **The publish Job's tail gets [w37/045](../../blocked/045.md).** The cached interval is now 6.8–6.9 s from the push to live, and 3–4 s of that is the kubelet's teardown before the Job reads `Complete` plus a second per step.
- t005 runs again once both are in production.

## Parked (2026-12-23)

t005 ran on pin `93e023a28f2b` and missed the bar (§ Evidence above). t006 and t007 cover code that shipped in `9f17c9ab37`, which is still in force, so neither needs to run again.

- **Gate:** w37/044 and w37/045. When each fix lands, its worker re-gates this milestone's workstream line on its commit in the checkable pin form.
- **w37/045 landed (2026-12-23)** in `a7c7ea1dd7`: the publish is live at its last step's exit, and bex-api runs a settled release's pass at once. The workstream line now names it as ``pin must carry `a7c7ea1dd7` ``, beside w37/m1146's part, which is still free text.
- **w37/m1146 landed (2026-12-23)** in `2a179bd6e6` and `9bb29546ff`: production's Zot is bex's build, whose config reload restarts no GC, dedupe or scrub for an access-control change, and a new App in a workspace that already has Apps makes one `zot-config` write that leaves the storage block as it is. In the pinned-Zot harness the first push after a grant read `Uploaded in 0.5s`–`1.3s`, against `2.4s`–`4.9s` on upstream v2.1.22. The workstream line now names both fixes as ``pin must carry `a7c7ea1dd7`, `9bb29546ff` ``.
- **Next, once production carries both:** t005 again, on a new disposable site of the same 30-byte shape, with a first deploy and a cached redeploy. If both are within 8 s, record them here and in ADR029's "Verified live" paragraph for w37/m1139, then run t008.

## Unblocked (2026-12-24)

- **Items:** w37/m1139/t005, w37/m1139/t008.
- **Source:** verified finding, the gate's own form. The newest `chore(deploy): pin platform images to c021b2d71208` (`f367d6a6a3`, 2026-12-23 21:44 UTC) carries both `a7c7ea1dd7` and `9bb29546ff`: `git merge-base --is-ancestor <sha> c021b2d71208` succeeds for each.
- **Remaining gates:** none. w37/m1146/t005's walk on that pin took this milestone's three deploys: a first deploy into a new repository and two cached redeploys of the 30-byte site. It recorded each deploy's build-command end from the build log, its `Uploaded in` and its live time from the REST deploy row, and it recorded the site's deletion with `GET` 404. That is every figure definition of done 4 measures, so t005 cites the walk (§ Evidence below) instead of walking again, and t008 closes the milestone.

## Evidence (2026-12-24, pin `c021b2d71208`, w37/m1146/t005's walk)

w37/m1146/t005 walked the same 30-byte site, `qa-20261224-m1146-small` (`srv-dcm78t19qj3c73bdq2o0`) (disposable; free, deleted, `GET` 404). Its first push read `Uploaded in 0.9s`, and the push's longest request took 79 ms in Zot's handler, where on pin `93e023a28f2b` they read `34.8s` and 8.0 s. The walk also took two cached redeploys for this milestone's t005 and w37/045. [w37/m1146's Evidence](../../done/m1146/README.md#evidence-2026-12-24-pin-c021b2d71208) has each deploy's build-command end, `Uploaded in`, live time and publish Job steps, to cite rather than walk again.

Cited for w37/m1139/t005. The build command's end is its `==> Uploading build...` line, 1 ms after `==> Running build command`, read from the build log (`GET /v1/logs?type=build&direction=forward`). Live is the REST deploy row's `finishedAt`, which equals the `==> Your site is live` line. Times are UTC.

| deploy | build command's end | `Uploaded in` | live | build command → live |
| --- | --- | --- | --- | --- |
| first, cold, a new repository (`dep-dcm78t19qj3c73bdq2og`) | 01:26:15.653 | `0.9s` | 01:26:23.329 | **7.7 s** |
| redeploy, cache hit (`dep-dcm79nest30c739qnkfg`) | 01:27:48.417 | `0.7s` | 01:27:53.834 | **5.4 s** |
| redeploy, cache hit (`dep-dcm7acmst30c739qnki0`) | 01:29:18.477 | `0.9s` | 01:29:23.298 | **4.8 s** |
| before (pin `93e023a28f2b`), first, cold | | `34.8s` | | 48.3 s |
| before (pin `93e023a28f2b`), redeploys, cache hit | | `1.6s`, `0.7s` | | 8.5 s, 7.5 s |
| before (pin `ef22e67e8d9f`), first and redeploy | | `18.9s`, `1.2s` | | 34 s, 20.6 s |
| Render (public log) | | | | 4 s |

Definition of done 4 holds. The first deploy and both cached redeploys went live within 8 s of their build command's end. The site was free, lived 5 minutes ($0) and was deleted at 01:29:47 UTC, and after that `GET /v1/services/srv-dcm78t19qj3c73bdq2o0` and its host answered 404. ADR029's "Verified live" paragraph for w37/m1139/t005 records the figures.

- **The cold 7.7 s.** 0.48 s passed from `==> Uploading build...` to the push's first `HEAD`. The push itself took 0.42 s, to the manifest `PUT`'s answer at 01:26:16.553. The `busybox` layer was mounted from the platform repository (201 in 23 ms) and its `HEAD` answered 200, so t002's link held. The publish Job existed at 01:26:17. Extract and variants started at :18, upload ran :19–:20, the operator logged `static site running` at 01:26:22, and the deploy was live at 01:26:23.33.
- **The cached 5.4 s and 4.8 s.** Each push (four `HEAD`s and the manifest `PUT`) took 0.11 s. Their publish Jobs existed at 01:27:50 and 01:29:19 (whole seconds), and each redeploy went live within about a second of `upload`'s exit, 1–2 s before its Job read `Complete`.
- **Closed (2026-12-24).** t005's acceptance holds on these figures, so t008 closes the milestone. The 5 s bar that w37/045 sets for cached redeploys is that item's own, and it is still parked on its pin gate.
