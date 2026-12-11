# w36 · m982 — Key Value setting changes obey billing enforcement and protected environments, as Postgres's do

**Worker:** worker36 **Goal:** A billing-enforced workspace cannot change a Key Value's network, eviction, persistence or authentication settings, and a non-Admin cannot enable internal authentication in a protected environment, as already holds for Postgres. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Every Key Value setting change passes the billing gate, not only a plan change](t001.md) | 30m | — |
| t002 | [Enabling internal auth in a protected environment is Admin-only](t002.md) | 25m | — |
| t003 | [Live check on dev-36](t003.md) | 30m | t001, t002 |
| t004 | [Render parity](t004.md) | 20m | t003 |
| t005 | [Simplify](t005.md) | 15m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

1. On `dev-36`, in a billing-enforced workspace, a Key Value `ipAllowList`, `public`, `maxmemoryPolicy` or `persistenceMode` change, and enabling internal auth, each answer `409 BILLING_ENFORCED` on REST, GraphQL and MCP, and nothing changes.
2. A Developer enabling internal auth on a Key Value in a protected environment gets `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED`; an Admin succeeds.
3. `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 3: Managed Key Value), 2026-12-10, filed to w36 at the user's request, item 2, verified against `origin/main@bf34fb3ac4` the same day. Absorbs w34-routine/362 and what remains of w34-routine/114 (its `requireUnprotected` slice; [w37/m947](../../w37/blocked/m947/README.md) took its audit slice and [w36/m843](../done/m843/README.md) its Postgres verbs). Each carries a 2026-12-10 scope note.
- **Verified in code:** `keyvalue.Service.updateKeyValue` (`lego/backend/internal/keyvalue/service.go:1509`) checks billing only through `RequirePlanBilling` on a plan change, while Postgres's `checkUpdateFields` (`postgres/service.go:2192`) runs `RequireBillingMutation` on every non-plan change (`:2227`, w36/m842 t003). `EnableInternalAuth` (`keyvalue/service.go:936`) calls neither `RequireBillingMutation` nor `requireUnprotected` (`keyvalue/protection.go:57`), which Key Value's delete, suspend, resume, update and connection-info reads all call.
- **Render:** Protected environments: w4/m127 settled, under Render parity, that protection covers datastore setting changes ("durability and eviction changes on a datastore"), and w4/m594 that datastore passwords are Admin-only there. Internal auth decides whether a password is required, so it falls under the same rule. That is a recommendation under ADR008; Render's docs do not list internal auth by name. Billing enforcement is bex's rule ([ADR030](../../../docs/ADR030-pricing.md)), applied to both datastores alike; Render's answer for a delinquent workspace's datastore edits is unverified.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR032](../../../docs/ADR032-environments.md) protected environments; ADR030 billing enforcement.
- **Expected outcome:** A delinquent workspace can no longer open a Key Value's external endpoint or start persistence, and a protected environment's Key Value authentication changes only by an Admin's hand.
- **Why now:** Postgres got these gates on 2026-12-07 (w36/m842); Key Value is the remaining datastore without them, and opening `public` starts metered egress in a workspace that is already not paying.
- **Render parity:** Included: REST, GraphQL and MCP Key Value writes, and the dashboard's Key Value settings.
