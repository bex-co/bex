# w22 · m1213 — A demoted member loses secret values and billing reads at once, not up to 30 seconds later

**Worker:** worker22 **Goal:** `can_view_sensitive` and `can_view_billing` ask OpenFGA uncached, as every write relation has since `c52b4835bd`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Check sensitive and billing reads uncached at the central gate — **DONE** | 45m | — |
| [t002](done/t002.md) | Measure and pin the cost on S3 object reads — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Replace the two cached probes that act as gates — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Judge an image and its host before reading a registry password — **DONE** | 30m | — |
| [t005](done/t005.md) | Answer an unknown attach action with 400, and close the settled notes — **DONE** | 25m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~4h05m**.

## Definition of done

1. With a cached allow and an authoritative deny, `Authorize`, `AuthorizeApp`, `AuthorizeWorkspace` and `AuthorizeOnScoped` refuse both relations; `can_view` and `can_view_logs` still use the cache.
2. An allowed read writes no audit row it did not write before, and `CanDecisionOn` stays cached.
3. An S3 object GET makes exactly one OpenFGA check, answers 503 when OpenFGA is down, and its added latency is recorded in ADR112.
4. ADR064 states the new rule.

## Result (2026-12-22)

1. **Both reads are refused on a cached allow, at every gate.** `core.freshRelations` is the write relations plus `can_view_sensitive` and `can_view_billing`, and `Base.checkAuthzFor` decides from it in `authorizeAndRecord`, `AuthorizeOnScoped` and the cross-workspace check behind `AuthorizeLabeled`. `core/fresh_relations_test.go` refuses both relations on `Authorize`, `AuthorizeApp`, `AuthorizeWorkspace`, `AuthorizeOnScoped` and `AuthorizeLabeled` with a cached allow and an authoritative deny, and `can_view`, `can_view_logs` and `can_view_activity` stay cached (t001).
2. **No new audit row, and `CanDecisionOn` stays cached.** An allowed sensitive or billing read writes no row and a refused one its denial; `CanDecisionOn` makes one cached check. The two probes that decide an action, the gh binding and the spend figures, ask `HoldsFresh` instead (t003).
3. **An S3 object GET makes one uncached check and answers 503 when OpenFGA is down.** Pinned in `s3gw/fresh_test.go`, with w34-routine/214's S3 half (no Wasabi request on a stale allow). Production's checks take 2.4 ms at the median and under 10 ms at p95, and production served no S3 GET in the four days measured; recorded in ADR112 D6 (t002).
4. **ADR064 §5 states the rule** (amended 2026-12-22), and ADR024's statements of the read window follow it.

Closed by t005: w34-routine/215, 257 and 259 (fixed), 234, 241 and 267 (not reproducible). t004's code was w34-routine/212's.

## What verification found (2026-12-21)

- The proposal assumed writes ride the cache. They do not: `core/base.go:1185` and `:1102` send every relation in `writeRelations` (`core/audit.go:1861`) through `checkAuthzFresh`. Only the two read relations remain.
- [ADR064](../../../../docs/ADR064-security-review-round10.md) section 5 chose "read relations retain the positive cache" explicitly, so this amends it. The reason it gives for the write half, that omission is the recurring failure, holds here: these verbs miss the explicit check today.
- Cached today: `agentsessions/terminal.go:88`, `api/objects_render.go:126`, `s3gw/router.go:103`, `handlers_object.go:401`, `apps/blueprint_generate.go:148`, `envgroups/service.go:473`, `secrets/files.go:86`, `billing/service.go:149`, `billing/billing_info.go:110`, `workspaces/billing_email.go:73`, `workspaces/pipeline.go:68`. t001 confirms each.
- Two probes act as gates on a cached answer through `CanDecisionOn`: `agentsessions/githubcli.go:99`, a mutation, and `agentsessions/spend.go:209`.
- Cost: one OpenFGA check per S3 object GET, and one per selected resource in a generated Blueprint. Neither is measured. In an OpenFGA outage these reads lose at most 30 s of grace.
- w34-routine/234, 241 and 267 do not reproduce, and neither do the freshness halves of 258 and 264.
- The explicit `AuthorizeFresh*` calls stay: about 60 of 97 do work the opening gate does not, and ADR064 keeps the rest as defense in depth.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 1, checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** tenant isolation and prompt revocation ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** removing someone's access stops their next secret reveal, export or invoice read.
- **Why now:** five open notes report verbs that forgot the same explicit call, and one central rule closes them and the next ones.
- **Render parity:** included, small: only who is refused changes; two tasks change error answers.
