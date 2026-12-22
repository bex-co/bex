# w8-routine · m784 — A Key Value made by `bex kv create` with no region is reachable from services made with no region, as on Render

**Worker:** worker8 **Goal:** a resource created without a region is in Render's default region, `oregon`, on every surface and on the private network. A Key Value from `bex kv create` with no `--region`, which the pinned CLI sends as `oregon`, is then reachable over its internal URL from a service, Postgres or Key Value created with no region, as on Render. **Status:** done (2026-12-05; production walk on pin `5d12d65a8c7e`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read-only production inventory of region pairs, and the decision record that amends w8-routine/218 D7's fallback — **DONE** | 30m | — |
| [t002](done/t002.md) | A resource with no recorded region reads back and networks as `oregon` — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Copy and docs: MCP/GraphQL field text, Connect menus, ADR018, ADR043 D11, ADR049 — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Production walk: the CLI's default Key Value answers PING from a no-region service — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 3h45m**.

## Definition of done

1. On production, in `bex-canary`, a Key Value created with `bex kv create --name <n> --plan free --confirm` (no `--region`) answers `PING` with `PONG` over its internal URL (`redis://<red-id>:6379`) from a Free web service created with no region, through REST `POST /v1/services` and through `bex services create`. Both read back `region: oregon` on REST, GraphQL, MCP and the dashboard.
2. A service created with `region: frankfurt` is refused by that Key Value's internal URL (a TCP connect times out), and a `frankfurt` service still reaches a `frankfurt` Key Value: the per-region network of w4/m712 stands, only the region of "no region" changes.
3. Every resource that recorded no region (no `app.bex.co/region` annotation) reads back `oregon` wherever it read `frankfurt`: services, Postgres, Key Value, build sources, Blueprint generate, and the region filters of the lists, metrics and logs. Explicitly recorded regions read back unchanged.
4. Converging the hosting namespaces to the new policies restarted no pod and opened no gap: other regions' policies are written before `allow-same-namespace`, as in w4/m712, and every pair of resources that reached each other before the change still does unless t001's record names it and why.
5. ADR018's Create service row and its Private network row, ADR043 D11 and ADR049 say what an omitted region means, and w8-routine/218's D7 record carries the amendment and its reason.

## t007 — production walk (2026-12-05 12:13–12:31 UTC)

Pin `5d12d65a8c7e`, unchanged through the walk. The QA user, by device login, in `bex-canary`, with the released `bex` v0.9.0 (Render CLI v2.36.0, whose `kv create` sends `oregon` with no `--region`, as v2.41.1 does). Every fixture is a Free plan, named `qa-20261205-m784-ef22-*` (disposable), and deleted at the end. The probe is a Free web service that answers `GET /ping?host=<red-id>` by opening TCP to that host on 6379 (20 s timeout) and sending `PING`.

**Before the fixtures (definition of done, item 4).**

- `https://beancount.io/`, `https://bex.co/` and `https://api.bex.co/healthz` answered 200.
- All 89 hosting namespaces hold the new set, written at 11:05–11:06 UTC, minutes after the roll: `allow-same-namespace` with `app.bex.co/region NotIn [frankfurt, ohio, singapore, virginia]`, and one `allow-same-region-<region>` (`In`) each for `frankfurt`, `ohio`, `singapore` and `virginia`. None holds `allow-same-region-oregon` any more.
- 33 of the 37 hosting pods were created before 11:05 UTC, and none of their containers restarted after it. t001 recorded no pod UIDs, so this replaces the UID comparison.
- Pod region labels across the hosting namespaces: 34 without one, 2 `oregon`, 1 `virginia`, none `frankfurt`. No pair that talked before the change was split.

**The walk.**

