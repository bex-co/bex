# w8-routine · m985 — A new service's first native build uploads in seconds, as its later builds do: its push links the platform's common base instead of sending it again

**Worker:** worker8 **Goal:** a new service's first native deploy stops spending 50–70 s more on `==> Uploading build...` than its later deploys. Today its push sends the whole 799 MB common base to the service's new, empty repository, though the registry already holds those blobs for every other native service. Render's `Uploaded in` reads 2–25 s on first deploys too. **Status:** done (t001–t007 shipped in `de5a1eb221`; t009 superseded by w37/m1139's `9f17c9ab37`; t008's walk on production pin `c021b2d71208` read first deploys' `Uploaded in` 17.3 s (Python) and 15.3 s (Node), within 10 s of their second deploys' 9.4 s and 9.3 s)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The registry keeps the pinned common base in a platform repository that every App identity can read and only the platform writes — **DONE** | 2h | — |
| [t002](done/t002.md) | A native push mounts the common base's blobs from that repository before its copy — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Push test against the pinned Zot: a first push to an empty repository sends only the image's own layers, and another App's blobs stay out of reach — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The runtime layers: measure what a first push still sends after t002, and share the runtime's layer the same way when it is the same in every service — **DONE** | 1h30m | t002 |
| [t005](done/t005.md) | Amend ADR060 D4 and ADR022 § Registry access control for the platform repository and the mount — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t009](done/t009.md) | On production, find why a new App's repository lacks the platform base at its first push, and fix it — **SUPERSEDED** by w37/m1139 (`9f17c9ab37`) | 2h | t007 |
| [t008](done/t008.md) | Closeout: production walk with the bex CLI — **DONE** | 45m | t009 |

Total: **9 tasks, about 10h50m**.

## Definition of done

1. A push test (t003) runs the native push phase's script, with the pinned skopeo, against the pinned Zot under the operator's own configuration: htpasswd, the per-App ACL and `hydrateBlobOnRead` off. The platform repository holds the base. A push to an empty App repository sends only the image's own layers and its config, counted as `PUT` uploads in Zot's log. A blob that only another App's repository holds is still uploaded, never linked. The test fails with t002 reverted.
2. A push still succeeds, and the build goes live, when the platform repository is missing or holds another base, and when a mount is refused. The mount only saves time.
3. On production, in `bex-canary` with the bex CLI and the QA user, check a disposable free native service from `render-examples/flask-hello-world` (Python) and one from `examples/hello-node` (Node). On each, the first deploy's `Uploaded in` is within 10 s of its second deploy's. The services are then deleted, and `GET /v1/services/<id>` answers `404`.
4. ADR060 D4 and ADR022 § Registry access control say what the platform repository holds, who writes it, and why an App's mount cannot link another workspace's blob. [ADR107](../../../../docs/ADR107-security-review-round24.md) S-4's pin of `hydrateBlobOnRead` off still holds, and so does `TestZotNeverHydratesBlobsAcrossRepositoriesOnRead`.

## Findings from triage (2026-12-21, `bbf80470e0`)

