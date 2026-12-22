# w6 · m815 — In a protected environment only an Admin changes a service's inbound IP rules or the environment itself, as on Render

**Worker:** worker6 **Goal:** a Developer is refused when changing a web service's or static site's inbound IP rules, or renaming or otherwise modifying an environment, inside a protected environment, as Render reserves both to Admins. Unprotected environments and Blueprint syncs are unchanged. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A change to a service's inbound IP rules in a protected environment needs an Admin](done/t001.md) — **DONE** | 1h15m | — |
| t002 | [Renaming or modifying a protected environment needs an Admin](done/t002.md) — **DONE** | 45m | — |
| t003 | [Render parity](done/t003.md) — **DONE** | 20m | t001, t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 45m | t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 10m | t004, t005 |

## Definition of done

- **Service IP rules in a protected environment:** a Developer who changes them is refused with `PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` before anything is written.
  - The refusal is the same on REST `PATCH /v1/services/{id}`, GraphQL `setServiceIpAllowList` and MCP `update_service`.
  - An Admin's change, a Developer's change in an unprotected environment, a re-send of the unchanged rules, and a Blueprint sync all still apply.
- **Environment name in a protected environment:** a Developer who changes it is refused the same way, on REST `PATCH /v1/environments/{id}`, GraphQL `renameEnvironment`/`updateEnvironment` and MCP. A patch that re-sends the same name still succeeds (Render's Terraform provider sends it on every update, w9-routine/106).
- **Dashboard:** the service Networking panel and the environment Name card are disabled for a non-Admin in a protected environment, with the reason shown.
- **Tests:** backend tests against the real authorization model (the suite `scripts/ship-gates.sh` runs with `BEX_TEST_REQUIRE_DEPS=1`) cover each refusal and each allowed case.
- **Records:** ADR032's list of Admin-only actions and the ADR018 rows for Projects and inbound IP rules name both rules.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-06 (roles and protected environments). An independent verification agent confirmed both gaps the same day at `64c78f4830`; its scope refinements are in t001 and t002.
- **Render** (read 2026-12-06):
  - [inbound-ip-rules § Permissions](https://render.com/docs/inbound-ip-rules): "Service | Admin or Developer\* | Scale or Enterprise", "\*Non-protected environments only."
  - [team-members](https://render.com/docs/team-members): "Modify/delete environments": Developer "Non-protected environments only."
  - Render's [projects](https://render.com/docs/projects) page lists only datastore IP rules among a protected environment's Admin-only actions. bex built its list from that page, which is how both rules were missed.
- **bex today:**
  - `SetIPAllowList` (`lego/backend/internal/apps/service.go:6549`) checks only `can_create`. Every path reaches it: the PATCH row (`settings.go:596-608`, REST and MCP `update_service`, `mcp.go:1086`) and GraphQL (`graphql.go:2165`).
  - No `requireUnprotected` call in `internal/apps` passes `core.VerbChangeAccessControl`. Its comment (`core/confirmation.go:103`) scopes it to Postgres and Key Value.
  - `Rename` (`lego/backend/internal/environments/service.go:932-953`) and a rename-only `Update` (comment at ~994-998) stay `can_create`, while delete and the access settings are already Admin-only on a protected environment (`authorizeACLBearingMutation`, `service.go:1332`).
  - `model.fga:92` gives `can_create` to developer and admin, with no protection condition.
  - Tests: `acl_test.go:279-287` renames only an unprotected environment, and `api/protected_admin_transport_test.go:76` covers datastores only.
  - Nothing in ADR018 or ADR032 signs off either difference, and no board item owns them.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and protected environments' purpose of keeping destructive changes to Admins (ADR032).
- **Expected outcome:** in a protected (production) environment, a Developer can no longer open or close a service's inbound firewall or relabel the environment, as on Render.
- **Why now:** both are access-control gaps in the feature meant to guard production, and the dashboard and API currently offer them to Developers.
- **Render parity included:** the change touches REST, GraphQL, MCP and the dashboard.
- **Related:** w6/241 (parked) is the other half of Render's table: Developers setting an *unprotected* environment's IP rules, which waits on the user's decision about w4/355 D1. This milestone does not change it.
