# ADR130 — Registry storage: every repository has an owner that deletes it, and the volume's size is forecast

**Status:** Accepted, 2026-12-15 (w9-routine/m1170 t005). It carries out D1–D3 in report mode with w9-routine/m1170. [w9-routine/m1171](../.pm/w9-routine/blocked/m1171/README.md) turns the sweep's deletion on and carries out D4 and D5.

**Related decisions:** [ADR060](ADR060-build-worker-reliability-and-performance.md) D4 owns the build path's registry: retention by plan, GC, and the volume. [ADR104](ADR104-sandbox-render-parity.md) D11 requires that sandbox images be deleted. [ADR023 § Sandbox snapshot storage](ADR023-usage-metering.md#sandbox-snapshot-storage-w22m313-adr104-d8) meters a suspended sandbox's image and holds the reaper, the workspace purge and the deleted-workspace sweep (w22/017). [ADR047](ADR047-cloud-coding-agent-sessions.md) D6 and D12 price an agent session and keep a stopped turn's disk. [ADR022](ADR022-tenant-isolation.md) owns the registry's ACLs and credentials.

## Context

One Zot instance on one volume holds every image bex writes: App builds, their build caches, the platform builder, and everything under `snapshots/` that sandboxes write. A full volume makes every build and deploy push fail with a 500, in every workspace. That is ADR060 D4's own history: a runaway rebuild loop filled the 10 GiB volume (2026-07-12), and large builds filled the 40 GiB one.

Each owner of registry content was designed on its own, and each assumed another covered what it did not:

- Zot's GC could leak blobs over missing repository metadata (w7/m158), and the `live-` retention rule could never match (w8-routine/m156).
- A deleted workspace left its sandbox images behind: the workspace's rows cascaded away, so nothing named them (w22/017, which added the workspace purge and the orphan sweep).
- w22/005 left an agent session's retained image unmetered, on the grounds that Zot retention and the per-workspace cap bound it. Neither does. Each image is its own one-tag repository, so a keep-five-tags rule never removes it. The cap reads only open storage objects, and agent sessions have none.
- A Render sandbox suspended and resumed or ended within one storage-meter poll left its image for good (w9-routine/m1170 t003). The meter opened the object that queues the image for the reaper only when a poll saw the sandbox suspended.

**Measured on production on 2026-12-14** (read-only; w9-routine/m1170 README):

- 72.7 of 98.3 GiB used (73.9%), against 41.2 GiB on 2026-11-18.
- Reachable content, deduplicated, was 69.8 GiB, so GC was reclaiming what nothing referenced. The space was held by content that something still referenced: 32.0 GiB in app builds kept 30, 22.6 GiB under `snapshots/`, 5.6 GiB in app builds kept 5, 4.5 GiB of build cache, 1.7 GiB in app builds kept 15, and 3.5 GiB of other content.
- 33 `snapshots/<ws>-sandbox/<id>-sandbox` repositories, about 21 GiB deduplicated, had no owner.

The volume would have reached `ZotRegistryAlmostFull` (85%) around 2026-12-23. w9-routine/m1170 t001 deleted 26 of those repositories on 2026-12-15 (31 tags, 22.1 GiB deduplicated in their own blobs). t002 grew the volume to 200 GiB.

