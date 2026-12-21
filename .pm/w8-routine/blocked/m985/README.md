# w8-routine · m985 — A new service's first native build uploads in seconds, as its later builds do: its push links the platform's common base instead of sending it again

**Worker:** worker8 **Goal:** a new service's first native deploy stops spending 50–70 s more on `==> Uploading build...` than its later deploys. Today its push sends the whole 799 MB common base to the service's new, empty repository, though the registry already holds those blobs for every other native service. Render's `Uploaded in` reads 2–25 s on first deploys too. **Status:** blocked (t001–t007 shipped in `de5a1eb221`; t008, the production walk, waits for a production pin that carries it)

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
| [t008](t008.md) | Closeout: production walk with the bex CLI | 45m | t007 |

Total: **8 tasks, about 8h50m**.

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

## Source + Goal linkage

- **Source:** promoted from [w8-routine/478](../../done/478.md) on 2026-12-21 by `/loopx w8-routine`. Found in routine `cli-qa` sweep 9456 on 2026-12-21, production pin `c7652b19a3c4`, in `bex-canary`. That note has the repro, the deploys' `Uploaded in` table, and 33 public Render logs (1.7–25.0 s).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). A new user's first deploy is the first impression, and [ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) owns build-worker performance.
- **Expected outcome:** each new native service's first deploy is about 50 s faster on every runtime, with no change to its later deploys and no change to what any tenant can read.
- **Why now:** every new native service pays it once. The cause is now known and the mechanism has been checked against the pinned Zot. The note said to promote it if the push tool had to change, and it does: the push must mount before it copies.
- **Render parity task omitted:** the change has no REST, GraphQL, MCP or dashboard surface. The build log keeps its lines, `==> Uploading build...` and `Uploaded in …`, and only their seconds move. t008's walk reads that log as a tenant does.
- **Severity:** minor (latency on each new service's first build, no functional effect).
- **Related, not duplicates:** [w8-routine/m984](../m984/README.md) is the minute before the build command, while BuildKit loads and unpacks the same base. Its node-side copy does not change what the push sends. Dockerfile builds (`dockerfilePush`) push whatever public base their `FROM` names, so they are outside this milestone: `examples/hello-go`'s first push read 16 s.
