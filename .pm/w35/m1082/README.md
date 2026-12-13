# w35 · m1082 — Manual Deploy asks "Cancel in-progress deploy?" under Override and offers Render's items per service type

**Worker:** worker35 **Goal:** in an Override workspace a deploy click that would cancel a running deploy asks first, and the Manual Deploy menu offers Restart and build deploys exactly where Render's does **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Render's "Cancel in-progress deploy?" confirmation under Override, on every Manual Deploy item | 60m | — |
| [t002](t002.md) | The same confirmation on a build source's deploy-to-services actions | 30m | t001 |
| [t003](t003.md) | Menu items per service type and state: no Restart on static sites; an existing build stays deployable when pipeline minutes are spent | 30m | — |
| [t004](t004.md) | Locales and ADR018 rows | 15m | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- In a workspace whose Overlapping Deploy Policy is Override, with a deploy in progress, every Manual Deploy item that starts a deploy and every build-source deploy-to-service action first opens "Cancel in-progress deploy?" with Render's text; Never mind sends nothing.
- Under Wait, or with no deploy in progress, no confirmation appears.
- A static site's Manual Deploy menu has no Restart service.
- With pipeline minutes used up, a build-source-linked service can still deploy an existing build from the menu.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of Render's dashboard bundle `index-DPzq91A4.js` (read 2026-12-10), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** nobody cancels a running deploy by accident, and the menu offers only actions Render offers.
- **Why now:** in an Override workspace one click silently cancels a running deploy; the fix is dashboard-only and cheap.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: bundle `index-DPzq91A4.js` modal `Cancel in-progress deploy?` (shown when the policy is `CANCEL_AND_DEPLOY_LATEST`) and Manual Deploy menu `_xe`.
- bex: `dashboard/src/features/services/components/manual-deploy-button.tsx:158-165`, `:196-203`, `:237`, `:283-294`; `lego/backend/internal/store/reconciler.go:3643-3649`.