| Fixture | Created by | Region read back (REST, GraphQL, MCP, dashboard) | Pod label |
| --- | --- | --- | --- |
| `red-dca01cddeenc73d9r4sg` (`-kv`) | `bex kv create --plan free --confirm`, no `--region` | `oregon` everywhere; the dashboard's Key Value page carries `region: "oregon"` | `oregon` |
| `srv-dca01ethb6ps73c5abv0` (`-rest`) | REST `POST /v1/services`, no `region`, `python:3.12-alpine` | `oregon`; the Settings page shows "Oregon, USA" | none |
| `srv-dca01jthb6ps73c5ac3g` (`-cli`) | `bex services create`, no `--region` (native Python; the pinned CLI refuses `--start-command` on an image) | `oregon`; "Oregon, USA" | none |
| `srv-dca01ethb6ps73c5ac10` (`-fra`) | REST `POST /v1/services`, `region: frankfurt` | `frankfurt`; "Frankfurt, Germany" | `frankfurt` |

- Item 1: `-rest` got `+PONG` from the Key Value's internal host 4 times out of 4 (12:20–12:25 UTC, 0.01–0.11 s), and `-cli` got it 3 times out of 3 (12:26 UTC). The Key Value's pods carry `oregon` and the services' none, so this is the pair that timed out before.
- Item 2: `-fra`'s TCP connect to the same host timed out after 20 s 4 times out of 4. The host resolved, so the network refused it, not DNS.
- Item 2, the other way: the default Key Value was deleted (404) to free the workspace's one Free Key Value. `bex kv create --region frankfurt --plan free` then made `red-dca05tldeenc73d9r5jg` (`-kvfra`), which reads back `frankfurt`. `-fra` got `+PONG` from it 2 times out of 2, while `-rest` and `-cli` timed out 2 times out of 2 each (12:26–12:28 UTC).
- Item 3: `bex pg create --plan free --confirm` with no `--region` made `dpg-dca06qlhb6ps73c5aclg` (`-pg`), which reads back `oregon` on REST, GraphQL and MCP. `hello-go`, created long before and never given a region, reads back `oregon` on the same three surfaces.
  - The REST list `?region=oregon` keeps `-rest`, `-cli` and `hello-go`, and `?region=frankfurt` keeps only `-fra` (and `-kvfra` among the Key Values).
  - GraphQL `generateBlueprint` over the five fixtures writes `region: oregon` for `-pg`, `-rest` and `-cli`, and `region: frankfurt` for `-fra` and `-kvfra`.
- Deleted by recorded id at 12:26 (`-kv`) and 12:29 UTC (the other five). All six answer 404 on REST, the workspace's lists match its baseline apart from another run's fixture its own run deleted, and the fixtures' pods were terminating. Then `bex logout`, and the Kratos session was revoked with `qa-login.sh --logout`.

## Unblock (2026-12-05, verified evidence, not a user decision)

