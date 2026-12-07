# w3-routine · m724 — In-place Postgres major upgrades update installed extensions with `ALTER EXTENSION … UPDATE` and log actionable failures, as on Render

**Worker:** worker3 **Goal:** after a successful in-place Postgres major-version upgrade, every installed extension the target major can update is updated as superuser (`ALTER EXTENSION … UPDATE`), any extension that cannot be updated produces an actionable run-log line naming the extension and reason, and the guided `/version-upgrade` page and ADR018/ADR009/ADR092 record it, matching Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Patch CloudNativePG's instance manager to update installed extensions after a major upgrade and log actionable per-extension failures (`0002` + unit tests) — **DONE** | 1h | — |
| [t002](done/t002.md) | Wire post-upgrade extension-update log lines through Alloy (`log-shipper.yaml`) and backend direct-pod reads (`datastorelogs`) with shared fixture parity — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Publish, qualify on kind, and adopt the updated CloudNativePG operator build (`cnpg-operator.yaml`, `gitops-validate.sh`, qualification suite) — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Update the guided `/version-upgrade` page's irreversible-changes list (8 locales) and docs (ADR018, ADR009, ADR092, `postgres-version-upgrade.md`) — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Local cluster end-to-end proof: PG 16 → 18 updates `pg_stat_statements` to 18's default and surfaces actionable logs when an extension fails to update — **DONE** | 1h | t002, t003 |
| [t006](done/t006.md) | Render parity — verify SQL, upgrade logs, dashboard guided page, and API/MCP surfaces against Render's contract — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 25m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 35m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

## Definition of done

1. After a successful in-place major upgrade on the local cluster (PG 16 → 18), `pg_available_extensions` shows `pg_stat_statements` at the target's default version (1.12 on PostgreSQL 18.7, not left at 1.10), and every other installed extension across every accessible database in the cluster that the target can update is updated as superuser.
2. The upgrade run's logs no longer end by telling the user to run `update_extensions.sql` from PGDATA (which a bex user cannot reach). When an extension cannot be updated, the run's log (both via Alloy/Loki and via backend direct-pod reads) names the extension and why in words a user can act on, without failing cluster readiness or skipping other extensions.
3. The guided `/databases/<id>/version-upgrade` page's irreversible-changes list includes updating installed extensions (`ALTER EXTENSION UPDATE`) in all eight locales, backed by Vitest coverage.
4. `docs/ADR018/managed-postgres.md` ("Postgres major-version upgrade" row), `docs/render-artifacts/postgres-version-upgrade.md` (Irreversible changes row), `docs/ADR009-postgresql-management.md` (§ Major-version upgrades), and `docs/ADR092-postgres-extension-supply.md` (§ The CloudNativePG build) match the shipped behavior.
5. The patched CloudNativePG operator build is published for arm64 and amd64, qualified on kind (preserving `w21/m606`'s `pgaudit` restart survival), adopted in `deploy/gitops/base/cnpg-operator.yaml` and `scripts/gitops-validate.sh`, and all touched test and lint suites pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w3-routine/151](../151.md) on 2026-11-29 by `/loopx w3-routine`, originally found by [w3-routine/m676](../m676/README.md) t007's production walk on 2026-11-27 (pin `546d61ac7343`, `bex-canary`, a paid 16 clone upgraded to 18.7, disposable: `pg_stat_statements` stayed at 1.10 where 18's default is 1.12, and the guided page's logs ended asking the user to run `update_extensions.sql` in PGDATA).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render's guided upgrade page (`docs/render-artifacts/postgres-version-upgrade.md`) lists "each extension updated with `ALTER EXTENSION UPDATE`" among its upgrade changes, and ADR018 has no user sign-off to diverge.
- **Expected outcome:** in-place Postgres major upgrades leave installed extensions on the target major's versions automatically as on Render, replace unreachable PGDATA instructions with real extension-update execution and actionable error logs, and align the guided page and parity ledger.
- **Why now:** w3-routine/m676 shipped the guided upgrade page and w3-routine/m702 made every source major 13–17 upgrade to 18 cleanly, leaving extension updates as the remaining unsigned divergence observed in production. Triage confirmed `lego/operator` is DB-free (no `pgx`/`database/sql`, no `pods/exec`, no `enableSuperuserAccess`), whereas production already runs bex's patched CloudNativePG 1.30.1 image (`deploy/cnpg-operator/`, `w21/m606`), whose instance manager runs inside the primary pod as superuser with PGDATA access; updating it plus wiring Alloy (`deploy/gitops/base/log-shipper.yaml`), `datastorelogs`, dashboard locales, and a live local 16 → 18 proof spans ~6h across multiple tasks and belongs in a milestone.
- **Render parity task included:** touches user-facing upgrade logs, post-upgrade SQL extension state, and the dashboard's `/version-upgrade` guided page across eight locales.
