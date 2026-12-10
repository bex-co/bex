# w33 · m918 — Adding the other half of a domain the service already serves leaves that domain alone

**Worker:** worker33 **Goal:** adding a custom domain never turns the service's existing, directly served `www`/apex partner into a redirect, so deleting the new domain later never deletes the old one with it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pairing leaves a partner the service already serves untouched — **DONE** | 45m | — |
| [t002](done/t002.md) | Find and repair the rows the bug already rewrote — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Replay the definition of done on production — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Seven tasks, 205m (3h25m).

## Definition of done

- A service that serves `www.foo.com` directly, with no `foo.com`, adds `foo.com`. `www.foo.com` keeps `redirectForName: ""` on REST, GraphQL, MCP and the dashboard. The REST add answers a one-element `201` array, MCP `add_custom_domain` returns no `pairedDomain`, and the dashboard shows both as served directly.
- Deleting `foo.com` afterwards leaves `www.foo.com` in place, serving.
- The count of production rows the bug had rewritten, and how many were repaired, is recorded in this README.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/335](source.md), from `/qa-find-bugs-mcp w31` 2026-11-30, transferred by `/pm-brainstorm one aspect render parity aspect for w33` (custom domains), item 2, 2026-12-09.
  - Reproduced on `e4f90afd1d` with the in-memory claim store. A service adds `www.foo.com`, deletes the auto-added `foo.com`, then adds `foo.com` again: `www.foo.com`'s `redirectForName` becomes `"foo.com"`, and deleting `foo.com` deletes `www.foo.com` too.
  - Cause: `addDomainPair` pairs whenever the primary host is new, and `addOne` (both the store-managed and the storeless path in `lego/backend/internal/apps/domains.go`) short-circuits only when the existing row's redirect already equals the requested one. `""` differs from `"foo.com"`, so the row is rewritten through `AddDomainClaim`'s `UPDATE` or `setHostRedirect`.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render adds the partner as a new redirect when it adds a domain ([custom-domains](https://render.com/docs/custom-domains), read 2026-12-09); it documents nothing that rewrites a domain the service already has. bex's own rule says re-adding a host "never resurrects a sibling the tenant deliberately deleted" (`AddDomain`'s comment); a domain the tenant serves deserves the same care. See the [custom-domains ledger row](../../../../docs/ADR018/custom-domains.md) and [pairing evidence](../../../../docs/render-artifacts/custom-domain-pairing.md).
- **Expected outcome:** a customer's live domain is never silently turned into a redirect, nor deleted along with a domain added later.
- **Why now:** this path loses a live customer domain without warning. It follows m909, which changes the same pairing code.
- **Render parity:** included, because REST, GraphQL, MCP and the dashboard all show the pair.

## Implementation and production replay

The application and store both preserve an existing claim when the second add is automatic. An explicit re-add still clears a generated redirect. A real Postgres test exercises the store guard after a concurrent explicit claim could have appeared. Apps tests cover apex-first and www-first on managed and storeless services, followed by deletion. REST returns only the requested host, MCP sends no `pairedDomain`, and GraphQL continues to read the original as direct. [Pairing evidence](../../../../docs/render-artifacts/custom-domain-pairing.md#what-bex-will-mirror-vs-diverge-on).

The production read-only inventory at 2026-12-10 07:23 UTC found **zero** same-App redirect rows older than their targets, and **zero** with equal timestamps. Zero rows needed repair.

On 2026-12-10, production pin `f1bb378f3af3` contained `31e3304f63`. The replay ran in `bex-canary` as the QA user, with a key minted for the run. It used the disposable Free web service `qa-20261210-m918-bee0c7` (`srv-dcdevo9tffis73eah21g`, disposable) and four pairs under unique `.invalid` names. For each pair, REST added the first half and answered `201` with both names, the partner redirecting to it. REST then deleted the auto-added partner (`204`), and the surface in the table added the partner back.

| Partner added back on | Direction | Answer to the add | The original afterwards on REST / MCP / GraphQL / dashboard | Deleting the re-added half | The original afterwards |
| --- | --- | --- | --- | --- | --- |
| REST | `www` first | `201`, a one-element array | `""` / `""` / `null` / no redirect label | REST `204` | `GET` `200`, direct on REST, MCP and GraphQL |
| MCP `add_custom_domain` | `www` first | the apex, with no `pairedDomain` key | `""` / `""` / `null` / no redirect label | MCP `{"deleted": true}` | the same |
| GraphQL `addCustomDomain` | `www` first | the apex, `redirectForName: null` | `""` / `""` / `null` / no redirect label | GraphQL `true` | the same |
| REST | apex first | `201`, a one-element array | `""` / `""` / `null` / no redirect label | REST `204` | the same |

GraphQL has always encoded a direct domain as `null` (the `redirectForName` resolver in `lego/backend/internal/apps/graphql.go`, since `9005465279`). The dashboard reads either value as direct. Its Settings page listed all eight names without a "Redirects to" or "redirects here" line, and after the deletes it listed the four survivors the same way. The names cannot verify, so every survivor stayed `unverified`: the replay proves each one stayed in place and direct, not that it routed traffic. The fixture was deleted (`204`, then `GET` `404`), the key revoked and the session logged out.

## Unblock record, 2026-12-10

- **Affected:** w33/m918/t003, then t007.
- **Source:** verified evidence. The newest pin on `origin/main` is `chore(deploy): pin platform images to f1bb378f3af3` (`452a68bef8`), and `git merge-base --is-ancestor 31e3304f634c5eb7c4e69c7995402d3d9cf5f07c f1bb378f3af3` succeeds. Production's `bex-api` Deployment has rolled out, and its pods run that pin's operator digest `sha256:180d176f68bc75603b11f68fdf9734e0d20c107a1a4bd33c242504fa8b98380b`.
- **Remaining gates:** none. The `pin must carry` gate has cleared.
- **Next:** t003 replays the definition of done in `bex-canary` as the QA user. t007 closes the milestone if every surface answers as the definition of done says.
