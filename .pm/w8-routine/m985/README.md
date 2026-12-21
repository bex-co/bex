# w8-routine · m985 — A new service's first native build uploads in seconds, as its later builds do: its push links the platform's common base instead of sending it again

**Worker:** worker8 **Goal:** a new service's first native deploy stops spending 50–70 s more on `==> Uploading build...` than its later deploys. Today its push sends the whole 799 MB common base to the service's new, empty repository, though the registry already holds those blobs for every other native service. Render's `Uploaded in` reads 2–25 s on first deploys too. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The registry keeps the pinned common base in a platform repository that every App identity can read and only the platform writes | 2h | — |
| [t002](t002.md) | A native push mounts the common base's blobs from that repository before its copy | 1h30m | t001 |
| [t003](t003.md) | Push test against the pinned Zot: a first push to an empty repository sends only the image's own layers, and another App's blobs stay out of reach | 1h30m | t002 |
| [t004](t004.md) | The runtime layers: measure what a first push still sends after t002, and share the runtime's layer the same way when it is the same in every service | 1h30m | t002 |
| [t005](t005.md) | Amend ADR060 D4 and ADR022 § Registry access control for the platform repository and the mount | 30m | t003, t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout: production walk with the bex CLI | 45m | t007 |

Total: **8 tasks, about 8h50m**.

## Definition of done

1. A push test (t003) runs the native push phase's script, with the pinned skopeo, against the pinned Zot under the operator's own configuration: htpasswd, the per-App ACL and `hydrateBlobOnRead` off. The platform repository holds the base. A push to an empty App repository sends only the image's own layers and its config, counted as `PUT` uploads in Zot's log. A blob that only another App's repository holds is still uploaded, never linked. The test fails with t002 reverted.
2. A push still succeeds, and the build goes live, when the platform repository is missing or holds another base, and when a mount is refused. The mount only saves time.
3. On production, in `bex-canary` with the bex CLI and the QA user, check a disposable free native service from `render-examples/flask-hello-world` (Python) and one from `examples/hello-node` (Node). On each, the first deploy's `Uploaded in` is within 10 s of its second deploy's. The services are then deleted, and `GET /v1/services/<id>` answers `404`.
4. ADR060 D4 and ADR022 § Registry access control say what the platform repository holds, who writes it, and why an App's mount cannot link another workspace's blob. [ADR107](../../../docs/ADR107-security-review-round24.md) S-4's pin of `hydrateBlobOnRead` off still holds, and so does `TestZotNeverHydratesBlobsAcrossRepositoriesOnRead`.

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

## Source + Goal linkage

- **Source:** promoted from [w8-routine/478](../done/478.md) on 2026-12-21 by `/loopx w8-routine`. Found in routine `cli-qa` sweep 9456 on 2026-12-21, production pin `c7652b19a3c4`, in `bex-canary`. That note has the repro, the deploys' `Uploaded in` table, and 33 public Render logs (1.7–25.0 s).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). A new user's first deploy is the first impression, and [ADR060](../../../docs/ADR060-build-worker-reliability-and-performance.md) owns build-worker performance.
- **Expected outcome:** each new native service's first deploy is about 50 s faster on every runtime, with no change to its later deploys and no change to what any tenant can read.
- **Why now:** every new native service pays it once. The cause is now known and the mechanism has been checked against the pinned Zot. The note said to promote it if the push tool had to change, and it does: the push must mount before it copies.
- **Render parity task omitted:** the change has no REST, GraphQL, MCP or dashboard surface. The build log keeps its lines, `==> Uploading build...` and `Uploaded in …`, and only their seconds move. t008's walk reads that log as a tenant does.
- **Severity:** minor (latency on each new service's first build, no functional effect).
- **Related, not duplicates:** [w8-routine/m984](../blocked/m984/README.md) is the minute before the build command, while BuildKit loads and unpacks the same base. Its node-side copy does not change what the push sends. Dockerfile builds (`dockerfilePush`) push whatever public base their `FROM` names, so they are outside this milestone: `examples/hello-go`'s first push read 16 s.
