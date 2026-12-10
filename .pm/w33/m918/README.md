# w33 · m918 — Adding the other half of a domain the service already serves leaves that domain alone

**Worker:** worker33 **Goal:** adding a custom domain never turns the service's existing, directly served `www`/apex partner into a redirect, so deleting the new domain later never deletes the old one with it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Pairing leaves a partner the service already serves untouched | 45m | — |
| [t002](t002.md) | Find and repair the rows the bug already rewrote | 60m | t001 |
| [t003](t003.md) | Replay the definition of done on production | 30m | t002 |
| [t004](t004.md) | Render parity | 15m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Seven tasks, 205m (3h25m).

## Definition of done

- A service that serves `www.foo.com` directly, with no `foo.com`, adds `foo.com`. `www.foo.com` keeps `redirectForName: ""` on REST, GraphQL, MCP and the dashboard. The REST add answers a one-element `201` array, MCP `add_custom_domain` returns no `pairedDomain`, and the dashboard shows both as served directly.
- Deleting `foo.com` afterwards leaves `www.foo.com` in place, serving.
- The count of production rows the bug had rewritten, and how many were repaired, is recorded in this README.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/335](source.md), from `/qa-find-bugs-mcp w31` 2026-11-30, transferred by `/pm-brainstorm one aspect render parity aspect for w33` (custom domains), item 2, 2026-12-09.
  - Reproduced on `e4f90afd1d` with the in-memory claim store. A service adds `www.foo.com`, deletes the auto-added `foo.com`, then adds `foo.com` again: `www.foo.com`'s `redirectForName` becomes `"foo.com"`, and deleting `foo.com` deletes `www.foo.com` too.
  - Cause: `addDomainPair` pairs whenever the primary host is new, and `addOne` (both the store-managed and the storeless path in `lego/backend/internal/apps/domains.go`) short-circuits only when the existing row's redirect already equals the requested one. `""` differs from `"foo.com"`, so the row is rewritten through `AddDomainClaim`'s `UPDATE` or `setHostRedirect`.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Render adds the partner as a new redirect when it adds a domain ([custom-domains](https://render.com/docs/custom-domains), read 2026-12-09); it documents nothing that rewrites a domain the service already has. bex's own rule says re-adding a host "never resurrects a sibling the tenant deliberately deleted" (`AddDomain`'s comment); a domain the tenant serves deserves the same care. See the [custom-domains ledger row](../../../docs/ADR018/custom-domains.md) and [pairing evidence](../../../docs/render-artifacts/custom-domain-pairing.md).
- **Expected outcome:** a customer's live domain is never silently turned into a redirect, nor deleted along with a domain added later.
- **Why now:** this path loses a live customer domain without warning. It follows m909, which changes the same pairing code.
- **Render parity:** included, because REST, GraphQL, MCP and the dashboard all show the pair.