- **Why the first push sends the base.** BuildKit keeps the pulled base layers' own gzip blobs in the exported archive (`imageOutput`, `lego/operator/internal/build/build.go:728-736`). So every native image built on the pinned `nativeCommonBase` (`nativebases.go:38`; 20 layers, 799 MB compressed, per w8-routine/m984's triage) carries the same base digests. The push is `skopeo copy oci-archive:… docker://<registry>/<repo>:<rev>` (`build.go:2142`), in a fresh container with an empty blob-info cache. For each blob, skopeo sends a `HEAD` to the destination repository and has no other location to mount from.
- **Zot v2.1.22 answers that `HEAD` from the repository alone.** `resolveBlobPresence` (`pkg/api/routes.go`) calls `StatBlob` unless `storage.hydrateBlobOnRead` is on. bex pins that flag off for ADR107 S-4 (`TestZotNeverHydratesBlobsAcrossRepositoriesOnRead`, `lego/operator/internal/registry/creds_test.go:1245`), because the sandbox importer can read every workspace's snapshot repositories. `dedupe: true` saves disk, not the transfer.
- **An explicit mount is gated by the caller's read access.** `POST /v2/<repo>/blobs/uploads/?mount=<digest>` links the blob from the dedupe cache only when the caller can create in `<repo>` and read some repository that holds the digest (`canMount`; `from` is ignored). An App's build pushes as its own `app-…` user (`buildJobPushSecret`, `app_controller.go:2962`), which reads only its own image and cache repositories and the read-only `bex-cnb-builder` (`creds.go:130`, `zotconfig.go:568`). No repository that user can read holds the base on a first push. A platform repository that every identity can read, as `bex-cnb-builder` already is, would make the mount work without widening any tenant's reach.
- **Local reproduction** (`ghcr.io/project-zot/zot:v2.1.22` and `quay.io/skopeo/stable:v1.22.2` at the pinned digests, an internal Docker network, htpasswd and per-App ACLs shaped like `buildBaseZotConfig`, `dedupe: true`, synthetic images of one 48 MB base layer plus a 1 MB app layer). The counts are blob `PUT` uploads to the destination repository; each image has three blobs.

  | case | uploads |
  | --- | --- |
  | `appa` pushes to `appa`; then `appb` pushes the same base to its new `appb` | 3, then 3 |
  | `appb`'s second push | 0 |
  | the platform user copies the base to `bex-cnb-run` (`defaultPolicy: [read]`); `appc`'s first push | 3 |
  | `appe` first mounts the base's digest from `bex-cnb-run` (`201`), then pushes | 2 (only the app layer and the config) |
  | control: `appf` mounts a digest only `appa`'s repository holds | `202`, nothing linked |
  | `hydrateBlobOnRead: true` with `bex-cnb-run` seeded: `appd`'s first push | 2 |

  So the production pattern reproduces: a new repository receives every blob, and its second push sends none. Seeding a readable platform repository is not enough while `HEAD` stays repository-local. A mount from it is, and it leaves the S-4 pin as it is. Hydration would also work, but it would reopen S-4 for the importer, so this milestone does not use it.
- **What the fix leaves.** A first push will still send the layers BuildKit makes: the runtime's `COPY --link --from=<primary> /usr/local/ /usr/local/` (`nativebases.go:149`), the `ldconfig` and Python tools steps, and the app's own layers. Node's `--clear-cache` rebuild, which made every such layer again, read `Uploaded in 20.7s` against a cached 13.8 s, so on Node the base is most of the gap. Python's first push took 90.1 s against Node's 67.6 s, so 20 s or more of Python's gap may be its runtime and tools layers. t004 measures it. If those layers are the same in every service, they can be shared the same way.
- **Not checked here:** production's registry, because this host has no production kubeconfig (`HCLOUD_TOKEN` is unset, as for w8-routine/m781). The fix does not need it. t001's seed and t002's mount run in the operator's Jobs, and t008's walk reads `Uploaded in` with the bex CLI.

## Worked (2026-12-21, `6ea9496aa0`)

**Verdict: work.** The premise held on `6ea9496aa0`: the native push copied the archive to the App's own repository with no mount (`build.go:2142`), and `hydrateBlobOnRead` was still pinned off (`creds_test.go:1245`).

**Deviation from t001 and t002: the operator links the base, not the push script.** The tasks had the push phase mount the base with the App's own credential, which needed read on the platform repository for every identity (a `defaultPolicy: ["read"]` like `bex-cnb-builder`'s) and a `curl` step in the push script that parses the authfile and the manifest with `awk`. Instead, once the operator has created an App's native build Job, it mounts the platform copy's layers into the App's repository itself, with the builder's credential (`AppReconciler.linkNativeBase`, `registry.LinkPlatformBase`). The intent holds and the push's `HEAD`s find the base the same way. What it changes:

- The platform repository needs no tenant grant at all. It has no ACL entry, so the `**` rule and the `adminPolicy` leave it to `bex-builder`, and an App's credential gets `403` on it (t003's test). No tenant's reach changes, not even to read the public base.
- No credential, registry host or digest is handled in the push script, which is unchanged, as is its narration.
- The link runs before the build, so its seconds stay out of `Uploaded in` entirely.
- The seed is an in-process copy (`registry.BaseSeeder`, a leader-only runnable beside the registry forecast) rather than a Job, with the same `ghcr.io` client the native rollback rebase already streams base layers with (`ExternalRegistryHTTPClient`). It needs no new RBAC: it reads the push Secret the forecast reads.

**What shipped:**

