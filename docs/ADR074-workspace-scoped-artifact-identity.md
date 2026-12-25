# ADR074: workspace-scoped registry and static-prefix identity

**Status:** Accepted (w2/m75); the migration of existing artifacts finished on 2026-10-29 and its code was deleted on 2026-12-25 (w27/m1140, commit `53700fc778`) · **Date:** 2026-08-18

Numbered ADR074 to resolve the collision with [ADR073-security-review-round15](ADR073-security-review-round15.md), which landed on `main` while this was in flight.

Closes the code half of [ADR055](ADR055-security-review-round4.md) F2/F3: workspace-local `App.Name` must not be a global identity at the two remaining shared sinks (Zot repositories/users/ACLs, static-site S3 prefixes). Production's existing artifacts were moved under a runbook of their own ([registry-static-identity-migration](runbooks/registry-static-identity-migration.md)).

## Decision

Every App that carries the `app.bex.co/workspace` label (`tea-<xid>`, [ADR020](ADR020-identifiers.md)) mints **workspace-scoped** identities. An App without the label, as an operator without the control plane runs, keeps the bare-name identities byte-identically.

The Go derivation lives in **one** place: `lego/operator/internal/identity`. Build, registry, publish, static-server and finalizer purge all consume it. Call sites must not concatenate `app.Name` into a repo, username, Secret name, or object-key prefix.

## Formats

Workspace id `W` is the `app.bex.co/workspace` label (`tea-` + 20-char xid, DNS-1123). App name `A` is `metadata.name` (already a Kubernetes name). An empty `W` selects the bare-name column.

| Identity | Bare name (no workspace label) | Workspace-scoped |
| --- | --- | --- |
| OCI repository | `A` | `W/A` |
| Image tag | `gen-N` (unchanged) | `gen-N` (unchanged) |
| Image reference | `<registry>/A:gen-N` | `<registry>/W/A:gen-N` |
| Zot htpasswd user | `app-A` | `app-W-A` |
| Pull Secret | `reg-pull-A` | `reg-pull-W-A` |
| Static object prefix | `A/<revision>/` | `W/A/<revision>/` |
| Build-cache repo (w7/m86, renamed w5/m135) | `A_cache` | `W/A_cache` |

`CacheRepo` appends `_cache` to the **last path component** (`identity.Repo()+"_cache"`), so a workspace-scoped cache is `tea-…/hello_cache` and not a third path segment. It was `-cache` until w5/m135, which made it the image repository of any App named `<name>-cache`. No DNS-1123 label contains `_`. w7/m86 consumes this helper; this ADR does not mint cache repositories.

### Length and charset

- `W` and `A` are DNS-1123 labels (lowercase alphanumeric + hyphen). The OCI distribution name grammar accepts each as a path component; `/` is the repository separator.
- Kubernetes Secret names are DNS subdomains, max 253. `reg-pull-` + `W` + `-` + `A` is 9+24+1+|A|. If that exceeds 253, the helper truncates to a stable `prefix-<12-hex>` binding the full identity tuple (same pattern as build Job names). Htpasswd usernames have no Kubernetes cap; they use the untruncated `app-W-A` form (colon is illegal in the username and is not generated).
- An App whose workspace label is empty **always** uses the bare-name column.
- **Accepted residual — htpasswd username join.** `app-W-A` concatenates with `-`. A hand-applied CR whose `metadata.name` is literally `<ws>-<name>` can mint the same username as a labeled App `name` in workspace `ws`. The OCI repo path uses `/` and is unambiguous. This is the same threat class this ADR already scopes to hand-applied CRs (store-managed names are `<ws>-<name>`). Do not change the join without a user-migration.

## Which prefix a static site is served from

A revision prefix is immutable. The static-server does **not** probe S3 twice. `App.status.staticPrefix` records the prefix the current `activeRevision` was published under. When unset (a site published before the field existed), the resolver serves the bare `A/<revision>/` (`identity.ServedStaticPrefix`). A new publish writes the App's own prefix into status and serves from it. Reconcile of an already-active revision **must not** invent a prefix: a labeled App whose objects still live at `A/<rev>/` keeps `status.staticPrefix` empty until a publish records the new location.

A labeled App has no access to the bare-name repository `A`, which an unlabeled App of the same name owns (`TestEnsureCredsForPreservesUnlabeledSiblingACL`).

## Moving the existing artifacts (finished)

Between w2/m75 and 2026-10-29 the artifacts published under the bare names were copied to the workspace-scoped ones with `registry-migrate`: copy and verify each tag and object, then mark the App with the annotation `app.bex.co/identity-tombstone`. Meanwhile the operator could grant a labeled App read access to its old repository (dual-read, `BEX_REGISTRY_DUAL_READ`). The old repositories and objects were deleted on 2026-10-29 (w2/035). On 2026-12-25 every production App had a workspace label, none carried the annotation and dual-read was off, so the tool, the grant and the tombstones were deleted. Commit `1528a8dd18` still has them, and this record as it described them.

## Why workspace id, not App UID

ADR055's sketch mentioned UID-scoped repos. The workspace id is the tenant boundary ([ADR043](ADR043-tenant-namespace-isolation.md), [ADR020](ADR020-identifiers.md)), already on every store-projected App, DNS-safe, and stable across an App's lifetime. UID in the path would churn the repo on every recreate and is already the **ownership** key (`app.bex.co/app-uid`) on build-namespace objects. The collision class is two tenants with the same `metadata.name`; scoping by workspace is necessary and sufficient. Store-managed CR names are already `<ws>-<name>` ([ADR067](ADR067-security-review-round12.md) finding 1) — the scheme still applies so hand-applied / never-renamed CRs cannot collide at the sink.

## Consequences

- New labeled Apps are isolated at both sinks immediately.
- Running unlabeled artifacts keep working.
- w7/m86 `-cache` repos are born workspace-scoped instead of doubling the migration surface.
- F2/F3 closed on 2026-10-29, when the runbook's phase 4 ran.
