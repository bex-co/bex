# w5 · m1155 — A usage read does only the work its fields need, and offers totals per meter

**Worker:** worker5 **Goal:** the phone's usage card stops costing a Stripe read and name lookups it never shows. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add `totals` to the GraphQL usage summary](t001.md) | 1h | — |
| t002 | [Compute names, cost and Stripe billing only when selected](t002.md) | 2h | t001 |
| t003 | [Render parity](t003.md) | 30m | t001, t002 |
| t004 | [Simplify](t004.md) | 30m | t003 |
| t005 | [Test coverage](t005.md) | 45m | t004 |
| t006 | [Closeout](t006.md) | 15m | t005 |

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
