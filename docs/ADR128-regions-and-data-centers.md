# ADR128 — Regions and data centers: a Render region is compatibility metadata; every resource runs in bex's one data center, Falkenstein, Germany

**Status:** Accepted, 2026-12-11 (w10/m1020). User decision of 2026-12-10/11, quoted in [§ The user's decision](#the-users-decision). It amends [ADR049](ADR049-render-yaml-parity.md) D7's readback default and supersedes [ADR043](ADR043-tenant-namespace-isolation.md) D11 (the private network per region); [ADR018](ADR018-render-parity.md) records each departure from Render it makes.

**Related decisions:** [ADR049](ADR049-render-yaml-parity.md) D7 (one region policy on every create surface; what a resource reads back). [ADR043](ADR043-tenant-namespace-isolation.md) (the tenant namespace and its private-network policies). [ADR010](ADR010-observability.md) § Project views (the log and metric scopes). [ADR097](ADR097-build-sources.md) (Build Sources). [ADR008 § Render parity first](ADR008-vision.md#render-parity-first).

## Context

Render has five regions (`oregon`, `ohio`, `virginia`, `frankfurt`, `singapore`). A resource is created in one, reads it back, and cannot move. A region is a place on Render, and it is also a boundary: "Each region provides a separate private network … services in different regions can't communicate directly over a private network" ([render.com/docs/regions](https://render.com/docs/regions)). Render's pinned OpenAPI spec defaults `region` to `oregon`, and its Blueprint spec says "If omitted, the default value is `oregon`".

bex runs every resource in one place: Hetzner's `fsn1` location in Falkenstein, Germany. `BEX_REGION` is `fsn1` for the operator and bex-api (`lego/operator/config/manager/manager.yaml`, `lego/operator/config/api/deployment.yaml`), and every Cluster API machine pool has `failureDomain: fsn1` (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`). bex still accepts every Render region on every surface, so Blueprints, the Render CLI and Render's Terraform provider work unchanged ([ADR049](ADR049-render-yaml-parity.md) D7, user decision D1 of [w8-routine/152](../.pm/w8-routine/done/152.md)), and since [w9-routine/105](../.pm/w9-routine/done/105.md) each resource reads back the region it was created with.

Until this ADR, that region also split things a customer meets, although every resource ran in the same data center:

- the private network: an `oregon` service could not reach a `frankfurt` Key Value ([w4/m712](../.pm/w4/done/m712/README.md), ADR043 D11);
- project and environment logs and metrics: a scope whose resources named two regions was refused with Render's `multiple_regions` (w8-routine/426, 427, 428);
- Build Sources: a service and a git Build Source that named different regions were refused with `build_source_region_mismatch`.

And the readback did not say where a resource is. A resource created without a region read back Render's default, `oregon`, and the dashboard showed "Oregon, USA" for a database in Germany.

## The user's decision

The user's decision, 2026-12-10/11, in the `/pm-brainstorm one aspect of render parity for w10` discussion: bex shows plainly that it has one data center, in Germany; a region set by a Blueprint, the API, the CLI or Terraform stays accepted for Render compatibility and maps to that data center; room is kept for more data centers. The user's words: "我们应该 UI 上显示告诉清楚是德国的机房，但是兼容 blueprint 之类的设置 map 到德国" ("the UI should say clearly that it is a German data center, but keep compatibility so settings such as a Blueprint's map to Germany"), then "好的，朝这个方向简化和变得明晰、减少 confusion" ("OK, simplify in this direction, make it clear, reduce confusion").

The mechanics below (one private network per environment, no `multiple_regions` or `build_source_region_mismatch` refusal, an omitted region reading back `frankfurt` for new resources) are the agent's proposal in that discussion, which the user approved with that second message. They are the user's sign-off for each divergence from Render this ADR records in ADR018.

## Decision

### D1 — Two concepts: a region and a data center

- A **region** is one of Render's five names. bex accepts it wherever Render does, records it on the resource (`app.bex.co/region`), and reads it back on every surface (REST, GraphQL, MCP, Blueprint export). It is compatibility metadata only: it places nothing and partitions nothing.
- A **data center** is where a resource runs. It is a row of the catalog below. Every service (Build Source carriers included), Postgres and Key Value records the one it was created in (`app.bex.co/data-center`), mapped from its region at creation. It never changes after creation.

Both live in one definition that bex-api and the operator read: `lego/types/datacenters` (the catalog, Render's region enum, the map, and what a resource that records no region reads back). `bex-kv-sni-proxy` keeps literal copies of the enum and the fallback, so no edit of `lego/types` rolls it ([ADR021](ADR021-keyvalue-management.md) § 10). bex-api records and reads them through `resourcemeta.StampRegion`, `ResourceRegion` and `ResourceDataCenter`.

### D2 — The data center catalog

| id     | name                 | city        | country | provider | status |
| ------ | -------------------- | ----------- | ------- | -------- | ------ |
| `fsn1` | Falkenstein, Germany | Falkenstein | Germany | Hetzner  | active |

The id is the provider's location code. GraphQL serves a resource's data center as `dataCenter { id name city country provider }` on `Service`, `Database`, `KeyValue`, `BuildSource` and `SandboxGroup`. REST and MCP shapes are Render's and do not carry it.

### D3 — The region map

| Render region | data center |
| ------------- | ----------- |
| `frankfurt`   | `fsn1`      |
| `ohio`        | `fsn1`      |
| `oregon`      | `fsn1`      |
| `singapore`   | `fsn1`      |
| `virginia`    | `fsn1`      |

A value outside Render's enum is still refused on create, as before (`resourcemeta.CheckRequestedRegion`, w8-routine/415). A surface that has no resource of its own, such as a sandbox group, reports the data center its region maps to; a region outside the map (a development cluster's `BEX_REGION`) maps to the default data center.

### D4 — The readback rule

1. A region a caller names reads back as named, on the create's answer and on every later read, as on Render.
2. A new service, Postgres or Key Value that names no region reads back `frankfurt`, the Render region `fsn1` is the public alias of (ADR049 D7). It is recorded at creation, so the readback never depends on a default again. Render's own default is `oregon`; this departs from it so the readback names the region nearest where the resource runs.
3. A resource that existed before w10/m1020 reads back exactly the region it read back before. One created without a region read back `oregon`; bex-api recorded `oregon` on it and `fsn1` as its data center at startup, until no resource without them was left and the pass was deleted (2026-12-25, w27/m1140). A resource that records no region still reads back `oregon` (`resourcemeta.LegacyRegion`), and the projector records it on each App it creates from a row (`TestProjectAppRecordsTheRegionItReadsBack`).
4. A Postgres recovery reads back its source's region. A Key Value's external host is `<region>-keyvalue.<domain>` for the region it reads back, so a new store with no region gets `frankfurt-keyvalue.kv.bex.co`, which resolves to the same edge as the other four and is on the platform certificate (checked on production 2026-12-11: Let's Encrypt, every region's name in its SANs).

### D5 — What no longer partitions

Every resource runs in one data center, so nothing a customer does is split by a region they cannot see:

- **The private network is one per environment.** bex-api writes one `allow-same-namespace` for the pods outside the workspace's isolated environments and one `isolate-<env>` per isolated environment, with no region requirement. An `oregon` service reaches a `frankfurt` Key Value over its internal address. Environment isolation and the workspace boundary are unchanged. A build's reach into its workspace follows the same scopes. Pods still carry `app.bex.co/region` as metadata; no policy selects on it. The converge applies the merged allows before it deletes the per-region `allow-same-region-<region>` and `isolate-<env>-<region>` policies, so no pair that talked loses its path in between.
- **Logs and metrics read a project or environment whole.** A scope whose resources name several regions answers all of them on REST, GraphQL and MCP; `multiple_regions` is never answered. `region` stays a filter: it keeps the resources that read back that region.
- **A service links a Build Source whatever region each names.** `build_source_region_mismatch` is never answered, on create or update, on any surface or in a Blueprint.

### D6 — When another data center is added

A second data center is a catalog row and a map entry, not a redesign:

- **Triggers.** A customer need that one data center cannot meet: latency for users far from Europe, data residency outside the EU, or capacity.
- **What exists.** Hetzner also has `ash` (Ashburn, Virginia), `hil` (Hillsboro, Oregon) and `sin` (Singapore), but they offer only shared and dedicated AMD cloud servers and no Object Storage, and a Hetzner private network cannot span network zones ([docs.hetzner.com/cloud/general/locations](https://docs.hetzner.com/cloud/general/locations), read 2026-12-10). A second data center is therefore its own cluster and its own private network.
- **First step.** `virginia` and `ohio` map to `ash`; `oregon` follows if `hil` is added; `singapore` to `sin`. Only new resources follow the map: an existing resource keeps the data center it records, because it never changes after creation.
- **Then the region partitions again.** Resources in two data centers cannot share a private network, so a cross-data-center pair is refused as Render refuses a cross-region one, and project logs and metrics may need a data center filter. That work belongs to the milestone that adds the data center.

### D7 — What the dashboard, the mobile app, the CLI and MCP say (w10/m1021)

The customer reads where a resource runs, never a Render region as a place:

- **The dashboard shows the data center where Render's shows a region:** a service's Settings → General card (every service type; Render's static-site Settings omit Region, but bex serves a static site's files from the same data center), the Postgres and Key Value info cards, the project, environment and Blueprint resource tables, the Build Source pages, and a sandbox group's settings, list and drawer. It reads GraphQL's `dataCenter` (D2, which `Sandbox` serves too) and names `fsn1` in the dashboard's language ("Falkenstein, Germany", "Falkenstein, Deutschland", …); an id it does not know shows the API's English `name`, so a new catalog row needs no dashboard release.
- **The mobile app shows it in the same words** (w42-routine/128): the page of a service, of any type, of a Postgres database and of a Key Value store has the row **Data center**. It too names `fsn1` in the language of the app and shows the API's `name` for an id it does not know, and no screen shows a resource's `region`.
- **Create pages offer no region.** The service, Postgres, Key Value and Build Source create pages state the data center from `Query.defaultDataCenter`, the one `DefaultRegion` maps to, and send no region (D4). The service create page drops Render's Build Source region-match notice and the Build Source link list Render's different-region ineligibility (D5).
- **Log and metric views have no Region picker** and send no region: a project or environment is read whole (D5).
- **The Connect menus and the admin-app dialog name no region** (w10/064). A service's Connect → Internal section and the Postgres and Key Value Internal tab say the services of the workspace communicate over the private network unless an environment blocks traffic across its boundary (D5), where Render's line says "in the same region". The Postgres admin-app dialog and Apps section name the database's environment, where Render's dialog says "the same region and environment".
- **A Blueprint plan says once where the file's regions run.** The import preview and a sync plan list each region the file names with its data center (GraphQL `regions { region dataCenter }` on the plan), and the dashboard says, for example, that `oregon` and `virginia` run in Falkenstein, Germany. The file is accepted as before.
- **The CLI's `--region` help** on `services create`, `postgres create` and `keyvalues create`, and **the MCP create tools' `region` descriptions** (`create_web_service`, `create_cron_job`, `create_postgres`, `create_key_value`), say: "Accepted for Render compatibility; bex runs every resource in its data center in Falkenstein, Germany."

[ADR018 § Services & lifecycle](ADR018/services-lifecycle.md) records each of these departures from Render's dashboard with the decision above.

## Consequences

- Blueprints, the Render CLI and Render's Terraform provider keep working unchanged: every region is accepted and read back as named.
- REST, GraphQL and MCP answer differently from Render in four places, each recorded in ADR018 with the decision above: an omitted region reads back `frankfurt`, not `oregon`; services in different regions share a private network; logs and metrics never answer `multiple_regions`; Build Sources never answer `build_source_region_mismatch`.
- The dashboard, the CLI's `--region` help, the MCP create tools' descriptions and Blueprint plans say that regions map to Falkenstein, Germany ([w10/m1021](../.pm/w10/done/m1021/README.md)).

## Appendix — public docs drafts (w10/m1021 t006)

Drafts for bex.co's public docs, which are built from the private repository `bex-co/eden-cms-v2`. Pushing them there waits for the user's permission, the same gate as w4/823. They follow D1 to D6. The drafts are the text inside the two fenced blocks; the verification notes after them are for reviewers and are not part of the public text.

### A. The "Data centers" page

```markdown
# Data centers

bex runs in one data center: Hetzner's Falkenstein location (`fsn1`) in Germany, in the European Union. Every service, Postgres database and Key Value instance you create runs there.

## Where your resources run

Your services, Postgres databases, Key Value instances and persistent disks run on servers in Falkenstein, Germany, and their data is stored on volumes in that data center. Your logs and metrics are stored there too. The dashboard shows each resource's data center: Falkenstein, Germany.

## Regions

Render has five regions: `oregon`, `ohio`, `virginia`, `frankfurt` and `singapore`. bex accepts each of them wherever Render does (in a Blueprint, through the API, the CLI, the MCP server or Render's Terraform provider), so your existing configuration works unchanged. Any other value is refused, as on Render. A region doesn't change where a resource runs: every region maps to Falkenstein, Germany.

| Region you set | Where the resource runs |
| -------------- | ----------------------- |
| `frankfurt`    | Falkenstein, Germany    |
| `ohio`         | Falkenstein, Germany    |
| `oregon`       | Falkenstein, Germany    |
| `singapore`    | Falkenstein, Germany    |
| `virginia`     | Falkenstein, Germany    |

What a resource reports as its region:

- The region you created it with, on every read. It never changes.
- `frankfurt`, the region nearest Falkenstein, if you created it without a region. On Render, the default is `oregon`. The `bex kv create` command, like Render's CLI, sets `oregon` itself when you leave out `--region`, so a Key Value instance created that way reports `oregon`.
- A resource created before bex showed its data center keeps reporting the region it always reported.

A Key Value instance's external hostname names the region it reports, for example `frankfurt-keyvalue.kv.bex.co`. Every such hostname reaches Falkenstein.

Because every resource runs in the same data center, a region divides nothing on bex:

- The services, databases and Key Value instances of an environment share one private network, whatever region each reports. On Render, resources in different regions can't reach each other over a private network.
- Project and environment logs and metrics include every resource, whatever its region.
- A service can use a Build Source that reports a different region.

## Backups

Postgres and Key Value backups are stored away from the servers your resources run on, with Wasabi, an S3-compatible object storage provider, in Frankfurt, Germany.

- **Postgres.** A paid database's write-ahead log is archived continuously, and a full backup is taken every day. Both are compressed and encrypted at rest (AES-256). They give you point-in-time recovery over the past 3 days on a Hobby workspace and the past 7 days on a Pro workspace or higher. Free databases have no backups, as on Render. A logical export you create is stored in the same place and kept for 7 days.
- **Key Value.** bex takes an encrypted snapshot of each paid Key Value instance every night and keeps the last seven. Free instances have no backups, as on Render.
- **Persistent disks.** bex takes a snapshot of each disk every day, encrypts it before it leaves the server, and keeps it for at least seven days.

## Static sites and Object Storage

A static site's published files are stored with Wasabi in Frankfurt, Germany.

Object Storage buckets are stored with Wasabi in the region you create them in: a `frankfurt` bucket in Frankfurt, Germany, and an `oregon` bucket in Oregon, USA. A bucket you create without naming a region is an `oregon` bucket.

## More data centers

bex may add data centers, for example to be closer to users far from Europe or to keep data outside the EU. When it does, the regions nearest a new data center will map to it for resources created from then on. A resource you already have stays where it runs: its data center never changes after it is created. Resources in different data centers won't share a private network, as on Render.
```

### B. The pricing page line

```markdown
Hosted in Germany (EU)
```

### Verification notes (not public text)

Each fact in the drafts, and where it was read on 2026-12-11:

- **Falkenstein, `fsn1`, Hetzner, EU.** `datacenters.Default()` (`lego/types/datacenters`); `BEX_REGION: fsn1` in `lego/operator/config/manager/manager.yaml` and `lego/operator/config/api/deployment.yaml`; every machine pool's `failureDomain: fsn1` and `networkZone: eu-central` in `infra/clusterapi/overlays/hetzner-caph/cluster.yaml`.
- **Volumes in the data center.** Postgres, Key Value and disk claims use the hcloud CSI classes (`BEX_DATASTORE_STORAGE_CLASS`, `BEX_POSTGRES_STORAGE_CLASS`, `BEX_DISK_STORAGE_CLASS` in `lego/operator/config/prod/kustomization.yaml`), whose volumes live in the cluster's location. The page claims no volume encryption at rest. When it was written, volumes made before w4/m714's class flip were still unencrypted; since the 2026-12-18 rebuild every Postgres, Key Value and disk volume on production is encrypted ([ADR009](ADR009-postgresql-management.md) § 7, Security floor).
- **Logs and metrics.** Loki stores on a filesystem volume with no object store (`deploy/gitops/base/loki.yaml`); Prometheus keeps its own volume (`deploy/gitops/base/prometheus.yaml`).
- **The dashboard shows the data center.** It lands with t002 and t003 of this milestone; confirm it on production (t007) before publishing.
- **Regions and readback.** D1, D3, D4 and D5. `bex kv create` sending `oregon`: `lego/cli/kv_create_default_region_contract_test.go` and the backend's `TestCLIDefaultKeyValueSharesANoRegionServicesNetwork` (`lego/backend/internal/api/region_policy_test.go`).
- **Postgres backups.** The ObjectStore `bex-tenant-postgres` (`deploy/gitops/charts/barman-cloud-objectstores/tenant-postgres.yaml`): destination `s3://bex-tfstate/postgres` at `https://s3.eu-central-2.wasabisys.com`, gzip and SSE `AES256` for WAL and base backups; the operator copies it into each workspace namespace (`reconcileTenantBackupStore`, `lego/operator/internal/controller/database_controller.go`) and is configured with the same endpoint (`BEX_DB_BACKUP_*`, `lego/operator/config/prod/kustomization.yaml`). Wasabi's `eu-central-2` is Frankfurt ([ADR112](ADR112-object-storage.md) § What bex already has for Wasabi and for serving it). Only the `free` plan has `backup: false` (`lego/types/tiers/tiers.yaml`). Daily base backup, the 3-day and 7-day windows and 7-day exports under the same destination: [ADR009](ADR009-postgresql-management.md) § Backups + point-in-time recovery. The stored retention is 30 days; the page names only the windows a customer can recover from.
- **Key Value backups.** `BEX_KV_BACKUP_DESTINATION: s3://bex-tfstate/keyvalue` and `BEX_KV_BACKUP_ENDPOINT` at the same Wasabi endpoint, and `BEX_BACKUP_AGE_PUBLIC_KEY`, which age-encrypts each snapshot (`lego/operator/config/prod/kustomization.yaml`); non-free plans only, nightly at 03:20 to 03:39 UTC, newest seven kept (`keyValueBackupsEnabled`, `keyValueBackupSchedule`, `keyValueBackupRetention` in `lego/operator/internal/controller/keyvalue_backup.go`); [ADR021](ADR021-keyvalue-management.md) § 5. These are operator restores (`scripts/ops/restore-keyvalue.sh`); a customer has no restore surface, so the page says only that the snapshots exist and where.
- **Disk snapshots.** Nightly, `tar`, `gzip` and `age` before upload, seven days kept (`lego/operator/internal/controller/disk_backup.go`, [ADR082](ADR082-persistent-disks.md) D5). The `bex-disk-snapshots` bucket is in Wasabi's `eu-central-2` (`BEX_DISK_SNAPSHOT_REGION` in `lego/operator/config/manager/manager.yaml`), and the page names no city for it: move disks into the Backups section's Frankfurt sentence.
- **Static sites.** `BEX_STATIC_S3_ENDPOINT: https://s3.eu-central-2.wasabisys.com`, bucket `bex-static` (`lego/operator/config/manager/manager.yaml`).
- **Object Storage.** `oregon` is Wasabi's `us-west-1` and `frankfurt` its `eu-central-2`; a bucket created without a location constraint goes to `oregon` (`DefaultRegion`, `lego/backend/internal/objectstorage/regions.go`; [ADR112](ADR112-object-storage.md) D1).
- **More data centers.** D6, without dates.
- **Left out.** Build caches (`BEX_BUILD_CACHE_S3_*`, Wasabi `eu-central-2`) and the platform's own backups (etcd, OpenBao, bex-db; [ADR031](ADR031-platform-data-backup.md)) are not customer data the page describes.

**Open before publishing: the pricing line.** "Hosted in Germany (EU)" holds for services, Postgres, Key Value, their volumes, logs, metrics, Postgres and Key Value backups and static sites, and for disk snapshots once their bucket's city is confirmed. It does not hold for an Object Storage bucket in `oregon`, which is in the US and is the default for a bucket created without a region. The user decides whether the line stands, gains a qualifier (for example "Hosted in Germany (EU); Object Storage also offers Oregon, USA"), or waits for Object Storage's default to change. That choice is the user's and is not made here.