Retention is not the lever. Render keeps 5, 15 or 30 builds by plan for rollbacks ([render.com/docs/rollbacks](https://render.com/docs/rollbacks), ADR060 D4), and bex keeps the same. What can go is what nobody owns, and what has to be planned is the room for what is owned.

## Decisions

### D1 — Every repository shape has one owner, and that owner's path deletes it

Every repository in Zot has one of the shapes in this table. Production's catalog of 2026-12-15 holds these shapes and no others (66 repositories visible to the build-plane credential, plus the emptied repositories under `snapshots/` that Zot still lists).

| Shape | Owner | What deletes it, and when |
| --- | --- | --- |
| `<ws>/<ws>-<app>` | The App, or a Build Source carrier ([ADR097](ADR097-build-sources.md)), which is a build-only App | Zot retention keeps the plan's count of `live-` tags plus the serving one (w41/m5), and five others (ADR060 D4). The App's teardown deletes every manifest (`deleteRegistryRepo`), and GC removes the repository. |
| `<ws>/<ws>-<app>_cache` | The App's build cache (ADR060 D3): one tag, replaced by each build | The App's teardown, beside the image. |
| `<ws>/<ws>-<app>-cache` | **None**: the cache's name before w5/m135. The teardown leaves it alone, because an App named `<name>-cache` may own it as its image repository. 3 repositories on 2026-12-15. | Nothing. Reported as unowned, never deleted by a sweep (D2). |
| `snapshots/<ws>-sandbox/<id>-sandbox` | A sandbox that can still resume: listed by OpenSandbox, or under an open storage object. An agent session that names the sandbox. A storage object queued for the reaper. | The meter's reaper (`Meter.reapImages`), by tag, when the sandbox is gone (ADR023). From w9-routine/m1170 t004, also for a sandbox no poll saw suspended. The workspace purge, and the sweep (D2) for a deleted workspace. |
| `snapshots/<ws>-sandbox/<id>-sandbox` tag `snap-<32 hex>` | A snapshot capture in flight | `DeleteCommitTag`, once the snapshot's own copy exists or the capture failed. |
| `snapshots/<ws>-sandbox/snapshots/<snp>` | The `sandbox_snapshots` row, until its image is reaped | `DeleteSnapshotImage` when the snapshot is deleted or expires (w32/m285). |
| `snapshots/<ws>-sandbox/images/<id>` | A `sandbox_builds` row not deleted (an imported image, w2/m358). An `agent_repo_environment_builds` row whose image is not deleted (ADR111 D8), the day a retired one waits for its purge included (D2). An `agent_session_retained_images` row not released (ADR047 D12). | `DeleteImportedImage` when the group, the build or the retention ends. |
| `bex-cnb-builder` | The platform: kpack's ClusterBuilder (`deploy/gitops/charts/kpack/platform.yaml`) | Zot retention (the `**` catch-all). |
| `opensandbox-server`, `platform/bex-operator` | **None in this repository**: early manual pushes. Platform images come from GHCR. | Nothing. Reported, never deleted by a sweep. A person removes them. |

A new writer adds its row to this table, with what deletes its content, before it ships.

### D2 — The owner's path deletes first; the sweep is the backstop

`OrphanSweeper` (`lego/backend/internal/sandbox/orphan_sweep.go`) already deletes what a deleted workspace left (w22/017). It also attributes every repository under `snapshots/` of a workspace that exists, by the D1 owners above, each round:

- A repository is **unowned** when no owner claims it and its newest image's `created` time is more than 24 hours old: a sandbox being suspended right now has an image before it has a row. One within the grace is **unowned_grace**. An image with no readable `created` time counts as within the grace.
- **An image waiting for its purge is not unowned** (2026-12-28). The sweep had reported about 70 GiB of retired environment build images, every one due for deletion within the day. A re-based image carries its base image's creation time, so the 24-hour grace above did not cover them. A retired image is now its purge's until the registry has let it go. After five tries that did not delete it, it is nobody's and is reported, so a purge that stops working is still seen.
- Only a `<id>-sandbox` repository is ever deleted by the sweep. Snapshot and image repositories are attributed and reported, since their owners delete them by row.
- The sweep deletes by tag, only the tags bex writes, with the reaper's credential, and never by digest.
- A failed catalog, OpenSandbox or database read ends the attribution with nothing reported and nothing deleted. With the lookup down, everything would look unowned.
- A shape outside `snapshots/<ws>-sandbox/` is not the sweep's to delete. App and cache repositories stay under Zot retention and their Apps' teardown.
- `BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES` is `report` (the default) or `delete`. In report mode the sweep logs counts and exports D3's series, and deletes nothing in a workspace that exists. Deletion is switched on after a clean week of reports ([w9-routine/m1171](../.pm/w9-routine/blocked/m1171/README.md) t001). The week restarted on 2026-12-28, on the false positive below.

### D3 — Every byte under `snapshots/` is attributed

`bex_sandbox_registry_bytes{kind, owner_state}`:

- `kind` is `rootfs`, `snapshot` or `image`.
- `owner_state` is `owned`, `unowned_grace` or `unowned`.
- Each repository's bytes are its tags' manifests' `config.size + Σ layers[].size`, deduplicated by digest within the repository, the byte source of ADR023. The same blob in two repositories counts in each, so the series sums to more than the volume holds.
- No repository, workspace or sandbox goes into a label (ADR060 D4's rule for registry names).

`SandboxRegistryUnownedBytes` warns when `unowned` bytes stay over 1 GiB for 24 hours. A leak like the one of 2026-12-06, 25 GiB in two days, then shows within a sweep round instead of when the volume alert fires.

### D4 — The volume's size is forecast, not grown when an alert fires

This replaces ADR060 D4's "growing the PVC before it fills again is an operational duty":

- The volume's size, and the reason for it, live in `deploy/gitops/base/zot.yaml`. On 2026-12-15 it is 200 GiB. The app repositories that have not yet reached their plan's count of builds reach about 150 GiB when they do (an upper bound, since later builds share base layers). On top of that come sandbox content and in-flight layers.
- The forecast is each App repository's plan count times its bytes per build, plus what the other repositories hold. Alerts fire on the forecast against capacity and on days to full ([w9-routine/m1171](../.pm/w9-routine/blocked/m1171/README.md) t002).
- **The method** (`lego/operator/internal/registry/forecast.go`). Every hour the operator reads the catalog through the builder credential, then each repository's tags and manifests, at most 5,000 repositories and 20,000 reads a round. Each repository is one kind:
  - `app_builds`: an App's image repository. Its builds are the distinct images its tags name; cosign's signature tags are left out. Its forecast is `shared + count × unique / builds`. `unique` is the bytes of the blobs only one of its builds uses, and `shared` is the rest. `count` is what retention keeps: the App's `app.bex.co/kept-builds` plus the serving build (w41/m5, w41/020), else the catch-all's 10 live builds, or the 5 pushed ones for a Build Source. Below its count the repository grows by its mean new bytes per build, at its count it stays, and above it retention trims it. Later builds share more base layers than this assumes, so it is an upper bound.
  - `build_cache` (`<repo>_cache`), `sandbox` (under `snapshots/`) and `other` (the rest): each at what it holds now. Sandbox content has no count to grow to: the sweep (D2) bounds a leak, and `ZotRegistryFullSoon` sees a burst.
  - A blob's bytes are its manifest's `config.size` and `layers[].size` (D3's source). A blob that several repositories hold is split evenly between them, so the kinds sum to what Zot stores once.
- **Series:**
  - `bex_registry_forecast_bytes{kind}`, with no repository in a label;
  - `bex_registry_capacity_bytes`, the volume claim's capacity;
  - `bex_registry_forecast_success_timestamp_seconds`. A round that fails leaves the last values in place.
  - `bex:zot_registry_days_to_full` is the days left at the last three days' rate, capped at 3650 when the volume is not growing.
- **Alerts:**
  - `ZotRegistryForecastOverCapacity` (warning) fires when the forecast stays over 85% of capacity for 6 hours.
  - `ZotRegistryFullSoon` (warning) fires when the last three days' trend fills the volume within 14 days, for an hour.
  - `ZotRegistryForecastStale` (warning) fires when no round has finished for three hours. A forecast that stops leaves `ZotRegistryForecastOverCapacity` silent, as it did on production until 2026-12-22, when every round failed for its credential.
- `ZotRegistryFillingUp` (70%) and `ZotRegistryAlmostFull` (85%) stay as the last line, not the plan.

### D5 — A firing registry warning reaches the board

`ZotRegistryFillingUp` should have been firing from about 2026-12-07, and no board item owned it. A warning that fires for a day becomes a board item ([w9-routine/m1171](../.pm/w9-routine/blocked/m1171/README.md) t003).

### D6 — The volume is encrypted at rest

Render promises "minimum AES-256 encryption at rest for database systems and OCI images" ([hipaa-best-practices](https://render.com/docs/hipaa-best-practices)). Hetzner does not encrypt a volume, so Zot's claim names `hcloud-volumes-luks` (`deploy/gitops/base/zot.yaml`), the LUKS class of [ADR082](ADR082-persistent-disks.md) D3: AES-256 in XTS mode.

- **The passphrase** is Secret `bex-registry/zot-pvc-zot-0-luks`, 32 random bytes that `scripts/ops/registry-volume-secret.sh` mints once, in the deploy, before Zot first starts. Nothing rewrites it, since a new one would lock every image away. Without it Zot waits in `ContainerCreating`; it never falls back to a plain volume.
- **It lives only in etcd,** as every volume's passphrase does, so it comes back with an etcd restore ([control-plane-restore](runbooks/control-plane-restore.md)). A cluster built anew mints a new one for a new, empty volume.
- **A volume made before this** cannot be encrypted in place. It moves by [registry-volume-encryption](runbooks/registry-volume-encryption.md): a copy while Zot serves, then a short pause. Production's moved on 2026-12-29 with Zot down for 31 seconds. The StatefulSet's claim template is immutable, so the runbook also recreates the StatefulSet; until it has, Argo CD shows Zot out of sync.
- **The mock cluster** has no hcloud driver, so it drops the class and Zot takes `local-path`.
- `scripts/gitops-checks/datastore-luks-class-contract.sh` holds the class, the claim's name and the Secret's name together.

### Not decided here

- Whether an agent session's retained image is billed: [w22/005](../.pm/w22/done/005.md) stands (absorbed). This ADR decides only who deletes it.
- A separate volume for `snapshots/` ([w9-routine/m1171](../.pm/w9-routine/blocked/m1171/README.md) t004).

## Consequences

- A leak of the w9-routine/m1170 kind is named by the sweep's report within a round, by count and bytes, and alerts within a day, before it reaches the volume alerts.
- Deleting by tag leaves blobs to Zot's GC. Space comes back within `gcInterval` plus `gcDelay` (3 h + 3 h) of a delete, not at once.
- The sweep holds only the `snapshots/**` credential, so it attributes nothing outside `snapshots/`. The App and cache shapes are attributed by the forecast (D4), which reads App labels, not the catalog.
