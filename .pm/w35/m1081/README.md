# w35 · m1081 — Changing Root Directory opens Render's Verify Settings dialog and saves its fields together

**Worker:** worker35 **Goal:** a Root Directory change on a service's or build source's Settings asks the owner to verify the commands and paths that run relative to it, and saves them all with one deploy, as Render's dashboard does **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | One GraphQL write for Root Directory and the fields that depend on it | 60m | — |
| [t002](t002.md) | Render's Verify Settings dialog with Update Fields on a service's Settings | 75m | t001 |
| [t003](t003.md) | The same dialog on a build source's Settings | 30m | t002 |
| [t004](t004.md) | Retire the w5/m13 "deliberate" note and update ADR018 | 15m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- Changing Root Directory on a service's Settings opens "Verify Settings" with Render's description, prefilled with exactly the fields that service's type and runtime use.
- Update Fields saves Root Directory and those fields in one write and starts exactly one deploy; closing the dialog saves nothing.
- A build source's Settings behaves the same.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of render.com/docs/monorepo-support and Render's dashboard bundle `index-DPzq91A4.js` (read 2026-12-10), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** moving a service's root directory costs one correct deploy instead of a failed deploy followed by one more per corrected command.
- **Why now:** every extra deploy is a failed deploy and paid pipeline minutes for monorepo users; w5/m13's "deliberate" single-field save predates w6/m558 and has no ADR018 sign-off.
- **Render parity task:** included, because the dashboard and GraphQL change.

## Evidence

- Render: render.com/docs/monorepo-support: "In the dialog that appears, verify your service's build and start commands (which will now run relative to the new root directory)." then "Click _Update Fields_."
- bex: `dashboard/src/features/services/components/build-deploy-section.tsx:303-327`, `dashboard/src/features/services/hooks/use-root-dir.ts`, `lego/backend/internal/apps/graphql.go:1980`.
