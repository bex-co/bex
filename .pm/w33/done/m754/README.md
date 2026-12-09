# w33 · m754 — Close the last two unmapped Render audit-log events (`ChangeWorkspaceDeployHandlingEvent` and `UpdateOrgPaymentMethodEvent`)

**Worker:** worker33 **Goal:** map `workspaces.SetOverlappingDeployPolicy` to Render's `ChangeWorkspaceDeployHandlingEvent` (fixing its false-success audit on invalid input), record Render's `UpdateOrgPaymentMethodEvent` in the organization audit log on primary-workspace payment-method updates, and enforce an exhaustive 87-value OpenAPI `auditLog.event` guard. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Defer-audit `workspaces.SetOverlappingDeployPolicy`, map it to Render's `ChangeWorkspaceDeployHandlingEvent` with policy metadata, and add it to `renderWorkspaceEvents` — **DONE** | 45m | — |
| [t002](done/t002.md) | Emit Render's `UpdateOrgPaymentMethodEvent` into the organization audit log on primary-workspace Checkout/Stripe Portal updates and pin all 72/72 implemented Render `auditLog.event` values — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

Total: **6 tasks, about 3h20m**.

## Definition of done

1. Changing a workspace's Overlapping Deploy Policy (`wait` ↔ `override`) records one allowed audit row only after validation and persistence succeed, projecting as `ChangeWorkspaceDeployHandlingEvent` on `GET /v1/owners/{ownerId}/audit-logs`, GraphQL `auditLogs`, and CSV export; an invalid policy value returns 400 and writes no allowed audit row.
2. Completing a payment-method Checkout session or Stripe Billing Portal default-card update on an organization's primary workspace records `UpdateOrgPaymentMethodEvent` in the organization audit log (`GET /v1/organizations/{orgId}/audit-logs` and GraphQL `organizationAuditLogs`) alongside the workspace log row, attributed to the acting member (or `system` when unattributed).
3. An exhaustive guard test in `internal/audit` asserts that every value of Render's 87-value pinned OpenAPI `auditLog.event` enum is either mapped in `renderEvents` (72/72 implemented) or explicitly accounted for by eleven documented non-goals or four gaps awaiting disposition in w4/746 and w7/071, so future OpenAPI refreshes cannot leave an implemented feature unmapped.
4. `cd lego/backend && go test ./...` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` exhaustive diff (2026-11-23) of all 87 `auditLog.event` values in `lego/backend/internal/api/openapi/render-public-api-1.json` against `lego/backend/internal/audit/service.go` and `lego/backend/internal/workspaces/deploy_policy.go:95-118`, filed via `/pm them to w33`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and audit-log inventory completeness ([ADR018](../../../../docs/ADR018/identity-workspaces-account.md#L22), [ADR115](../../../../docs/ADR115-organizations.md)).
- **Expected outcome:** 100% of implemented Render audit-log event names (72/72) conform to Render's OpenAPI enum across workspace and organization audit logs, and invalid deploy-policy requests stop creating false-success audit rows.
- **Why now:** Both features (`w4/653` overlapping deploy policy, `w7/m464` organizations) are already live in production, leaving only these two missed mappings (and a real false-success audit bug on `SetOverlappingDeployPolicy`) separating bex from 100% audit-enum parity.
- **Render parity task included:** Aligns REST, GraphQL, and CSV audit log event names across workspace and organization audit logs with Render's 87-value OpenAPI enum.
