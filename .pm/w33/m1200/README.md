# w33 · m1200 — A cached native build downloads its service's own cache, not the platform layers its node already holds

**Worker:** worker33 **Goal:** a cached native build stops fetching about 1 GB of base, runtime and tool layers that the [ready copy](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w33m984--a-native-build-starts-from-a-ready-copy) on its node holds unpacked. That is 7 to 8 s of every cached native build, between the checkout and the build command. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Choose by measurement: the three directions against today's build, in the operator's own pod; a go or a no-go, recorded in ADR060 D3 | 2h | — |
| [t002](t002.md) | What a build that starts from the copy stores: the chosen direction's save half | 1h30m | t001 |
| [t003](t003.md) | What the next build fetches, and every short or lost cache builds clean: the restore half | 1h30m | t002 |
| [t004](t004.md) | Build test: a cached build in pod order, against a store that takes time per byte, held to the budget | 45m | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout: production walk with the bex CLI | 45m | t007 |

Total: **8 tasks, about 8h05m**. Estimates are not measured.

## Definition of done

1. **The choice is measured.** t001 records one table: today's build and each direction, for a cached Node build, a cached Python build, a runtime the copy does not hold, and the first build after the copy changed. It ends in a go or a no-go. On a no-go, t002 to t008 are not started and the milestone ends as t001 says.
2. **It is faster on production.** In `bex-canary`, with the bex CLI and the QA user, the second deploy (source changed) of a disposable free native Node service from `examples/hello-node` reaches `Running build command` within 20 s of `Checking out commit`, and so does the second deploy of one from `render-examples/flask-hello-world`. Neither log's `Downloaded` line says more than 300 MB (it says 1.1 GB and 1.0 GB today). The services are then deleted and answer `404`.
3. **A lost or partial cache never fails a build.** A build test runs the cache phases and the buildkit phase in pod order for each way a cache can be short, and each build exits 0 and runs its command:
   - the store is empty, or cannot be listed;
   - the index names a blob that neither the store nor the copy holds;
   - the copy changed since the last build, so a blob that build left out is not in the new one;
   - this build has no copy, and the last one did;
   - whatever the last build left for this one to read (a marker, a list) is missing or garbage.

   Each case fails with its guard taken out.
4. **A tenant's cache key and files are read only where they are today.**
   - The store's credential is in `cache-check`, `cache-restore`, `cache-purge`, `cache-save` and the purge Job alone, never in the clone or `buildkit`.
   - Each phase reaches its own App lifetime's prefix alone.
   - `cache-save` still opens tenant files only through an `os.Root`, as the regular files it listed, and makes every object key itself.
   - The copy is mounted read-only in `buildkit` alone, and nothing a tenant wrote reaches it.

   The tests that hold this today pass with no assertion loosened: `TestS3BuildCacheKeepsEveryCredentialOutOfBuildKit`, `TestXDGCacheKeepsEveryCredentialOutOfBuildKit`, `TestS3BuildCacheTargetsOnlyThisAppLifetime`, `TestS3CacheSaveStoresNothingTheTenantPointedElsewhere`, `TestCacheSaveRefusesSymlinkSwappedMidUpload`, `TestTheReadyCopyIsMountedInANativeBuildsBuildkitAlone` and the `bex-build-job-shape` admission tests.
5. **A build without the ready copy behaves as now.** A Dockerfile build, a registry-backend build and a native build given no copy get the Job they get today, and they restore, import, export and store a whole layout as today (a test compares them). The one difference allowed is what an earlier build that had the copy left in the store: a native build with no copy that finds such a cache builds clean, like a first build, and t001 says how often that happens.
6. ADR060 D3 says what is stored, what is fetched and what happens when either is short, and [`live-deploy-following.md`](../../../docs/render-artifacts/live-deploy-following.md) gives the new cached timing.

## Ordered with w22/m1174

[w22/m1174](../../w22/blocked/m1174/README.md) covers the same stretch of code: the layer cache's export and upload, after the image's solve. **Neither waits for the other, and this one goes first.**