- **Affected:** t007, then t008; the definition of done's items 1, 2 and 4.
- **Finding:** the gate `pin must carry 49cc7411d0` holds. The newest pin on `origin/main` is `85273133c8` (`chore(deploy): pin platform images to 5d12d65a8c7e`, 2026-12-05 11:00Z), and `git merge-base --is-ancestor 49cc7411d0 5d12d65a8c7e` succeeds.
- **Status:** pending verification. A deployed pin is not proof that the definition of done holds on production.
- **Remaining gates:** none. **Next:** t007 as the QA user in `bex-canary` (Free plans only; delete every fixture and log out), then t008.

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8-routine`), sweep `a2a2`, 2026-12-05 UTC, production pin `34931b9411e2`, released `bex` v0.9.0 (pinned Render CLI v2.36.0; main pins v2.41.1, which defaults the same way), QA user's device login, `bex-canary` (the QA user's workspace; every fixture below was created and deleted by the run).
  - `bex kv create --name qa-20261205-a2a2-kv --plan free --confirm -o json` (no `--region`) created `red-dc9qpb88a4ks738emhf0`, which reads back `region: oregon`, `available` after about 10 s.
  - A Free web service created through `POST /v1/services` with no region (`srv-dc9qqn08a4ks738emhk0`, `python:3.12-alpine`, a probe that opens TCP to the Key Value's internal host on 6379) reads back `region: frankfurt`. Its connect timed out (30 s) in 4 of 4 tries, 06:22–06:27 UTC. The host resolved, so the drop is the network, not DNS.
  - Control: the same probe created with `region: oregon` (`srv-dc9qt3lmr0hc7393igag`) got `PONG` in 1 s at 06:27 UTC.
- **Render's contract:** an omitted region is `oregon` on every create. The pinned OpenAPI's `region` schema says `"default": "oregon"` (`lego/backend/internal/api/openapi/render-public-api-1.json`), and the Blueprint spec says "If omitted, the default value is `oregon`" for services, Postgres and Key Value ([render.com/docs/blueprint-spec](https://render.com/docs/blueprint-spec)). The pinned CLI sends `oregon` itself from `kv create` with no `--region` (`pkg/keyvalue/create.go:41-44`), and its interactive `kv create` and `pg create` forms preselect `oregon` (`pkg/tui/views/kvcreate.go:517`, `pkg/tui/views/pgcreate.go:735`). Render's private network is per region: services "in the same region" share it ([render.com/docs/private-network](https://render.com/docs/private-network)), and a Key Value's internal URL is "for connections from your other Render services running in the _same region_" ([render.com/docs/key-value](https://render.com/docs/key-value)). So on Render every resource created without a region shares one private network, including the CLI's default Key Value.
- **bex today:** an omitted region records nothing (`resourcemeta.StampRegion`, `lego/backend/internal/resourcemeta/metadata.go:158`) and reads back `BEX_REGION`'s public alias, `frankfurt` on production (`Config.EffectiveRegion`, `metadata.go:174-179`; w8-routine/218 D7, 2026-10-29). Since w4/m712 (2026-11-27) that alias is also a private network: `NamespaceReconciler.Region` (`lego/backend/internal/store/namespaces.go:108-112`) gives the alias `allow-same-namespace` and each other region `allow-same-region-<region>` (`regionScopes`, `namespaces.go:980-995`). The dashboard's service, Postgres and Key Value creates, `bex services create`, `bex pg create`, REST, GraphQL, MCP and Blueprints all omit the region by default, so they land in `frankfurt`, while `bex kv create` lands in `oregon`. ADR018 records the CLI's `oregon` Key Value (w32/050) and the per-region network (w4/m712) on separate rows; neither says the two defaults no longer meet.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). The default path of Render's own CLI and docs (`render kv create`, then point `REDIS_URL` at the internal URL) fails on bex with a silent connect timeout and no error naming the region.
- **Expected outcome:** a customer who creates a Key Value, Postgres or service by any default path (CLI, dashboard, REST, GraphQL, MCP, Blueprint) can reach it from their other default-path resources, as on Render. Explicit regions keep Render's per-region isolation.
- **Why now:** a regression since w4/m712 split the network by region, on the most common CLI journey (a cache for a web app). Severity major. The parity-sufficient choice is Render's default; D7 chose `frankfurt` when the region was only a label (Falkenstein is in Germany) and recorded it as no divergence. It now changes reachability, and ADR018 records no sign-off for that ([DO_NOT_DO](../../../DO_NOT_DO.md): do not keep a parity gap because an older decision chose otherwise). Keeping `frankfurt` instead would need the user's sign-off on an ADR018 divergence: "`bex kv create` with no `--region` cannot be reached from resources created with no region".
- **Render parity task:** included. The change is user-facing on REST, GraphQL, MCP, the dashboard and Blueprints.

## t001 — production inventory (2026-12-05, read-only)

The production app cluster, every hosting namespace, at pin `34931b9411e2` (06:50 and again 07:05 UTC; the counts grew between the passes as customers created resources, and nothing else changed):

| Resource | No recorded region | `frankfurt` | `oregon` | Other |
| --- | --- | --- | --- | --- |
| Apps (services, cron jobs, static sites) | 37 (34 at the first pass) | 0 | 0 | 1 `virginia` |
| Postgres (`Database`) | 6 (5) | 0 | 0 | 0 |
| Key Value | 4 (3) | 0 | 0 | 0 |

- 11 of 89 hosting namespaces held a resource at the first pass. Every one of the 89 held w4/m712's policy set (`allow-same-namespace` plus an `allow-same-region-<region>` for `ohio`, `oregon`, `singapore` and `virginia`).
- Pods carrying `app.bex.co/region`: 1 (the `virginia` App's), none `frankfurt` or `oregon`.
- Namespaces holding an unstamped resource and a `frankfurt` one: **0**. So no pair that talks today loses its path: every unstamped pod moves together from `frankfurt`'s network to `oregon`'s, which no stamped pod is in, and the `virginia` App keeps its own network. Step 4 (block on the user) does not apply.
- The decision is recorded in [w8-routine/218](../218.md) as a dated D7 amendment.

## t004 — Render parity (2026-12-05)

A resource created without a region, read back on every surface. Verified by the composed-server and package tests listed under t006 (a dev stack adds nothing these do not exercise: the read-back is one function, `resourcemeta.ResourceRegion`, and every surface's test drives its real handler).

| Surface | Service | Postgres | Key Value | Test |
| --- | --- | --- | --- | --- |
| REST create with no region, then `GET` | `oregon` | `oregon` | `oregon` | `api.TestCLIDefaultKeyValueSharesANoRegionServicesNetwork` (the CLI's own `kv create` body), `apps.TestRESTServiceMetadataParity_*`, `api.TestResourceRESTMetadataUsesOwnWorkspaceAndAuthoritativeSources` |
| REST, GraphQL and MCP create with no region | `oregon` | `oregon` | `oregon` | `apps.TestCreateServiceRegionPolicyAcrossSurfaces`, `postgres.TestCreatePostgresRegionPolicyAcrossSurfaces`, `keyvalue.TestCreateKeyValueRegionPolicyAcrossSurfaces` |
| REST list `?region=` | `oregon` keeps it, `frankfurt` drops it | same | same | `api.TestServiceListFiltersThroughComposedServer`, `api.TestDatastoreRegionReadsRendersDefaultWhateverThePlacement` |
| GraphQL `region` | `oregon` | `oregon` | `oregon` | `apps.TestGraphQLServiceListMetadata`, `postgres.TestGraphQLPostgresMetadataParity`, `keyvalue.TestGraphQLKeyValueMetadataParity` |
| MCP | `oregon` | `oregon` | `oregon` | `postgres.TestMCPPostgresMetadataParity`, `keyvalue.TestMCPKeyValueMetadataParity` |
| Blueprint export (`generate_blueprint`) | `region: oregon` (static sites: none, as on Render) | `region: oregon` | `region: oregon` | `apps.TestGenerateBlueprintExportsTheDefaultRegionForUnstampedResources` |
| Blueprint apply with no `region` | `oregon` | `oregon` | `oregon` | `apps.TestBlueprintRenderRegionNormalizesToBexRegion`, `apps.TestBlueprintApplyReadsBackTheDeclaredRegion` |
| Dashboard | reads GraphQL `region` (above); the Connect menus' "same region" line is unchanged, and no copy names a default region | same | same | — |
| Private network | `oregon`'s, shared with the CLI's default Key Value | same | same | `store.TestUnstampedResourcesShareOregonsPrivateNetwork`, `store.TestConvergingFromTheFrankfurtDefaultDropsNoSharedPath` |

- Render's contract, re-read 2026-12-05: the pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) `region` schema says `"default": "oregon"`; the Blueprint spec's "If omitted, the default value is `oregon`"; the pinned CLI's `kv create` still sends `oregon` with no `--region` (`lego/cli/kv_create_default_region_contract_test.go` records the body it sends, which the backend contract test replays).
- Drift found, outside this milestone: a logs or metrics `region` filter keeps resources of every region (`savedsearch.ResolveScope` accepts any Render region "without dropping resources", and ADR018 calls Render's `multiple_regions` N/A on a single-region `BEX_REGION`), while since w9-routine/105 resources read back different regions. Filed as [w8-routine/426](../426.md).
