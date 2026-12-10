# w33 · m909 — A pending custom domain reserves its www/apex partner, as a verified one does

**Worker:** worker33 **Goal:** no other service, in any workspace, can add the `www`/apex partner of a custom domain another service holds, whether that domain is verified or still waiting for DNS. **Status:** blocked

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A new claim is refused when another App holds its www/apex partner, pending or verified — **DONE** | 60m | — |
| [t002](done/t002.md) | Verification never makes both halves of a split pair live — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Count the pairs production already splits across two Apps — **DONE** | 30m | t001 |
| [t004](t004.md) | Replay the definition of done on production — **BLOCKED** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Eight tasks, 255m (4h15m).

## Definition of done

- Service A holds an unverified `foo.com` without its `www.foo.com`. Service B adding `www.foo.com` then gets `409` `CUSTOM_DOMAIN_IN_USE` ("this domain already exists on another site"), the answer a verified `foo.com` already gives. This holds on REST, GraphQL, MCP and the dashboard's Add Custom Domain dialog, for B in A's workspace and in another workspace, apex-first and `www`-first.
- Once A's claim has been unverified for 48 hours, it no longer blocks B, as the same-host rule already works.
- A service create and a Blueprint sync that declare the partner keep refusing it, as they do today.
- The count of pairs production already splits across two Apps is recorded in this README, with hashed names.

Production inventory at 2026-12-10 06:41 UTC found **0 split www/apex pairs** in the control-plane domains table, counting pending and verified rows. The read-only join returned zero candidate pairs, so no host identifiers were returned or recorded.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/302](source.md), from `/qa-find-bugs-mcp w31` 2026-11-29, transferred by `/pm-brainstorm one aspect render parity aspect for w33` (custom domains), item 1, 2026-12-09.
  - Reproduced on `e4f90afd1d` with the in-memory claim store in `lego/backend/internal/apps/domains_test.go`. Service A adds `foo.com` and deletes its auto-added `www.foo.com`; service B's `AddDomain("www.foo.com")` then succeeds, leaving two pending claims split across the two services. With A's `foo.com` verified, the same add is refused as a conflict.
  - Cause: `hostClaimedElsewhere` (`lego/backend/internal/apps/domains.go`) indexes only the hosts on App CRs (`listHostClaims`), which carry verified claims alone. `PGStore.AddDomainClaim` (`lego/backend/internal/store/store.go`) checks only the exact host.
  - A service create and a Blueprint sync already refuse the partner: pairing adds it to the set `DomainHostsClaimed` checks. The direct add verb is the gap.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render pairs `www` and apex on add ([custom-domains](https://render.com/docs/custom-domains), read 2026-12-09), and bex's pairing record holds that the partner is claimed the moment the pair is created ([custom-domain-pairing.md](../../../../docs/render-artifacts/custom-domain-pairing.md), w6/m23 t004). The [custom-domains ledger row](../../../../docs/ADR018/custom-domains.md) says global uniqueness covers both states.
- **Expected outcome:** a pending domain and its partner stay with one service. Nobody can take the partner while the owner's DNS is still propagating.
- **Why now:** this is a cross-tenant reservation gap that still reproduces on `main`. m910 changes the same pairing code next.
- **Render parity:** included, because the refusal reaches REST, GraphQL, MCP and the dashboard.

## Implementation and remaining replay

The claim transaction holds the same lock for both names in a pair. It rejects a verified or unexpired pending partner belonging to a different App. An expired pending partner is ignored. Promotion uses the same lock and preserves the losing half of a legacy split as pending, with a verification reason that names no other service.

Source tests cover both directions, both workspace cases, an expired claim, concurrent admissions, same-App pairing, legacy split promotion and the create and Blueprint safeguards. REST, GraphQL and MCP contract checks and 64 dashboard domain tests pass. Restoring the old fake store checks reproduced an accepted add and a second successful verification. [Render parity evidence](../../../../docs/ADR018/custom-domains.md).

The production replay for t004 waits for a platform pin carrying `15b07c6f0d3f0ea4ec07c0f316f19d9918dfdd4a`. Closeout follows the replay.
