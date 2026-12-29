# w6 · m1175 — A Developer sets an unprotected environment's inbound IP rules, as on Render

**Worker:** worker6 **Goal:** only a protected environment is an Admin's to change. In any other one, isolated or not, a Developer sets, narrows and lifts the inbound IP rules, moves resources and deletes the environment, as on Render. Marking an environment protected or network-isolated stays an Admin's. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One definition of an Admin-managed environment, on REST, GraphQL and MCP](t001.md) | 1h15m | — |
| t002 | [The dashboard opens Networking, moves and delete to a Developer there](t002.md) | 45m | t001 |
| t003 | [The records say the new rule, and a release note says how to keep the old gate](t003.md) | 30m | t001, t002 |
| t004 | [Render parity](t004.md) | 20m | t003 |
| t005 | [Simplify](t005.md) | 15m | t004 |
| t006 | [Test coverage](t006.md) | 45m | t004 |
| t007 | [Closeout](t007.md) | 10m | t005, t006 |

## Definition of done

- **A Developer, on REST, GraphQL and MCP:**
  - sets, narrows and lifts the inbound IP rules of an open environment and of a network-isolated one, creates an environment or a project with rules, moves resources in and out, and deletes such an environment;
  - is refused all of it on a protected environment, before anything is written;
  - is refused turning protection or network isolation on or off, anywhere.
- **A Contributor, a Viewer and a Billing member** gain nothing: each is refused every one of these writes, as before.
- **Two writes at once:** a Developer's rule change that lands after an Admin protected the environment, or changed its isolation, is refused and keeps what the Admin saved.
- **One definition** in `lego/backend/internal/core` decides it for every surface, and the wide one (`core.EnvironmentACLBearing`) keeps deciding Blueprint disconnect, the startup placement repair and the credential class.
- **An app connected with OAuth** gains nothing either ([ADR012 § 7](../../../docs/ADR012-auth.md)): it is still refused these writes wherever it was.
- **Dashboard:** a Developer sees the Networking card of an unprotected environment and saves it, and does not see Permissions or Cross-Environment Connections. On a protected environment nothing changes. Checked as a Developer and as an Admin at 1440 px and 390 px on dev-6.
- **Records:** ADR018, ADR032, ADR056 and ADR084 state the rule, and the release note says that protecting the environment brings the old gate back.

## Source + Goal linkage

- **Source:** [w6/241](../done/241.md), from `/pm-brainstorm one aspect of render parity for w6` 2026-12-06. Its option (a), Render's rule, was decided on 2026-12-28 by the `/loopx w6` orchestrator under the user's delegation of that day, and the user was told that it reverses decision D1 of [w4/355](../../w4/done/355.md).
- **Render:** [inbound-ip-rules](https://render.com/docs/inbound-ip-rules) gives an environment's rules to "Admin or Developer\*", "\*Non-protected environments only."; [team-members](https://render.com/docs/team-members) keeps "Designate an environment as protected or network-isolated" for Admins.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a Developer no longer needs an Admin to open or close an unprotected environment's firewall. A workspace that relied on an IP list to keep Developers out protects the environment instead.
- **Why now:** the difference had no sign-off, and the choice that held it back is made.
- **Render parity included:** the change touches REST, GraphQL, MCP and the dashboard.
