# w6 · m1096 — The Postgres Info page groups its cards as Render's does: Connection Pool in General, Credentials and Networking apart

**Worker:** worker6 **Goal:** a Postgres's Info page shows Render's cards in Render's order. General holds the Connection Pool toggle. Credentials and Networking (the IP allow list) are cards of their own, after Connections. **Status:** blocked (t001–t002 done; t003 waits for w6/m1093 t004, which waits for w5/m1056 to land on `origin/main`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Recapture Render's Postgres Info cards](done/t001.md) — **DONE** | 30m | — |
| t002 | [Details becomes General and holds the Connection Pool toggle](done/t002.md) — **DONE** | 1h | t001, w6/m1093/t003 |
| t003 | [Access control splits into Credentials and Networking cards](t003.md) | 1h15m | t002, w6/m1093/t004 |
| t004 | [Render parity](t004.md) | 20m | t003 |
| t005 | [Simplify](t005.md) | 15m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 10m | t005, t006 |

## Definition of done

- The Info page shows General, Connections, Credentials and Networking in that order, with the titles t001 records from Render's current bundle. Connection Pool sits where t001 finds it, which Render's docs place under General.
- The page has no "Access control" card. Links to `#access-control` land on the first of the new cards.
- Every changed string exists in all 8 locales, and `yarn lint && yarn test` pass in `dashboard/`.
- `docs/render-artifacts/postgres-dashboard.md`'s page map and ADR018 § Managed Postgres's pooler row describe the new layout.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 4, filed by the user's `/pm them to w6`. Researched at `3ff0f9d63f` and filed at `464493d68b`.
  - **Render:**
    - [postgresql-connection-pooling](https://render.com/docs/postgresql-connection-pooling), read 2026-12-13: "go to your database's _Info_ page and scroll down to _General > Connection Pool_".
    - The bundle capture ([postgres-dashboard.md](../../../../docs/render-artifacts/postgres-dashboard.md#pages), 2026-11-25) lists Info's cards as General, Connections, **Credentials** and **Networking** (the IP allow list).
  - **bex at `464493d68b`:** one "Access control" card (`dashboard/src/features/databases/components/access-control-panel.tsx:81`) holds the IP allowlist (:121), Credentials (:210) and Connection pooling (:377) as subsections. General is titled "Details" (`databases.metaTitle`, `database-metadata-card.tsx`).
  - ADR018 § Managed Postgres's pooler row says the pooling control matches "Render's Info → General → Connection Pool". It does not.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md), row "Access control (IP allowlist) · users · pooler".
- **Expected outcome:** a team following Render's docs finds Connection Pool, Credentials and the allow list where the docs say they are.
- **Why now:** [m1093](../m1093/README.md) and w5/m1056 change these same components. Moving them right after saves a third pass, and the ledger row is wrong today.
- **Render parity task included (t004):** the milestone changes the dashboard. REST, GraphQL and MCP are unaffected, and t004 confirms it.

## Progress

- **2026-12-14 (`/loopx w6`): t001–t002 done, then parked.**
- **t001.** Render's bundle, read 2026-12-14 without sign-in, puts Info's cards in this order: General, a replica's compute plan, Connections, the credentials card, Networking, the log stream override, PostgreSQL Configuration Overrides and the delete card. Connection Pool is General's last field, after Read Replicas, Storage, Storage Autoscaling and Datadog API Key. Connections lists the Internal and External Connection Pool URL while pooling is on.
  - The credentials card is titled **Credential Rotation** wherever it can be used. It reads **Credentials** only while the database is not available or for a member without the permission. t003 takes its title from this.
  - The capture, with the bundle's file names and hashes, is [postgres-dashboard.md § Info cards](../../../../docs/render-artifacts/postgres-dashboard.md#info-cards-w6m1096).
- **t002.** Info's first card is titled General in all 8 locales. Its read replicas are followed by the Connection pool switch, which keeps bex's confirmation, its `can_create` gate and its plan rule.
  - The pooled URLs, each replica's included, moved to the Connections card's Reveal. They are masked under its password toggle, and a pool toggle remounts the card.
  - Access control keeps only the IP allowlist and the credentials. Its pooled reveal and the `DatabasePooledConnection` query are gone.
  - `yarn lint && yarn test` pass. The ADR018 pooler row and postgres-dashboard.md's page map describe the layout.
- **Parked on w6/m1093 t004.** t003 splits Access control into Credential Rotation and Networking, on the Credentials section that w5/m1056 t003 and then m1093 t004 rewrite. m1056's verified change sits in stash `loopx/w5/m1056` in another clone, waiting on `/unblock w5`. Splitting the card first would conflict with both. t004–t007 follow t003.
- **Already checked for t004.** REST, GraphQL and MCP are unchanged: the dashboard's Connections card reads the pooled strings through the `databaseConnectionInfo` query it already used, with the replicas' pooled fields added to its selection.
