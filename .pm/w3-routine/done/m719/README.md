# w3-routine · m719 — A Blueprint sync's page words each action with links and shows file errors inline, as Render's does

**Worker:** worker3 **Goal:** every action on a Blueprint sync's page names its service type (`web service`, `private service`, `background worker`, `cron job`, `static site`) or resource kind, links every resource that exists, shows the plan in parentheses where one applies, and splits updates into Render's per-field sentences; a failed sync's page and Resources draw the Blueprint file at that sync's commit with each erroring line marked; and Syncs scrolls on for older syncs (or documents why Load more stays). **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's `WR` action sentences, `qR` resource links, `rL` inline file errors and Syncs scroll in `docs/render-artifacts/blueprint-pages.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | Backend: enrich `BlueprintPlanAction` and `BlueprintFieldChange` (service type, plan, safe non-secret values) and serve commit-pinned Blueprint file contents — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Dashboard: word every sync action by service type and changed field, with plan in parentheses and resource links — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Dashboard: draw the Blueprint file with erroring lines marked on a sync's page and on Resources — **DONE** | 1h15m | t002 |
| [t005](done/t005.md) | Dashboard: scroll-load older syncs on Syncs (or record why Load more stays) — **DONE** | 30m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

Total: **9 tasks, about 6h40m**.

## Definition of done

1. Every action row on `/blueprints/<id>/sync/<syncId>` names a service's type (`web service`, `private service`, `background worker`, `cron job`, `static site`) or its resource kind (database, Key Value, build source, environment group, environment), includes the plan in parentheses where Render does, and links every resource that exists in the workspace to its detail page (bold text when not yet created).
2. An `update` action splits into one row per changed field with Render's per-field sentence (carrying safe non-secret target/before values such as `autoDeployTrigger` → `commit`, plan, branch, disk size, etc., while strictly preserving `blueprint_ir.go`'s no-secret invariant so env-var values and secret files never enter plan payloads or GraphQL). Older syncs recorded before the new fields still render cleanly without crashing or dropping rows.
3. A failed sync's page (`/blueprints/<id>/sync/<syncId>`) and a Blueprint's Resources page (`/blueprints/<id>/resources`, when the newest sync failed on the file) draw the Blueprint file at that sync's commit with each erroring line marked (and unlocated errors listed above it), degrading cleanly to the error list when the file cannot be read or the viewer lacks `can_view_sensitive`.
4. `/blueprints/<id>/syncs` loads older syncs as the list scrolls (or records why Load more stays in `docs/render-artifacts/blueprint-pages.md`).
5. Backend tests pin the new planner/GraphQL fields, no-secret invariant, backwards-compatible decoding of pre-existing `plan_actions` JSON, and commit-pinned file read authorization; dashboard tests pin every action sentence, resource link, inline error line, and Syncs paging across the 8 locale files.
6. `docs/render-artifacts/blueprint-pages.md` and `docs/ADR018/deployment-sources-iac.md` match the shipped behavior, with `make lint`, `go test ./...`, `yarn lint`, `yarn test`, and `scripts/docs-links-validate.sh` green.

## Source + Goal linkage

- **Source:** promoted from [w3-routine/137](../137.md) on 2026-11-29 by `/loopx w3-routine`. Filed by [w3-routine/m678 t009](../m678/done/t009.md) on 2026-11-27, with the Resources page's inline file errors explicitly delegated to the same item by [w3-routine/m680 t007](../m680/done/t007.md).
- **Evidence (`origin/main` `5740a8563a` and Render bundle `index-D5V4ZgbE.js`):**
  - Render's `WR` table in `index-D5V4ZgbE.js` maps ~70 action kinds to per-kind and per-field sentences ("Create web service **api**", "Update … auto-deploy-trigger setting to `commit`", "Associate … with this Blueprint", "Update database … disk size from X GB to Y GB", etc.), `qR`–`$R` link existing resources to their pages, and `rL` fetches `blueprintContents` at the sync's commit/ref and renders YAML with `errorLines` marked inline.
  - Today bex's `BlueprintPlanAction` (`lego/backend/internal/apps/blueprint_ir.go:113`) carries only `operation, kind, name, sourcePath, resourceId, changedFields: [{path}], message` — no `serviceType`, no `plan`, and no safe non-secret field values. `BlueprintFetcher` (`lego/backend/internal/apps/blueprint.go:278`) already exposes `FetchBlueprintFileAtCommit`, while `discoverBlueprintFile` / `blueprintPreview` currently resolve a branch via `ResolveBlueprintCommit` rather than accepting a commit SHA directly.
  - `dashboard/src/features/blueprints/components/blueprint-sync-actions.tsx` prints generic `Create Service **api**` / `Update Postgres **db**` with comma-joined paths and no links; `blueprint-sync-page.tsx` and `blueprint-resources-page.tsx` list errors via `BlueprintErrorList` without showing the file; `blueprint-syncs-page.tsx` uses a Load more button.
- **Goal linkage:** Render parity first ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)) — completes the remaining parity gaps on Blueprint sync review and error diagnosis left after `w3-routine/m678`, `w3-routine/m680`, and `w3-routine/136`.
- **Expected outcome:** reviewing a Blueprint plan or diagnosing a failed sync on bex gives the same concrete, scannable sentences, direct resource links, and inline YAML error highlights that Render's dashboard shows.
- **Why now:** `w3-routine/136` just shipped per-action states and failure reasons; this closes the remaining sync-page and Resources-error parity items while the Blueprint sync code and Render bundle capture are fresh.
- **Render parity task:** included (`t006`): GraphQL gains new fields on `BlueprintPlanAction` / `BlueprintFieldChange` and commit-pinned file content access, and the dashboard updates three Blueprint pages; REST and MCP plan shapes must be checked for compatibility and documented.
