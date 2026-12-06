# w21 · m586 — `CREATE EXTENSION vector;` works as Render documents it: a new database gets pgvector on demand, not preinstalled

**Worker:** worker21 **Goal:** on a new database the default user runs Render's literal `CREATE EXTENSION vector;` and it succeeds, and can `DROP EXTENSION vector`; existing databases keep the vector they have. **Status:** done (2026-11-24)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Amend ADR092 D2 and ADR009 § pgvector: a new database gets `vector` on demand; an existing database keeps its installed extension — **DONE** | 30m | w21/m584/t001 |
| [t002](done/t002.md) | Admit `vector` on every major; the gate runs Render's literal `CREATE EXTENSION vector;` and the owner's `DROP EXTENSION vector` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Operator: a new database gets no vector Database child and no `InitializingExtensions` wait; an existing database's child is released without dropping `vector` — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Production: Render's command on a new database exits 0, and an existing database's vectors and HNSW index are unchanged — **DONE** | 30m | t003, w21/m584/t005 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

1. On production, on a new Free database of one major below 16 and one of 16+ (disposable), `psql -v ON_ERROR_STOP=1 -c 'CREATE EXTENSION vector;'` as the default user exits 0, a `vector(3)` column with an HNSW index answers a nearest-neighbour query, and `DROP EXTENSION vector` by the same user succeeds.
2. A new database reports its first `available` without waiting for an extension (no `InitializingExtensions`) on REST, GraphQL, MCP and the dashboard.
3. An existing database that had `vector` preinstalled still has it after the operator change, with its rows and indexes unchanged, and no reconcile drops it.
4. ADR092, ADR009 and the ADR018 Postgres row describe on-demand `vector` and the residual on existing databases.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w21` verification (2026-11-23). Render's extension table says "Enable this extension with `CREATE EXTENSION vector;`" ([postgresql-extensions](https://render.com/docs/postgresql-extensions)). bex installs `vector` in every application database through a CloudNativePG Database child (`lego/operator/internal/controller/database_extensions.go:85`, ADR009 § pgvector, w8-routine/m84). PostgreSQL's `CREATE EXTENSION` without `IF NOT EXISTS` errors when the extension exists, so Render's documented command fails on bex with `extension "vector" already exists`, and a migration run with `ON_ERROR_STOP` stops there. The extension belongs to the superuser that installed it, so the owner's `DROP EXTENSION vector` is refused ("must be owner"). ADR018's Postgres CRUD row records "pre-installed rather than on-demand" without a sign-off. No board item names either failure.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR092](../../../../docs/ADR092-postgres-extension-supply.md) D2; [ADR009 § pgvector](../../../../docs/ADR009-postgresql-management.md#pgvector-created-on-demand-as-render-documents-it-w8-routinem84-w21m586).
- **Expected outcome:** a Render user's pgvector setup runs unchanged on bex, and new databases become available sooner (no extension wait, w4/m223).
- **Why now:** preinstalling was the only way to give a non-superuser `vector` before the allowlist; w21/m584 makes the allowlist live, so the reason for the divergence ends there.
- **Decision state.** **Recommendation of the plan, not a user decision:** amend ADR092 D2's "`vector` keeps its existing preinstall" so new databases follow Render. It rests on AGENTS.md ("When an ADR … conflicts with parity, amend that ADR"). The user accepted ADR092 on 2026-10-29 with that line, so the amendment is named here for the user to see; it needs no ADR018 sign-off because it removes a divergence.
- **Residual, recorded rather than fixed:** an existing database keeps a superuser-owned `vector` (PostgreSQL has no way to hand an extension to another owner), so Render's plain `CREATE EXTENSION vector;` still errors there. t001 records it in ADR018.
- **Risk:** a bex user whose flow relied on `vector` being present in a new database without running `CREATE EXTENSION` sees `type "vector" does not exist`. That is Render's behavior.
- **Render parity:** included. The first-`available` timing of a new database changes on REST, GraphQL, MCP and the dashboard.

## Parked 2026-11-23 (`/loopx w21`)

- **Shipped:** `bf4250fe60` admits `vector` on every major (`admittedExtensions()`, `matrix.json`), and on a cluster whose allowlist admits it the operator applies no `<db>-app` CNPG Database child: a new database gets no `vector` and no `InitializingExtensions` wait, and an existing database's child is deleted under `retain`, which drops nothing in CloudNativePG 1.30.1 (t003). `check.sh` runs Render's command as written, an HNSW query, the owner's drop, the superuser-installed case and `owner_restore_vector`; the local gate passed on the six pinned arm64 digests. ADR092 D1/D2, ADR009 § pgvector and ADR018's Postgres row describe on-demand `vector` and the residual (t001).
- **Decision (the plan's recommendation, not a user decision):** ADR092 D2's 2026-10-29 "`vector` keeps its existing preinstall" is amended under ADR008 so new databases follow Render; existing databases keep the `vector` CloudNativePG installed, and the owner can drop it through the allowlist.
- **Gate:** production's pin must carry `bf4250fe60` (which also carries w21/m584's `b8c7ac47b2` and w21/m585's `979d68fdc1`). On 2026-11-23 at 22:40Z the pin was `9fdf7e0a1171`.
- **Next:**
  1. t002: read the `pg-operand-image.yml` run on `bf4250fe60` (or the first later run); with both architectures green on every major, close t002.
  2. t004: the after-reading on `qa-m586-existing-pg16` (its before-state and steps are in t004), then two new databases per t004 step 2, then delete every m586 database. The fixture is on a paid plan until then.
  3. t005: one new database's `creating` → `available` on REST, GraphQL, MCP `get_postgres` and the dashboard, with no extension-wait state; then t008.

## Unblock record (2026-11-24)

- **Affected:** t002, t004, t005, t008. **Source:** verified evidence. **Finding:** production's pin `eb52a59622` (`chore(deploy): pin platform images to f46c44d9ddb1`, 2026-11-23T23:57Z) carries `bf4250fe60` (`git merge-base --is-ancestor bf4250fe60 f46c44d9ddb1` holds), so the `pin must carry` gate has cleared. `pg-operand-image.yml` run 45281992305 on `bf4250fe60` is green: the arm64 `build` and the `gate-amd64` (`ubuntu-latest`) jobs pass on all six majors, each with `owner_restore_vector=PASS` and TimescaleDB still the only `FAIL`, and the six images published.
- **Next:** close t002; t004 reads `qa-m586-existing-pg16` against its before-state (m584's adoption restarted it by a manual pod delete, ADR092 § D4, w21/125), then runs Render's command on two new databases and deletes every m586 database; t005 reads one new database's status on the four surfaces; then t008.

## Closeout (2026-11-24)

- **Definition of done 1:** t004 § Result. On a new Free `qa-m586-new-pg13` (13.22) and `qa-m586-new-pg18` (18.7) in `bex-canary` (disposable), the default user's `psql -v ON_ERROR_STOP=1 -c 'CREATE EXTENSION vector;'` exits 0. A `vector(3)` column with an HNSW index answers a nearest-neighbour query through the index, and the same user's `DROP EXTENSION vector` succeeds.
- **2:** t005 § Result. A new database reads `creating` → `available` (58 s on 18, 78 s on 13) the same way on REST, GraphQL, MCP `get_postgres` and the dashboard's badge, with no `InitializingExtensions` step and no `ExtensionsReady` condition.
- **3:** `qa-m586-existing-pg16` kept its preinstalled `vector` 0.8.6 through the operator change and m584's restart. Its rows (md5 `37ff3566…`), its HNSW index and the nearest-neighbour answer were unchanged, and no CloudNativePG Database child remains on the cluster to reconcile it.
- **4:** ADR092 D1/D2 and § D4 (Production acceptance of `vector` on demand), ADR009 § pgvector (with its production record) and ADR018's Postgres CRUD and extensions rows describe on-demand `vector` and the residual on existing databases. ADR018's w4/m223 first-Available text, which still described the extension wait, is amended.
- **Cleanup:** every m586 database answers 404, the QA API key `qa-m586-t004` is revoked, and the QA sessions are logged out.

