# Workspace, projects, and environments

## Page-by-page verdicts

| Page | Live Render evidence | bex evidence | Verdict | Disposition |
| --- | --- | --- | --- | --- |
| Workspace overview | Resource overview and creation entry points | Resource overview and creation entry points | Match for supported resources | Not a gap. |
| Projects | **Superseded 2026-11-26:** Render now stacks every environment as its own section ([project-environments.md](../project-environments.md)). In July: one selected Environment; counted All/Services/Env Groups filters; Name/Status/Runtime/Region/Updated rows; contextual New service; selection + Move | Every environment as its own section, as on Render (w1/m682), plus an Unassigned section for project-only resources | Match (w1/m682) | The July verdict below (`w5/m36`, `w5/m41`) is history; [project-environments.md](../project-environments.md) is the current record. `render-walk-projects.png` / `bex-walk-project.png`. |
| Environment detail/settings | Resource grouping and environment settings | Create dialog, Render's settings page (w1/m683) and Render's Move Services modal (w1/m685, which replaced Manage resources) | Match for supported scope | Not a gap. July's capture: `render-walk-environment.png`; shipped bex dialog evidence: `m31-environment-settings.png`. |
| Environment groups list/create | Dedicated list and one-step create with initial variables/files | List/detail/create exist, but local OpenBao absence produced the documented unavailable state; one-step initial contents remain incomplete | Already-owned gap plus configured degradation | No duplicate: initial-content completeness belongs to [w5/m33](../../../.pm/w5/done/m33/README.md). `render-walk-environment-group-create.png` / `bex-walk-environment-groups.png`. |
| Team | Member table with search, seat usage, pending-invite management | Accepted-member table with identity search + per-member 2FA badge, "X of Y seats" from the API, pending invites with resend/revoke — now under **Workspace settings**, matching Render's placement | Match, including placement | Closed by `w5/m36` (search/states) and `w1/m33` on 2026-07-16 (seats, 2FA, resend, workspace-settings placement). `render-walk-workspace-team.png` / `bex-walk-workspace-team-and-audit.png` (pre-move capture). |
| Usage/Billing | Accrued charges, included usage, and invoices | Raw usage quantities, month selection, and trends | Deliberate bex extension, not a billing clone | Not a gap. ADR023 owns the intentional model. `render-walk-workspace-usage.png` / `bex-walk-workspace-usage.png`. |
| Audit | Date-range CSV export under workspace compliance settings | Workspace Settings → Audit Logs: the same date-range CSV export, plus the interactive in-app table | Match, with the table as an extension | **Reclassified 2026-11-10 (w3-routine/m305):** the July verdict "deliberate superset, not a gap" missed that bex lacked Render's export and placement; under ADR008's parity-first rule both shipped. `render-walk-workspace-audit.png` / `bex-walk-workspace-team-and-audit.png` (pre-move capture). |
| Workspace settings | Workspace identity/settings, Team Members, and danger zone | Identity/settings, the Team panel (moved here by `w1/m33`), Container Registry Credentials and Audit Logs (moved here by `w3-routine/m305`), and danger zone | Match | `render-walk-workspace-settings.png` / `bex-walk-workspace-settings.png` (pre-move capture). |

## Classification notes

