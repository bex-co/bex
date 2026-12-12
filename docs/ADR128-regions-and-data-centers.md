# ADR128 — Regions and data centers: a Render region is compatibility metadata; every resource runs in bex's one data center, Falkenstein, Germany

**Status:** Accepted, 2026-12-11 (w10/m1020). User decision of 2026-12-10/11, quoted in [§ The user's decision](#the-users-decision). It amends [ADR049](ADR049-render-yaml-parity.md) D7's readback default and supersedes [ADR043](ADR043-tenant-namespace-isolation.md) D11 (the private network per region); [ADR018](ADR018-render-parity.md) records each departure from Render it makes.

**Related decisions:** [ADR049](ADR049-render-yaml-parity.md) D7 (one region policy on every create surface; what a resource reads back). [ADR043](ADR043-tenant-namespace-isolation.md) (the tenant namespace and its private-network policies). [ADR010](ADR010-observability.md) § Project views (the log and metric scopes). [ADR097](ADR097-build-sources.md) (Build Sources). [ADR008 § Render parity first](ADR008-vision.md#render-parity-first).

## Context

Render has five regions (`oregon`, `ohio`, `virginia`, `frankfurt`, `singapore`). A resource is created in one, reads it back, and cannot move. A region is a place on Render, and it is also a boundary: "Each region provides a separate private network … services in different regions can't communicate directly over a private network" ([render.com/docs/regions](https://render.com/docs/regions)). Render's pinned OpenAPI spec defaults `region` to `oregon`, and its Blueprint spec says "If omitted, the default value is `oregon`".

bex runs every resource in one place: Hetzner's `fsn1` location in Falkenstein, Germany. `BEX_REGION` is `fsn1` for the operator and bex-api (`lego/operator/config/manager/manager.yaml`, `lego/operator/config/api/deployment.yaml`), and every Cluster API machine pool has `failureDomain: fsn1` (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`). bex still accepts every Render region on every surface, so Blueprints, the Render CLI and Render's Terraform provider work unchanged ([ADR049](ADR049-render-yaml-parity.md) D7, user decision D1 of [w8-routine/152](../.pm/w8-routine/done/152.md)), and since [w9/105](../.pm/w9/done/105.md) each resource reads back the region it was created with.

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
3. A resource that existed before w10/m1020 reads back exactly the region it read back before. One created without a region read back `oregon`; bex-api's startup backfill (`resourcemeta.BackfillRegionsAndDataCenters`) records `oregon` on it and `fsn1` as its data center, and a resource that records no region still reads back `oregon` (`resourcemeta.LegacyRegion`).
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

## Consequences

- Blueprints, the Render CLI and Render's Terraform provider keep working unchanged: every region is accepted and read back as named.
- REST, GraphQL and MCP answer differently from Render in four places, each recorded in ADR018 with the decision above: an omitted region reads back `frankfurt`, not `oregon`; services in different regions share a private network; logs and metrics never answer `multiple_regions`; Build Sources never answer `build_source_region_mismatch`.
- The dashboard, the CLI's `--region` help, the MCP create tools' descriptions and Blueprint plans say that regions map to Falkenstein, Germany ([w10/m1021](../.pm/w10/m1021/README.md)).
