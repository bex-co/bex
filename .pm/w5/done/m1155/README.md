# w5 · m1155 — A usage read does only the work its fields need, and offers totals per meter

**Worker:** worker5 **Goal:** the phone's usage card stops costing a Stripe read and name lookups it never shows. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add `totals` to the GraphQL usage summary](done/t001.md) — **DONE** | 1h | — |
| t002 | [Compute names, cost and Stripe billing only when selected](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [Render parity](done/t003.md) — **DONE** | 30m | t001, t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 45m | t004 |
| t006 | [Closeout](done/t006.md) — **DONE** | 15m | t005 |

## Definition of done

- GraphQL `usage.totals` equals the sum of the rows for every meter kind.
- The selection the shipped app sends makes no Stripe call and no app or datastore list.
- The dashboard's usage page gets the same answer as before.
- Access rules and the audit record are unchanged.

## Source + Goal linkage

- **Source:** `/pm-brainstorm performance improvement for mobile` (2026-12-21), then an adversarial check by independent agents the same day, which corrected the proposal; the text here is the corrected version. Filed to w5 at the user's request.
- **Goal linkage:** ADR048's usage glance, and less load on bex-api and Stripe.
- **Expected outcome:** each open phone stops causing Stripe reads every minute, on versions already installed too.
- **Why now:** it needs no app release and does not wait for w42-routine; w5/m1154/t005 builds on it.
- **Render parity:** included, because a GraphQL field is added.

## Findings from the check

- A field on the existing summary replaced the proposed separate query, so installed apps gain too.
- Which part of the read dominates server time was not measured.
- Not a duplicate of w34-routine/274, which owns the MCP answer's size and the lookups across workspaces. Leave both to it.

## Evidence (2026-12-21)

The root `usage` resolver reads its selection (`gqlutil.Selects`) and asks `usage.Service.readSummary` for those parts; REST and MCP ask for all of them. Tests are in `lego/backend/internal/usage/selection_test.go`, and each was seen to fail with its safeguard undone.

- **Totals:** `TestUsageTotalsAreTheSumOfEveryResourcesRows` (zero, unbilled and unknown kinds, and `services` still listing every resource).
- **No Stripe call, no list:** `TestUsageReadDoesOnlyTheWorkItsFieldsNeed` counts the work of the installed app's selection and of the `totals` one: the usage rows and the coverage read, nothing else. The full selection does each shared piece once.
- **Same dashboard answer:** `TestUsageFieldReadsTheSameAloneAsInTheFullSelection` and the existing REST, GraphQL and MCP parity tests.
- **Access and audit:** `TestUsageTotalsKeepTheReadsAuthorizationAndAudit`; `TestBillingRevokedMidCacheWindow` holds the uncached check before the Stripe read.
- **Plan failure:** `TestUsagePlanFailureFailsOnlyTheFieldsThatNeedThePlan`. `buildMinutes`, `includedBandwidth` and `agentModel` are non-null, so GraphQL still nulls the whole `usage` for a query that selects one of them.
- **Agent-model credit:** nothing relies on phone polls. The threshold charger reads the credit from Stripe before it charges (`refreshWindow`); a Billing read only records it earlier.
- **Service names:** creation and rename retain them, so a phone's read is not needed to capture them.
- **Parity:** `totals` is GraphQL only, recorded in ADR018 (`bex-ahead-of-render.md`) and ADR023.

## Production check (2026-12-23, `bex-canary`)

- The running bex-api digest matched a pin that contains `d09f6e4cca`.
- `totals` equalled the summed rows for 2026-12 (2,173 resources, 17 kinds) and 2026-11 (3,507 resources, 14 kinds).
- Median of 12 client-side reads: `totals` 455 ms and 1 KB; `services.rows` 555 ms and 186 KB; an empty query 300 ms.
- 38 usage reads made no `invoice_read`.
- Nothing was measured before the change, so this shows no speedup, and the Billing page's Stripe figures were not read.
