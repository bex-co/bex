# w37 · m1139 — A static site goes live within seconds of its build command's end, as Render's does

**Worker:** worker37 **Goal:** a static site's deploy goes from the end of its build command to `==> Your site is live` in under 8 s, cold and cached, against 34 s and 20.6 s on production pin `ef22e67e8d9f` and Render's 4 s. A cold push sends only the layers its build made, each registry request stops waiting about half a second, and the operator learns that a build or a publish Job has finished when it finishes, not on its next poll. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Find what each request of a cold static push waits on, and cut it | 2h | — |
| [t002](t002.md) | A static site's build links the pinned `busybox` layer from the platform repository, so its first push sends only its own layers | 1h30m | — |
| [t003](t003.md) | The App reconciler wakes when a build Job or a publish Job finishes, not on its 5 s and 3 s polls | 2h | — |
| [t004](t004.md) | Cut the publish Job's start and the steps from its completion to live | 1h | t003 |
| [t005](t005.md) | Live check in `bex-canary`: the 30-byte site is live within 8 s of its build command, cold and cached | 45m | t001, t002, t004 |
| [t006](t006.md) | Simplify | 20m | t001, t002, t004 |
| [t007](t007.md) | Test coverage | 45m | t001, t002, t004 |
| [t008](t008.md) | Closeout | 10m | t005, t006, t007 |

Total: **8 tasks, ~8h30m**.

## Definition of done

1. A pinned-Zot push test (beside `TestNativePushSendsOnlyItsOwnLayersOnceThePlatformBaseIsLinked`, `BEX_TEST_ZOT=1`) shows that a static site's first push to an empty App repository uploads only the layers its build made and its config, the pinned `busybox` layer linked from the platform repository before the build. The push still succeeds when the platform copy is missing or a mount is refused, a layer only another App's repository holds is still uploaded, and an App's credential still gets `403` on the platform repository. The test fails with t002 reverted. `TestZotNeverHydratesBlobsAcrossRepositoriesOnRead` is unchanged.
2. t001 names what each cold push request waited on, with its measurement, and the cut is pinned by a test that fails without it. Where the wait is production's alone (its node, volume or network), the README records the evidence and t005's figures show the cut.
3. An envtest shows that a build Job's completion creates the publish Job, and a publish Job's completion makes the release live, each within 1 s rather than on `buildObserveRequeue` (5 s) and `publish.ObserveInterval` (3 s). The polls stay as a backstop, and a Job's status changes short of its end do not reconcile the App.
4. On production, on a disposable free static site in `bex-canary`, the two-file, 30-byte site of w37/m1138's before figures goes live within 8 s of the end of its build command on its first deploy (a new repository) and on a cached redeploy. That is measured from the deploy's build log and its REST deploy row, recorded in `## Evidence` below and in [ADR029](../../../docs/ADR029-static-sites.md)'s "Verified live" paragraph, and the site is deleted (`GET` 404).

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/039](../done/039.md), filed by [w37/m1138](../done/m1138/README.md)'s live check (`29ff874f63`, `3c342075ff`), 2026-12-22.
- **Findings at promotion** (`main` at `557d155225`, 2026-12-22):
  - **The figures** ([w37/m1138's Evidence](../done/m1138/README.md#evidence-2026-12-22-pin-ef22e67e8d9f)). The 30-byte site read `Uploaded in 18.9s` cold and `1.2s` cached. Its cold push was about 20 sequential Zot requests 0.3–1 s apart: `HEAD` 404, `HEAD` 404, `POST`, `PATCH` and `PUT` per blob, then the manifest. Each was logged with `user profile successfully set`. Most `zot-htpasswd` entries are bcrypt cost 10. Neither is proven to be the wait. After `Build successful`, 1–9 s passed until the publish Job existed, 1–6 s until extract started, under a second each for extract and variants, 1 s (once 9 s) for the upload, and 2–6 s from the Job's completion to live.
  - **The `busybox` layer goes up every time.** The carrier is `FROM nativePreparerImage` (`lego/operator/internal/build/native.go:159`, `:657`), so every static carrier carries the same 2,211,514-byte layer (`sha256:68fe9bff2ad4…`). `linkNativeBase` (`lego/operator/internal/controller/native_base_link.go`, called at `app_controller.go:1557` for every native build, a static site's included) links the native common base (`build.NativeCommonBase()`), which a static carrier does not hold, and nothing links `busybox`.
  - **The operator polls both Jobs.** A running build is re-read every `buildObserveRequeue` (5 s, `app_controller.go:1324`) and a publish every `publish.ObserveInterval` (3 s, `lego/operator/internal/publish/publish.go:69`), and a first publish keeps its host on the activator for `staticHandoverDelay` (2 s, `app_controller.go:5902`). `SetupWithManager` (`app_controller.go:9695-9717`) owns Deployments and watches Pods by `labelApp`, but watches no `batchv1.Job`. Build-plane objects are read through an uncached client (`buildPlaneClient`, `app_controller.go:3208`), so a watch on build Jobs needs an informer of its own or a channel source such as `buildSlotFreed`'s.
  - **The shared mechanism is unproven in production.** [w8-routine/m985](../../w8-routine/blocked/m985/README.md) is parked because its link did not take effect on pin `882ad4b76eee` (w8-routine/m985/t009, cause unknown, one candidate the shared transport's 3 s `ResponseHeaderTimeout`). t002 reuses that seed and link, so t005 reads whether the `busybox` link held, and t002 or w8-routine/m985/t009 fixes it, whichever finds the cause first.
  - **Production access from this host.** On 2026-12-22 `bash scripts/ops/fetch-app-kubeconfig.sh` stopped on `kubectl: command not found`. t001 and t004 work from the pinned Zot and skopeo and the envtest first, and read production only where a figure there decides the cut.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) (a deploy's timing is customer-facing behavior), [ADR029](../../../docs/ADR029-static-sites.md) (the publish Job and the carrier), [ADR060 D1](../../../docs/ADR060-build-worker-reliability-and-performance.md#d1--non-blocking-build-state-machine-in-the-app-controller) (the non-blocking build state machine whose polls t003 backs with a wake) and [D4](../../../docs/ADR060-build-worker-reliability-and-performance.md#d4--registry-hardening-for-the-build-path) (the platform repository).
- **Expected outcome:** a static site's deploy is live within 8 s of its build command, cold and cached, where it took 34 s and 20.6 s, and every native build's push stops paying for the per-request wait t001 cuts.
- **Why now:** w37/m1138 took the bytes out of the carrier, so what is left after the build command is round trips and polls, about 16–30 s of the 20.6–34 s. Each is a few lines in code bex owns, and Render's 4 s is the bar every static deploy is compared with.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard field, error or shape changes. The parity is the timing itself, which t005 measures against Render's public log (1kz-ma1/HINANEX#373: build command ended 01:58:28 UTC, live 01:58:32 UTC).
