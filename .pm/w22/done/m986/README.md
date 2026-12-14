# w22 · m986 — Render's Python SDK reads every hosting resource of a production workspace

**Worker:** worker22 **Goal:** the unmodified Python SDK's generated REST client (`render.public_api`) pages every list and reads every retrieve that bex serves, over `bex-canary`'s real data on production, and each failure becomes a board item. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A read-only `hosting` leg in `render-sdk-compat.sh`: every list and retrieve of the generated client for a tag bex serves — **DONE** | 1h45m | — |
| [t002](done/t002.md) | Production walk in `bex-canary`; grades in a new § Render SDK (hosting) of the CLI checklist — **DONE** | 1h | t001 |
| [t003](done/t003.md) | File each failure as its own board item, named by operation and JSON path — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

Total: **6 tasks, ~4h10m**.

## Definition of done

1. `bash scripts/render-sdk-compat.sh` with the `hosting` leg enabled calls every list and retrieve operation of `render-sdk==1.14.0`'s generated client whose route bex serves, for the tags `services`, `deploys`, `events`, `environment_groups`, `custom_domains`, `projects_environments`, `postgres`, `key_value`, `registry_credentials`, `webhooks`, `notification_settings`, `workspaces`, `users`, `logs`, `metrics`, `blueprints`, `disks`, `services_routes` and `services_headers`.
   - It pages each list to the end and reads each item's retrieve, the Postgres and Key Value connection info included.
   - It creates and changes nothing.
   - It prints no field value: a failure is the operation, the SDK model, the exception and the JSON path.
2. The production run in `bex-canary` is recorded in `docs/cli-compatibility-checklist.md` § Render SDK (hosting), with each operation graded and the run's date and pin.
3. Every failure has a board item. Failures already owned are cited, not filed again: `list_events` on bex-only types is w22/m984's, and the `runtime`/`env` and Postgres `version` entries are w10/m373's.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 3. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **The harness reads only two areas.** `scripts/render-sdk-compat.sh` walks the SDKs' sandbox methods and the audit-log lists. The Python SDK's generated client (`render/public_api/api/`) has 35 tags. Its models parse strictly: a required key that is missing raises `KeyError`, and an enum value outside the SDK's list raises `ValueError`.
  - **Offline probes with `render-sdk==1.14.0`:**
    - `ServiceWithCursor.from_dict` raises `KeyError: 'env'` on a service with no `runtime`/`env`/`envSpecificDetails`.
    - `PostgresWithCursor.from_dict` raises `KeyError: 'version'` on a database that has no `version` yet.
    - Service events raise `ValueError` (w22/m984).
  - **Production holds states fixtures do not.** w22/m903 found 850 docs-only audit rows in `bex-canary`'s 90-day log that no test fixture had produced.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). The unmodified SDK is a client to verify, as the CLI is ([`DO_NOT_DO.md`](../../DO_NOT_DO.md); [ADR104 D9](../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** a per-operation grade of the SDK's hosting reads against real bex data, and a board item for each one that fails.
- **Why now:** the SDK ships weekly, and w22/m904 will flag each release. A baseline taken now makes each later failure a diff against known grades rather than a fresh survey.
  - This milestone needs no `lego/backend` change, so it ships while the shared colima VM is short of space.
  - It can run before w22/m984 lands: `list_events` on bex-only types is then an expected, owned failure.
- **Render parity task omitted:** this milestone changes the harness and the ledger, and no REST, GraphQL, MCP or UI surface. Each failure it finds is its own item and carries its own parity check.

## Outcome (2026-12-11)

Done. `SDK_COMPAT_HOSTING=1 bash scripts/render-sdk-compat.sh` reads every hosting resource of a workspace with `render-sdk==1.14.0`'s generated client: 76 list and retrieve operations in 19 tags. It prints a grade per operation and no field value.

- **Production, 2026-12-11, pin `74e0dd66cd07`, `bex-canary`:** 47 passed, 5 failed and 24 had nothing to read. dev-10 covered five of those.
- **Where each failure went:** [checklist § Render SDK (hosting)](../../../docs/cli-compatibility-checklist.md#render-sdk-hosting).
  - The event enums: w22/m984.
  - The routes and headers `400` on a web service: [w22/075](../../blocked/075.md).
  - Datastore log label values: [w22/076](../../blocked/076.md).
  - The env group list's `KeyError: 'id'`: graded as on Render (w6/m32 t001).
- **Not reached:** `bex-canary` holds no Postgres, webhook, Blueprint, disk, custom domain or secret file, so 19 reads have no grade yet. dev-10 did not fill the gap: a Postgres would pull its image onto the shared Docker VM, which is nearly full, and a webhook needs a Pro workspace.
