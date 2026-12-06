# w8-routine · m74 — Preserve Blueprint host-reference origins and target checks

**Worker:** worker8 **Goal:** each host reference is checked against its actual target and every refusal identifies its own authored field before apply writes. **Status:** done — all seven tasks; deployed acceptance and exact cleanup in sweep339

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Preserve authored host-reference origins | 35m | — — **DONE 2026-10-15** |
| [t002](done/t002.md) | Validate existing host target type and addressability | 40m | t001 — **DONE 2026-10-15** |
| [t003](done/t003.md) | Audit shared consumers and pre-write behavior | 25m | t002 — **DONE 2026-10-15** |
| [t004](done/t004.md) | Render parity | 20m | t003 — **DONE 2026-10-15** |
| [t005](done/t005.md) | Simplify | 10m | t004 — **DONE 2026-10-15** |
| [t006](done/t006.md) | Meaningful regression coverage | 35m | t004 — **DONE 2026-10-15** |
| [t007](done/t007.md) | Live closeout — **DONE 2026-10-16** | 20m | t005, t006 |

## Definition of done

- All nine314 origin documents return the correct authored paths/line/column through published Bex and unchanged Render; six previous mislocations are fixed and three controls keep their decisions. Preserve one error per actual reference and original messages/order.
- Fresh own Free static/web targets reproduce all eight316 documents after deployment: four invalid existing-target cases now refuse with their exact origin/type field, four controls retain results, and native/API validation errors agree. Current evidence:28 native calls/14 false accepts and14 controls.
- Shared source tests cover all effective target kinds, reference spellings/defaults/declared precedence, validation/apply/generation/disconnect/sync, repeated keys/targets, DB/KV/pooler and earlier051/081/096/100/126/206 behavior. Invalid existing-target applies return400 before any write. Appropriate module/API checks, lint and simplify pass.
- Existing REST/GraphQL/MCP/dashboard/native error envelopes/locations and valid web/private hosts remain consistent; actual live scope and any unverified external parity are explicit.
- All owned parents/children/configs/processes are cleaned with baseline/quota preserved. Every task and observable acceptance holds before moving tasks/milestone to done; code shipping alone is insufficient.

## Source + Goal linkage

- **Source:** promoted unshipped w8-routine/110 from functional CLI sweep314 ([preserved note](110.md), [31 native receipts](../../evidence/110/README.md)) plus sweep316's [existing-target finding](finding-targets.md) and [native/source evidence](evidence/cli-sweep316/README.md),2026-10-15 UTC.
- **Goal linkage:** ADR008 dependable hosting, ADR018 unchanged CLI compatibility, ADR041 internal service addresses and ADR049 actionable Blueprint diagnostics.
- **Expected outcome:** validation and apply reject invalid existing targets before writes, and each error identifies its actual caller occurrence.
- **Why now:**314 loses origin and316 loses supplied/actual target metadata in the same hostRef/unknownServiceReferences path. Separate implementation tasks within one coordinated change avoid parallel incompatible rewrites; original evidence and done-neighbor behavior remain preserved.
- **Sizing:**185m/seven tasks; two distinct bugs plus shared pre-write/surface validation exceed the prior55m inbox scope. Number110 is retained as110.md within this milestone and is not reused.
- **Render parity included:** shared public validation/apply/preview surfaces and dashboard errors change. Existing host-only workspace references are a Bex extension to preserve within its documented addressability/type contract; authenticated Render hosting is unverified.

The original314/316 diagnostics establish the historical failures. Implementation a83eb72ad and the deployed acceptance below complete this repair; QA supplies no product implementation or platform deployment.

## Closed 2026-10-16 — sweep339

[Complete replay and cleanup](evidence/cli-sweep339/README.md): all seventeen documents/51 native calls pass exact decisions, paths and independent authored line/column checks. Eight unchanged-wire replays and34 GraphQL/MCP comparisons pass. Both fresh Free target services reach Live/HTTP200 with exact markers; both parents/two children are absent with baseline/quota retained. Nine maintained tests/80 named events pass, with existing full-suite/lint/simplify records in completed tasks. Browser interaction, production apply/sync and resolved-host connections remain explicit live limits.