- The local Env Groups unavailable state is an honest result of running the isolated dashboard without OpenBao, not evidence that the shipped routes are absent.
- Render's Audit page is export-only; bex's searchable table is intentionally ahead, so the existing partial ledger classification is not contradicted.
- Usage measures raw platform quantities and exposes them through APIs by design. It should not be made visually identical to Render Billing.
- Audit route placement and the project Environment-card layout are information architecture choices unless they remove a control. (Team placement was resolved to Render's own — workspace settings — by `w1/m33`, superseding the earlier IA-choice note for that row.)

## Populated Project comparison — 2026-07-17

> **Superseded 2026-11-26.** Render has since replaced the one-selected-Environment layout below with one section per environment. [project-environments.md](../project-environments.md) is the current record, and w1/m682 rebuilt the bex project page from it.

The earlier walk used a sparse project and therefore established search/filter reachability but could not expose the populated operating controls. A second authenticated, redacted comparison used a populated Render Project and the dev bex Project without retaining tenant names, resource ids, emails, or credentials.

### Render contract pinned by the populated view

- The selected Environment was the single operating context. Its table showed counted **All**, **Services**, and **Env Groups** categories, search, one row checkbox per service, a selected-count **Move** toolbar, **New service**, **Add environment**, and `Name · Status · Runtime · Region · Updated` metadata. It did not stack every Environment table or repeat the same resources in a second project-wide table.
- Render's public [Projects and environments documentation](https://render.com/docs/projects) confirms that a Project resource belongs to one Environment, that an Environment's empty state offers both create and move-existing paths, that service creation can receive Project/Environment context, and that the individual `••• → Move` action targets another Environment. The same document defines bulk Move from the workspace service list: select services, click **Move**, and choose an Environment.
- Render's captured Project selection was service-only (`N services selected`) and all populated comparator rows were services. Render therefore supplied no mixed-resource rule to copy. bex deliberately applies the same Environment target to every resource kind its Project surface already supports; each kind uses its server-authoritative full-replace Environment verb, preserves unrelated target members, and reports/retries a failed kind independently.
- Runtime is the service runtime/product shown by Render; Region is its resource placement (static sites are described as global in Render's [regions documentation](https://render.com/docs/regions)); Updated is the resource mutation timestamp. bex uses its actual list facts instead: service runtime, datastore product/version, explicit `BEX_REGION`, and `updatedAt`. Missing facts render as unavailable; `createdAt` is never relabeled as Updated.
- Render's public documentation does not specify selection persistence across search changes or copied-URL behavior. bex keeps selected rows while filtering the same Environment, clears successful Move rows while retaining failed rows, and remounts/clears selection when the URL-selected Environment changes. Search/type/Environment state remains URL-owned; a missing or deleted Environment id is replaced with the deterministic first available Environment (or Unassigned).

### bex result

`w5/m41` replaces the stacked Environment cards plus duplicate all-resources table with one selected view, while retaining Environment create/rename/delete/settings/Manage resources and project-only **Unassigned** access. The contextual New Service link validates and preselects the Project/Environment in the existing wizard. Regression coverage exercises counts, URL fallback, unassigned access, all four row kinds, missing metadata, distinct created/updated timestamps, contextual create validation, select-one/select-visible-all, unrelated-member preservation, and mixed-kind partial failure.

### Stateful local Chromium evidence — 2026-07-17

The repository's local bex/Kratos stand-in now seeds a Project with two Environments, two assigned services, Postgres, Key Value, an environment group, and unassigned service/Key Value rows. Chromium exercised the actual dashboard SSR/client application against that stateful API:

- Production rendered one four-row table with accurate `All (4) · Services (1) · Databases (1) · Key Values (1) · Env Groups (1)` counts and `Name · Status · Runtime · Region · Updated` columns. Service, Postgres, and Key Value rows showed their seeded authoritative facts; the environment group showed unavailable Runtime/Region without fabricated values.
- Search wrote `q=orders` while retaining the pre-search counts; the Databases filter wrote `kind=databases`. The contextual action opened `/services/new?projectId=…&environmentId=…`, displayed the seeded Project/Environment, and a browser-created service submitted that `environmentId` once and appeared in the target Environment's server state.
- Select-visible-all produced `Selected: 4`. Moving the service, Postgres, Key Value, and environment group to Staging emptied Production; a fresh navigation to Staging showed all four moved rows plus Staging's unrelated existing service, proving both persistence and preservation.
- A direct `?env=unassigned` navigation showed the two project-only rows and truthful zero/nonzero category counts. This pass exposed and fixed a load-order race that had canonicalized that copied URL before Project rows arrived; regression coverage now pins explicit Unassigned URLs while rows are transiently empty.

### Deployed production proof — 2026-07-17

The complete flow was then re-run against the production bex API and data plane with the exact shipped dashboard source, using a local same-origin authentication bridge only to satisfy the first-party session guard. The disposable fixture contained two Environments, three services, Postgres, Key Value, and an environment group; no tenant names, ids, credentials, or screenshots from that fixture are retained.

- Production rendered four resource kinds with the expected category counts and authoritative Runtime/Region/Updated facts. Search, every type filter, per-row actions, Manage resources, Environment management, and the shareable Unassigned view remained available.
- New Service carried the selected Project and Environment into the existing wizard. The first deployed-source pass exposed a hydration-time stale-link bug where the initially project-only link did not recompute after Environment data resolved; `3f9418df` remounts the link when its resolved Environment context changes, and the clean reload passed.
- Selecting all four Production rows and moving them to Staging emptied Production. Staging retained its unrelated service and gained all four moved rows; both sides survived reload. Direct `?env=unassigned` navigation also survived reload.
- GraphQL, REST, and MCP returned the same service/Postgres/Key Value ids, explicit `fsn1` placement, and authoritative update timestamps. The first production pass found that service membership writes accepted CR names while reads were expected to expose public `srv-…` ids; `8b9c25af` moved canonical reads/writes to stable ids while retaining legacy-name write compatibility, and the clean-room repeat passed.
- The separate multi-replica MCP residual observed during this walk is closed by w2/m58: Streamable HTTP POSTs are stateless, and selected-workspace state is shared through Postgres by MCP session plus authenticated subject. Follow-up requests may now reach any bex-api replica without an affinity retry.

All temporary resources, memberships, browser processes, local servers, and worktrees were removed after verification; the bootstrap principal again listed zero workspaces. The production dashboard rollout for `3f9418df` passed the repository's operator/backend/dashboard gates, image signing and CVE gates, and reached Ready before `w5/m41` closed.
