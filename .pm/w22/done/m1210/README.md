# w22 · m1210 — A Blueprint sync refused for an existing resource or a workspace cap is refused before it writes anything

**Worker:** worker22 **Goal:** what a sync would refuse on an update, or on the whole file's totals, is reported by validate and stops the sync before its first write. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Preflight an existing service's registry credential and kept maintenance page — **DONE** | 45m | — |
| [t002](done/t002.md) | Preflight a non-Admin's changes to protected services and datastores — **DONE** | 50m | t001 |
| [t003](done/t003.md) | Preflight environment exits and environment controls — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Preflight environment-group rights, the group cap and merged env quotas — **DONE** | 50m | t001 |
| [t005](done/t005.md) | Judge the domain and grouping caps over the whole file — **DONE** | 35m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~5h**.

## Definition of done

1. Each gap below is a located validate error on every surface, and the same file applied by deploy, create, sync and approve writes nothing: no sibling resource, no deploy row, no store row.
2. `TestEveryBlueprintApplyRefusesWhatValidateRefusesBeforeItWrites` has a case per gap, and fails when that gap's preflight is removed.
3. An Admin and an auto-sync still apply what they may apply today.
4. The write-time checks stay, for races.

## What verification found (2026-12-21)

- Creates are nearly unified already (`previewStackCreates`, `refuseStackCreates`). The gaps are in updates and in stack-wide totals. "Ran" was reproduced with fakes; "read" is from the code only.
- **1 (ran)** An existing service moves to an image on another registry host than its credential: `apps/deploy.go:5625`. A sibling Postgres is created and a deploy row written first.
- **2 (ran)** A kept `maintenanceMode.uri` conflicts with a domain the file adds: `deploy.go:5235`. Postgres left behind.
- **3 (ran for env)** A non-Admin changes a protected service's env, maintenance toggle or IP rules: `deploy.go:5255`, `5260`, `5265`. Postgres left behind.
- **4 (ran for Key Value)** A non-Admin changes a protected datastore's `ipAllowList`: `deploy.go:6082`, `6194`. Postgres left behind.
- **5 (ran, stub guard)** A non-Admin takes a resource out of an isolated, unprotected environment. Postgres left behind.
- **6 (ran)** A non-Admin changes an existing environment's isolation or protection: the plan promises it and the apply refuses. Nothing is written.
- **7 (read)** An env group in a protected environment: `envgroups/service.go:2258`, link `:1658`; the planner turns the refusal into "update".
- **8 (read)** The 100-group workspace cap: `envgroups/service.go:2224`. **9 (read)** Merged env quotas: `envgroups/patch.go:260`, `secrets/service.go:1017`.
- **10 (read)** The 500-domain workspace cap is judged per service: `domains.go:1923`. **11 (read)** The 1000-grouping cap: `deploy.go:2997`; transactional.
- Auto-sync can meet 1, 2 and 8 to 11. Line numbers are from `3e176b613e`.
- One admission function per kind and a split of `planBlueprintResource` were proposed and dropped: neither closes a gap by itself.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 5, checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** `render.yaml` parity and honest plans ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a refused sync no longer leaves a new database running and billed beside services that never changed.
- **Why now:** five gaps were reproduced leaving a Postgres behind. [w36/m951](../../../w36/done/m951/README.md) had the same goal and closed four classes; these are the ones it missed. w33/m804 is blocked and edits the same apply code, so leave its write order alone.
- **Render parity:** included: validate, plan and sync answers change on REST, GraphQL, MCP and the dashboard. It also amends ADR018, ADR032 and decision 5 of w5/m126, which kept the protected confirmation apply-only.