- t001: `registry.PlatformBaseRepository` (`bex_native-base`), `PlatformBaseTag` (`<os>-<arch>-<pin's hex>`), `SeedPlatformBase` and `BaseSeeder`, wired in `cmd/manager` (`setupAppReconciler`). The seed stores the base's linux/amd64 manifest byte for byte with its config and layers, so its layers are the very blobs BuildKit exports into every native image. Tests: `TestBaseSeederCopiesThePinnedBaseOncePerPin` (a seeded pin is left alone, a moved pin seeds again), `TestBaseSeederNeedsThePushSecret`, `TestNoAppOwnsThePlatformBaseRepository`. `TestZotNeverHydratesBlobsAcrossRepositoriesOnRead` is unchanged.
- t002: `LinkPlatformBase` and `linkNativeBase` (`lego/operator/internal/controller/native_base_link.go`), called in `buildFromSource` once a native build Job is created and not shed, bounded by 10 s, logging and going on after any failure. Tests: `TestLinkPlatformBaseLinksTheBaseLayersIntoTheAppRepository` (the layers only, not the base's config), `…WithoutAPlatformCopyLinksNothing`, `…StopsAtARefusedMountAndClosesItsSession`, `…RefusesThePlatformRepositoryAsATarget`, `TestLinkNativeBaseLinksThePlatformCopyIntoTheAppsRepository` (the builder's credential, the App's own repository, nothing for a Dockerfile build or without the push Secret).
- t003: `TestNativePushSendsOnlyItsOwnLayersOnceThePlatformBaseIsLinked` (`lego/operator/internal/build/nativepush_zot_test.go`, `BEX_TEST_ZOT=1`, now set in `operator-test.yml`'s `checks` job). It runs the pinned Zot with the config and htpasswd `EnsureCredsFor` writes, seeds the platform copy from an anonymous upstream with `SeedPlatformBase`, links, and runs `nativePushNarration` in the pinned skopeo with the Job's own `skopeoCopyArgs` as each App. From Zot's `PUT` log: `web-a` and `web-b`'s first pushes upload only their own layers and config; the layer both images carry, which only `web-a`'s repository held, is uploaded by `web-b` (never linked); `web-c`, with no copy of its pin, uploads the base itself and its push succeeds; and `web-b`'s credential gets `403` on the platform copy. With the mount removed from `LinkPlatformBase`, the test fails (both pushes upload the base).
- t004: below.
- t005: [ADR060 D4](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d4--registry-hardening-for-the-build-path) and [ADR022 § Registry access control](../../../../docs/ADR022-tenant-isolation.md#registry-access-control-w7m8) amended.

**t004: what a first push still sends.** Two apps per runtime, each built in a fresh BuildKit (the pinned `moby/buildkit:v0.30.0`, `--cpus 2`, `--opt platform=linux/amd64`, exported as the build exports, `compression=zstd`), from the native final stage's own lines: the base, the `COPY --link` of the primary's `os-release`, the source guard's `RUN`, the `COPY --link` of `/usr/local/`, `ldconfig`, Python's `bex-native-python-tools`, and an app file.

| layers | Python 3.14 (`python:3.14-bookworm`) | Node 26 (`node:26-bookworm`) | the same in both apps |
| --- | --- | --- | --- |
| the common base (20, gzip) | 799 MB | 799 MB | yes: linked by t002 |
| `COPY --link` os-release | 0.003 MB | 0.003 MB | no |
| source guard `RUN` | 0.001 MB | 0.001 MB | no |
| `COPY --link /usr/local/` (the runtime) | 27.8 MB | 50.7 MB | no |
| `ldconfig` | 0.02 MB | 0.02 MB | no |
| `bex-native-python-tools` | 5.2 MB | — | no |
| the app's own layers | the app's | the app's | no |

No layer BuildKit makes is the same in two builds, so after t002 a first push sends exactly what a `--clear-cache` push sends. Why: the uncompressed tars of the two runtime layers differ in one header of 1,835, the mtime of the `usr` directory BuildKit creates for the copy, which is the build's time (likewise `opt` for the os-release copy), and a `RUN` layer's files carry its time. The compression is not the cause. So no further layer is linked, and t003's test covers the base only. Making them reproducible would mean rewriting timestamps in every image (`SOURCE_DATE_EPOCH` with the exporter's `rewrite-timestamp`), which changes what every tenant's files say and is not done here.

**Point 3 of the definition of done, decided:** it stands for both runtimes. Node's production `--clear-cache` push (20.7 s against 13.8 s cached, w8-routine/478) is what its first push now sends, within 10 s. Python's extra 22 s on its first push over Node's is not in the runtime layers, which are smaller than Node's. It is in the layers its own build made (its Poetry venv, the project's `.venv` and the tools, w8-routine/m984 t001), which a cached deploy reuses and a first push sends, or in the one sample's noise. t008 therefore adds a `--clear-cache` deploy on the Python service: if the first deploy misses 10 s of the second but is within 10 s of the clear-cache one, the rest is Python's own build layers, and t008 adds a task to this milestone for them instead of closing on it.

## Parked (2026-12-21)

t001–t007 shipped in `de5a1eb221`. t008 is a walk on production, so it needs production to run that commit.

- **Gate:** pin must carry `de5a1eb221`.
- **Next, once it does:** t008 as written. As the QA user in `bex-canary`, create the disposable free Python and Node services, give each a first and a second deploy and the Python one a `--clear-cache` deploy, read each `Uploaded in`, delete both by id and confirm `404`.

## Unblocked (2026-12-22)

- **Affected:** t008. **Source:** verified evidence, the gate's own form. The newest `chore(deploy): pin platform images to 882ad4b76eee` (`3e3347e944`, 2026-12-22 04:52 UTC) carries `de5a1eb221` (`git merge-base --is-ancestor de5a1eb221 882ad4b76eee`).
- **Next:** t008 as written. As the QA user in `bex-canary`, create the disposable free Python and Node services, give each a first and a second deploy and the Python one a `--clear-cache` deploy, read each `Uploaded in`, delete both by id and confirm `404`.

## Production walk (2026-12-22, pin `882ad4b76eee`): the first push still sends the base

t008's walk, 05:47–06:02 UTC, as the QA user in `bex-canary` with `bex` built at `c711f5ed9c`. Production rolled onto `882ad4b76eee` at 04:58–05:01 UTC (deploy run 50964335546), so the operator had run the seeder for about 50 minutes before the first deploy.

| service | deploy | `Uploaded in` |
| --- | --- | --- |
| Python, `qa-20261222-m985-py` | first, `dep-dcl0tni7i63s73c2edig` | **78.2s**. Compression took 8.6s |
| Python | second, cached, `dep-dcl0vgne2svs73fm0gj0` | 16.5s. Compression took 0.2s |
| Python | third, `--clear-cache`, `dep-dcl10aq7i63s73c2edog` | 26.2s. Compression took 6.2s |
| Node, `qa-20261222-m985-node` | first, `dep-dcl11i27i63s73c2eds0` | **87.5s**. Compression took 8.6s |
| Node | second, cached, `dep-dcl13ai7i63s73c2ee00` | 18.1s. Compression took 3.9s |

- **Definition of done point 3 does not hold.** Each first deploy is 62 s (Python) and 69 s (Node) behind its second, as on pin `c7652b19a3c4` (90.1 s and 67.6 s, w8-routine/478). Python's first deploy is also 52 s behind its `--clear-cache` deploy, which rebuilt every layer the build makes. So the gap is not Python's own build layers: the base still goes up on a first push, and the milestone's own mechanism did not take effect on production.
- **Fixtures,** both deleted by id, `GET /v1/services/<id>` `404` at 06:02 UTC (a read-only control, `hello-go`, answered `200`): `qa-20261222-m985-py` (`srv-dcl0tni7i63s73c2edi0`, disposable), free, 15 minutes; `qa-20261222-m985-node` (`srv-dcl11i27i63s73c2edrg`, disposable), free, 6 minutes. List-price total: $0.
- **The code works against the real base off the cluster.** A local probe (a throwaway test beside t003's, not committed) ran the pinned Zot under `EnsureCredsFor`'s config, then `SeedPlatformBase` for the pinned `nativeCommonBase` from `ghcr.io` with production's own clients (`NewExternalRegistryClient`, `boundedhttp.Shared`): seeded in 27 s directly and in 41 s through a local `image-pull-proxy`, an OCI manifest of 20 gzip layers (the largest 387 MB). `LinkPlatformBase`, with the link's 10 s budget, linked all 20 layers into an App's repository in 0.2 s, and that App's own credential then read all 20 with `HEAD`. So the seed, the link and the App's `HEAD` all work outside the cluster. What fails on production is not visible from a tenant's side.
- **Not readable here:** the operator's log and Zot. This checkout's `.env` has no `HCLOUD_TOKEN`, so `bash scripts/ops/fetch-app-kubeconfig.sh` stops on `HCLOUD_TOKEN is required` (as for w8-routine/m781 and w8-routine/m984). The seeder logs `the platform's copy of the native base is not seeded` on an error, and the link logs `native base not linked` or `native base not linked whole`.
- **Candidates for t009, all unverified:** (a) the seed's commit of a large blob to production Zot. `streamingHTTPClient` raises only the client's total timeout, and the shared transport keeps its 3 s `ResponseHeaderTimeout` (`lego/operator/internal/httpclient/httpclient.go`, `newDirectTransport`). Zot verifies a committed blob's digest before it answers the `PUT`, and on its Hetzner volume that may take longer than 3 s for the 387 MB layer. (b) The seed's `ghcr.io` read through `bex-image-pull-proxy` and the egress gateway. (c) The link failing or running out of its 10 s on production, for example while Zot reloads a new App's credentials. (d) The base layers in production's exported image differing from the platform copy's.

## Parked again (2026-12-22)

- **Gate:** the user: production cluster access from this host, as for w8-routine/m781 and w8-routine/m984, meaning a `HCLOUD_TOKEN` the Hetzner API accepts in this checkout's `.env` (`/unblock w8-routine`). Production already carries `de5a1eb221` (pin `882ad4b76eee`).
- **Next, with access:** t009. Read the operator's seed and link lines, read `bex_native-base` in Zot, and compare a new App's pushed layers with the platform copy's. Fix the cause with a regression test that fails without the fix, ship it, and once a pin carries the fix, walk t008 again.

## Unblock record (2026-12-22): t009's cause found and fixed in w37/m1139

- **Affected:** w8-routine/m985/t009 (superseded) and w8-routine/m985/t008 (next). **Source:** verified evidence from w37/m1139, filed by `/pmx` from `/recap-fix-by-the-way` of `/loopx w37` (item 1). It is not a user decision, and no credential was needed.
- **The cause.** w37/m1139's production read on 2026-12-22 ([its README](../../../w37/done/m1139/README.md), "Why w8-routine/m985's link never worked") found both of w37/m1138's new sites logging `native base not linked whole; the push uploads the rest`, `linked: 5`, `net/http: timeout awaiting response headers`. Each new App's ACL is a write to Zot's `config.json`, and each such write restarts Zot's GC, dedupe and scrub over the whole store. For minutes afterwards those tasks hold the store's lock for up to seconds, and with `dedupe: true` every blob `HEAD` and mount waits for it. A new App's link runs inside that window. Its mounts took 0.9–1.2 s each and the sixth took 4.4 s, past the shared transport's 3 s `ResponseHeaderTimeout`, and `LinkPlatformBase` stopped at its first error. That is candidates (a) and (c) of § Production walk together: the 3 s bound, met on the link's mounts.
- **The fix,** in `9f17c9ab37` (on `main`): `LinkPlatformBase` lets each mount wait 30 s and goes on past a failed one, and the link runs beside the reconcile, bounded by 2 minutes (`lego/operator/internal/controller/native_base_link.go`, `lego/operator/internal/registry/`). Its test pins the link's patience against the revert (`native_base_link_test.go`). App credentials are also hashed at `bcrypt.MinCost` now, which shortens each request Zot authenticates during the same window.
- **t009's acceptance, checked:** the failing step is named with production evidence (above, with no credentials); the fix shipped with a regression test that fails reverted; and the gate below is in the checkable form t009 asked for.
- **Production access is not the gate.** During `/loopx w37` on 2026-12-21 and 2026-12-22, workers fetched a production kubeconfig with `bash scripts/ops/fetch-app-kubeconfig.sh` from this host (w37/m990, w37/m1133, w37/m1136, w37/m1138), so the earlier `HCLOUD_TOKEN is required` stop no longer holds. If it recurs, put `~/.local/toolchains/bin` on `PATH` first: the script needs `kubectl` ([w37/040](../../../w37/done/040.md)).
- **Remaining gate:** pin must carry `9f17c9ab37`. It clears by itself, with no person needed.
- **Next, once it does:** t008 as written. As the QA user in `bex-canary`, create the disposable free Python and Node services, give each a first and a second deploy and the Python one a `--clear-cache` deploy, read each `Uploaded in`, delete both by id and confirm `404`. If a first deploy is still more than 10 s behind its second, read the operator's `native base not linked` lines for that App before parking again.

## Unblocked (2026-12-23)

- **Affected:** t008. **Source:** verified evidence, the gate's own form. The newest `chore(deploy): pin platform images to c021b2d71208` (`f367d6a6a3`, 2026-12-23 21:44 UTC) carries `9f17c9ab37` (`git merge-base --is-ancestor 9f17c9ab37 c021b2d71208`). Production rolled onto it at 21:47–21:50 UTC (deploy run 51441029913, step "roll bex onto the freshly-pushed image").
- **Next:** t008 as written. As the QA user in `bex-canary`, create the disposable free Python and Node services, give each a first and a second deploy and the Python one a `--clear-cache` deploy, read each `Uploaded in`, delete both by id and confirm `404`. If a first deploy is still more than 10 s behind its second, read the operator's `native base not linked` lines for that App before parking again.

## Production walk (2026-12-23, pin `c021b2d71208`): the first push links the base

t008's walk, 22:58–23:10 UTC, as the QA user in `bex-canary` with `bex` built at `e9dc45caf2`, about 70 minutes after production rolled onto `c021b2d71208`.

| service | deploy | `Uploaded in` |
| --- | --- | --- |
| Python, `qa-20261223-m985-py` | first, `dep-dcm54aest30c739qn2b0` | **17.3s**. Compression took 8.1s |
| Python | second, cached, `dep-dcm55gust30c739qn2rg` | 9.4s. Compression took 0.2s |
| Python | third, `--clear-cache`, `dep-dcm568p9qj3c73bdpc90` | 16.0s. Compression took 7.3s |
| Node, `qa-20261223-m985-node` | first, `dep-dcm57d6st30c739qn3lg` | **15.3s**. Compression took 8.2s |
| Node | second, cached, `dep-dcm58kest30c739qn3ng` | 9.3s. Compression took 0.1s |

- **Definition of done point 3 holds.** Each first deploy is within 10 s of its second: 7.9 s (Python) and 6.0 s (Node), against 62 s and 69 s on pin `882ad4b76eee` (§ Production walk, 2026-12-22). Python's first deploy is within 1.3 s of its `--clear-cache` deploy, so what a first push still sends is the layers its own build makes, as t004 measured, and no task for them is added. The first deploys' uploads now sit inside Render's public 1.7–25.0 s (w8-routine/478).
- **Fixtures,** both deleted by id, `GET /v1/services/<id>` `404` at 23:10 UTC (a read-only control, `hello-go`, answered `200`): `qa-20261223-m985-py` (`srv-dcm54aest30c739qn2ag`, disposable), free, 11 minutes; `qa-20261223-m985-node` (`srv-dcm57d6st30c739qn3l0`, disposable), free, 5 minutes. List-price total: $0.
- **Not read:** the operator's link lines. The walk passed, so the gate's fallback (read `native base not linked` before parking again) did not apply, and this checkout's `.env` still has no `HCLOUD_TOKEN` for `scripts/ops/fetch-app-kubeconfig.sh`.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/478](../../done/478.md) on 2026-12-21 by `/loopx w8-routine`. Found in routine `cli-qa` sweep 9456 on 2026-12-21, production pin `c7652b19a3c4`, in `bex-canary`. That note has the repro, the deploys' `Uploaded in` table, and 33 public Render logs (1.7–25.0 s).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). A new user's first deploy is the first impression, and [ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) owns build-worker performance.
- **Expected outcome:** each new native service's first deploy is about 50 s faster on every runtime, with no change to its later deploys and no change to what any tenant can read.
- **Why now:** every new native service pays it once. The cause is now known and the mechanism has been checked against the pinned Zot. The note said to promote it if the push tool had to change, and it does: the push must mount before it copies.
- **Render parity task omitted:** the change has no REST, GraphQL, MCP or dashboard surface. The build log keeps its lines, `==> Uploading build...` and `Uploaded in …`, and only their seconds move. t008's walk reads that log as a tenant does.
- **Severity:** minor (latency on each new service's first build, no functional effect).
- **Related, not duplicates:** w8-routine/m984 (now [w33/m984](../../../w33/blocked/m984/README.md)) is the minute before the build command, while BuildKit loads and unpacks the same base. Its node-side copy does not change what the push sends. Dockerfile builds (`dockerfilePush`) push whatever public base their `FROM` names, so they are outside this milestone: `examples/hello-go`'s first push read 16 s.