- **Why first.** w22/m1174's code is shipped. What is left is a Wasabi root key only the user can make, then `BEX_BUILD_CACHE_KEYS=workspace` on production and a walk. It has no date, and nothing here needs it.
- **Both orders have to work.** The switch can come at any time, so t002 to t004 hold in both of `buildkitBesidePush`'s orders:
  - Today's: BuildKit runs whole, its cache export included, before the push and `cache-save`.
  - w22/m1174's: the push comes right after the image, and the cache's export after the push.
- **What w22/m1174 needs from here stays true.** `cacheReadyFile` is written last, once what `cache-save` stores is final. No solve runs while the push does. A failed export leaves the build successful.
- **The switch cools no cache made here.** `identity.BuildCacheRoot` gives the same root under either key.
- **w22/m1174's last walk may need another fixture.** It reads that `Build successful` comes before the cache's export ends. If t001 picks direction 2, a native build whose toolchain the copy holds exports no layer cache. That walk then needs a runtime the copy does not hold (Ruby, or Node 20). t008 reports which.

[w33/m867](../blocked/m867/README.md) (the `$XDG_CACHE_HOME` archive's compression) is a separate object and is not touched here.

## Triage (2026-12-29, `/loopx w33`, `main` at `59d18cdcd0`)

The premise of [w33/047](../done/047.md) holds, and none of its directions has been tried.

- **The whole layout is fetched.** `cache-restore` runs `aws s3 sync` over the App's `layer-cache/` prefix (`s3CacheRestoreLayer`, `lego/operator/internal/build/s3cache.go`), and the export is `mode=max` (`cacheExport`, `solves.go`), so it carries every toolchain layer.
- **What the layer cache is still good for is small** when the build starts from the copy. Every release runs its build command (`nativeReleaseRevision`, `native.go`), so the layer cache serves the toolchain steps and an unchanged source copy, and nothing after them.
- **The step that fetches cannot see the copy.** Only `buildkit` may mount it (`withNativeReady`, and the `bex-build-job-shape` policy). `cache-restore` runs before the resolver has written the Dockerfile, so it does not know the toolchain either.
- **About each direction,** from the code:
  1. _Do not store what the copy holds._ `s3CacheRestoreLayer` drops a layout with a missing blob as `incomplete`, so that check has to move to, or be repeated in, the phase that sees the copy. `/cache-in` is mounted read-only there. `cache-save` needs no change to store less: it stores the blobs it finds and removes the ones the layout no longer has.
  2. _No layer cache for a toolchain the copy holds._ The hash exists: `BEX_DEPS_KEY` is the Dockerfile up to its source copy (`xdgSeed`), and `TestTheReadyCopyHoldsTheToolchainARealBuildRuns` holds the copy's shapes to what builds run, byte for byte. But a build that exports nothing leaves the stored layout where it is (`saveLayer` answers `skipped`), so the old gigabyte would be fetched again on every build until something removes it. If the service has no archive either, the log loses its `Downloading cache...` line.
  3. _Download beside the clone._ It fetches the same gigabyte, so on its own it cannot meet definition of done 2. It is an addition at most. `cache-check` holds back the download so that a bad ref fails without paying for it, and keeps the store's credential away from `git`.
- **More than an hour, over more than one task:** a measured choice, a change to the save, one to the restore, the lost-cache cases, a budget test and a production walk.

## Source + Goal linkage

- **Source:** promoted from [w33/047](../done/047.md), found by [w33/m984](../blocked/m984/README.md) (w33/m984/t008's production walk, 2026-12-29).
- **Goal linkage:** Render parity ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). Nine public Render logs reach the build command 0.7 to 16.7 s after the checkout. bex's cached Node build took 34.7 s, and 7 to 8 s of that was this download.
- **Expected outcome:** every cached native build that starts from the copy reaches its command about 7 s sooner, and stores and fetches about 1 GB less.
- **Why now:** a cached deploy is what a customer sees every day, and it is the shape w33/m984 is expected to miss still: its next walk is expected to read about 25 s against 20 s until this ships.
- **Render parity included:** the build log's `Downloading cache...` and `Downloaded … in …s.` lines change what they say, and may change when they appear.
