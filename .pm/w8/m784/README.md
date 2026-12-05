# w8 · m784 — A Key Value made by `bex kv create` with no region is reachable from services made with no region, as on Render

**Worker:** worker8 **Goal:** a resource created without a region is in Render's default region, `oregon`, on every surface and on the private network. A Key Value from `bex kv create` with no `--region`, which the pinned CLI sends as `oregon`, is then reachable over its internal URL from a service, Postgres or Key Value created with no region, as on Render. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read-only production inventory of region pairs, and the decision record that amends w8/218 D7's fallback | 30m | — |
| [t002](t002.md) | A resource with no recorded region reads back and networks as `oregon` | 1h | t001 |
| [t003](t003.md) | Copy and docs: MCP/GraphQL field text, Connect menus, ADR018, ADR043 D11, ADR049 | 30m | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Production walk: the CLI's default Key Value answers PING from a no-region service | 30m | t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, about 3h45m**.

## Definition of done

1. On production, in `bex-canary`, a Key Value created with `bex kv create --name <n> --plan free --confirm` (no `--region`) answers `PING` with `PONG` over its internal URL (`redis://<red-id>:6379`) from a Free web service created with no region, through REST `POST /v1/services` and through `bex services create`. Both read back `region: oregon` on REST, GraphQL, MCP and the dashboard.
2. A service created with `region: frankfurt` is refused by that Key Value's internal URL (a TCP connect times out), and a `frankfurt` service still reaches a `frankfurt` Key Value: the per-region network of w4/m712 stands, only the region of "no region" changes.
3. Every resource that recorded no region (no `app.bex.co/region` annotation) reads back `oregon` wherever it read `frankfurt`: services, Postgres, Key Value, build sources, Blueprint generate, and the region filters of the lists, metrics and logs. Explicitly recorded regions read back unchanged.
4. Converging the hosting namespaces to the new policies restarted no pod and opened no gap: other regions' policies are written before `allow-same-namespace`, as in w4/m712, and every pair of resources that reached each other before the change still does unless t001's record names it and why.
5. ADR018's Create service row and its Private network row, ADR043 D11 and ADR049 say what an omitted region means, and w8/218's D7 record carries the amendment and its reason.

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8`), sweep `a2a2`, 2026-12-05 UTC, production pin `34931b9411e2`, released `bex` v0.9.0 (pinned Render CLI v2.36.0; main pins v2.41.1, which defaults the same way), QA user's device login, `bex-canary` (the QA user's workspace; every fixture below was created and deleted by the run).
  - `bex kv create --name qa-20261205-a2a2-kv --plan free --confirm -o json` (no `--region`) created `red-dc9qpb88a4ks738emhf0`, which reads back `region: oregon`, `available` after about 10 s.
  - A Free web service created through `POST /v1/services` with no region (`srv-dc9qqn08a4ks738emhk0`, `python:3.12-alpine`, a probe that opens TCP to the Key Value's internal host on 6379) reads back `region: frankfurt`. Its connect timed out (30 s) in 4 of 4 tries, 06:22–06:27 UTC. The host resolved, so the drop is the network, not DNS.
  - Control: the same probe created with `region: oregon` (`srv-dc9qt3lmr0hc7393igag`) got `PONG` in 1 s at 06:27 UTC.
- **Render's contract:** an omitted region is `oregon` on every create. The pinned OpenAPI's `region` schema says `"default": "oregon"` (`lego/backend/internal/api/openapi/render-public-api-1.json`), and the Blueprint spec says "If omitted, the default value is `oregon`" for services, Postgres and Key Value ([render.com/docs/blueprint-spec](https://render.com/docs/blueprint-spec)). The pinned CLI sends `oregon` itself from `kv create` with no `--region` (`pkg/keyvalue/create.go:41-44`), and its interactive `kv create` and `pg create` forms preselect `oregon` (`pkg/tui/views/kvcreate.go:517`, `pkg/tui/views/pgcreate.go:735`). Render's private network is per region: services "in the same region" share it ([render.com/docs/private-network](https://render.com/docs/private-network)), and a Key Value's internal URL is "for connections from your other Render services running in the _same region_" ([render.com/docs/key-value](https://render.com/docs/key-value)). So on Render every resource created without a region shares one private network, including the CLI's default Key Value.
- **bex today:** an omitted region records nothing (`resourcemeta.StampRegion`, `lego/backend/internal/resourcemeta/metadata.go:158`) and reads back `BEX_REGION`'s public alias, `frankfurt` on production (`Config.EffectiveRegion`, `metadata.go:174-179`; w8/218 D7, 2026-10-29). Since w4/m712 (2026-11-27) that alias is also a private network: `NamespaceReconciler.Region` (`lego/backend/internal/store/namespaces.go:108-112`) gives the alias `allow-same-namespace` and each other region `allow-same-region-<region>` (`regionScopes`, `namespaces.go:980-995`). The dashboard's service, Postgres and Key Value creates, `bex services create`, `bex pg create`, REST, GraphQL, MCP and Blueprints all omit the region by default, so they land in `frankfurt`, while `bex kv create` lands in `oregon`. ADR018 records the CLI's `oregon` Key Value (w32/050) and the per-region network (w4/m712) on separate rows; neither says the two defaults no longer meet.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). The default path of Render's own CLI and docs (`render kv create`, then point `REDIS_URL` at the internal URL) fails on bex with a silent connect timeout and no error naming the region.
- **Expected outcome:** a customer who creates a Key Value, Postgres or service by any default path (CLI, dashboard, REST, GraphQL, MCP, Blueprint) can reach it from their other default-path resources, as on Render. Explicit regions keep Render's per-region isolation.
- **Why now:** a regression since w4/m712 split the network by region, on the most common CLI journey (a cache for a web app). Severity major. The parity-sufficient choice is Render's default; D7 chose `frankfurt` when the region was only a label (Falkenstein is in Germany) and recorded it as no divergence. It now changes reachability, and ADR018 records no sign-off for that ([DO_NOT_DO](../../DO_NOT_DO.md): do not keep a parity gap because an older decision chose otherwise). Keeping `frankfurt` instead would need the user's sign-off on an ADR018 divergence: "`bex kv create` with no `--region` cannot be reached from resources created with no region".
- **Render parity task:** included. The change is user-facing on REST, GraphQL, MCP, the dashboard and Blueprints.
