# w10 · m1020 — A region no longer partitions anything: every resource runs in bex's one data center in Falkenstein, Germany, with one private network per environment

**Worker:** worker10 **Goal:** a Render region on bex is compatibility metadata only (accepted, recorded and read back), every resource is in the one data center it actually runs in (Hetzner `fsn1`, Falkenstein, Germany), and nothing a customer meets is split by a region they cannot see; data centers are data, so another one is a catalog row. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record the decision: ADR128 Regions and data centers, and amend ADR049 D7, ADR018 and the ledgers | 45m | — |
| [t002](t002.md) | Data centers as data: the catalog, the region map, and each resource's recorded data center | 1h30m | t001 |
| [t003](t003.md) | A new resource that names no region reads back `frankfurt` | 45m | t002 |
| [t004](t004.md) | One private network per environment: drop the region dimension | 1h30m | t002 |
| [t005](t005.md) | Logs and metrics read a project or environment across regions | 1h | t002 |
| [t006](t006.md) | A service links a Build Source whatever region each names | 45m | t002 |
| [t007](t007.md) | Live check on `dev-10`, then on production in `bex-canary` | 1h | t003, t004, t005, t006 |
| [t008](t008.md) | Render parity | 30m | t007 |
| [t009](t009.md) | Simplify | 20m | t008 |
| [t010](t010.md) | Test coverage | 45m | t008, t009 |
| [t011](t011.md) | Closeout | 15m | t010 |

## Definition of done

1. On production, in `bex-canary` with disposable resources deleted afterwards, a service created with `region: oregon` reaches a Key Value created with `region: frankfurt` over its internal address, and pods of two isolated environments are still refused.
2. A project whose resources name two regions answers its logs and metrics with all of them on REST, GraphQL and MCP (no `multiple_regions`), `?region=` still filters, and an `oregon` service links a `frankfurt` git Build Source.
3. A new service, Postgres or Key Value that names no region reads back `frankfurt` and records data center `fsn1`; every resource that existed before this milestone reads back exactly the region it did, and every resource records data center `fsn1`.
4. `docs/ADR128-regions-and-data-centers.md` holds the catalog, the region map, the readback rule, the expansion plan and the user's decision; ADR049 D7 and the ADR018 rows record each divergence from Render with that decision.
5. `make test lint` (operator) and `go test ./...` (backend) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w10` (2026-12-10, second run) proposed a dashboard Region picker (its item 1). The follow-up discussion found that every region runs in `fsn1` while the dashboard shows "Oregon, USA" (`dashboard/src/common/locales/en.ts:1052-1072`, w4/693) and a region still splits the private network (w4/m712), log and metric reads (w8-routine/426, 427) and Build Source links. It replaced item 1 with this milestone and w10/m1021. Filed by `/pmx to w10` 2026-12-11.
- **Decision:** The user's decision, 2026-12-10/11 in the `/pm-brainstorm one aspect of render parity for w10` discussion: bex shows plainly that it has one data center, in Germany; a region set by a Blueprint, the API, the CLI or Terraform stays accepted for Render compatibility and maps to that data center; room is kept for more data centers. The user's words: "我们应该 UI 上显示告诉清楚是德国的机房，但是兼容 blueprint 之类的设置 map 到德国", then "好的，朝这个方向简化和变得明晰、减少 confusion". The mechanics below (one private network per environment, no `multiple_regions` or `build_source_region_mismatch` refusal, an omitted region reading back `frankfurt` for new resources) are the agent's proposal in that discussion, which the user approved with that second message.
- **Goal linkage:** ADR008 Render parity first, kept where it matters for compatibility (every Render region is accepted and read back as named, so Blueprints, the Render CLI and Terraform work unchanged); the departures from Render's per-region behavior are recorded in ADR018 with the user's decision, as AGENTS.md requires for a divergence.
- **Expected outcome:** nothing a customer does is split by a region they cannot see; the API's default readback names the real location's alias; a second data center later needs a catalog row and a map entry, not a redesign.
- **Why now:** every resource created meanwhile adds to the private networks split by a region that means nothing physically, and to resources reading back `oregon` while running in Germany. w10/m1021's dashboard change needs t002's data center record and t005's single-scope reads.
- **Render parity:** included (t008): REST, GraphQL and MCP answers change for regionless creates, log and metric scopes and Build Source links.
