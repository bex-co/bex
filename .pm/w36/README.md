# w36 — project workstream (worker36)

**Worker:** worker36. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [x] **m834** — [Build-source deploy security, operator `Wait` overlap policy, deferred `serviceScope`, and historical build/deploy provenance](done/m834/README.md) (9 tasks) ← from `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs `w34-routine/070`, `296`, `323`, `507` and the build-source slices of `w34-routine/373`, `489`
- [x] **m835** — [Build-source environment, secret-file, and scoped API-key / role authorization parity](done/m835/README.md) (8 tasks) ← from `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs `w34-routine/047`, `048`, `051`, `060`, `071`, `076`, `297`, `428`, `480`, `540` and the build-source slice of `w34-routine/177`
- [x] **m836** — [Build-source CRUD, multi-workspace tenancy, billing enforcement, and wire-contract parity](done/m836/README.md) (8 tasks) ← from `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs `w33/018`, `w34-routine/072`, `077`, `131`, `237`, `242`, `350`, `361`, `371`, `372`, `440`, `546` and the build-source slices of `w34-routine/167`, `171`, `172`, `203`, `534`
- [x] **m837** — [Blueprint `buildSources` full-lifecycle parity (`render.yaml` validate, plan, sync, detach, suffix, and export)](done/m837/README.md) (8 tasks) ← from `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs `w34-routine/065`, `284`, `295`, `311`, `314`, `315` and the build-source slice of `w34-routine/312`
- [x] **m838** — [Dashboard Build Source Services tab: multi-select `Link services` modal with eligibility reasons, Protected Environment warning, 150-service cap, and auto-deploy on link](done/m838/README.md) (8 tasks) ← promotes `w3-routine/200` (from `/pm-brainstorm`, Build Sources Render parity, 2026-12-07)
- [x] **m839** — [Managed Postgres authorization, protected-environment Admin, OAuth export-class, and scoped API-key parity](done/m839/README.md) (9 tasks) ← from `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs `w34-routine/068`, `084`, `098`, `107`, `127`, `163`, `217`, `246`, `261`, `263`, `271`, `347` and the Postgres slice of `w34-routine/061`
- [x] **m840** — [Managed Postgres PITR recovery, `recovery_failed` & storage-full state machine, backup-generation, and upgrade-safety parity](done/m840/README.md) (9 tasks) ← from `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs `w34-routine/283`, `298`, `313`, `363`, `365`, `369`, `375`, `381`, `492`
- [x] **m841** — [Managed Postgres SQL query engine type fidelity, parameter overrides, and introspection hygiene parity](done/m841/README.md) (8 tasks) ← from `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs `w34-routine/147`, `156`, `166`, `205`
- [x] **m842** — [Managed Postgres CRUD idempotency, default-disk & stale pooler/replica projection, dry-run fidelity, and billing-enforcement parity](done/m842/README.md) (9 tasks) ← from `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs `w34-routine/200`, `325`, `352`, `355`, `384`, `413`, `474` and the Postgres slices of `w34-routine/102`, `326`, `329`
- [x] **m843** — [Managed Postgres wire-contract, MCP response shape, deferred write-audit integrity, and input-validation parity](done/m843/README.md) (9 tasks) ← from `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs `w34-routine/176`, `457`, `531` and the Postgres slices of `w34-routine/114`, `128`, `145`, `182`, `204`, `208`, `224`, `424`, `530`
- [x] **m844** — [Audit and archive already-shipped, superseded, and duplicate open notes in `.pm/w34-routine/`](done/m844/README.md) (6 tasks) ← from `w36` Build Sources retrospective 2026-12-07

- [x] **m891** — [Preserve a serving hostname when disabling the platform subdomain](done/m891/README.md) (6 tasks) ← from the w36 Render parity brainstorm
- [x] **m892** — [Make exported Blueprints round-trip for cron and Postgres](done/m892/README.md) (6 tasks) ← from the w36 Render parity brainstorm
- [x] **m893** — [Make HTTP request log validation and eligibility consistent](done/m893/README.md) (6 tasks) ← from the w36 Render parity brainstorm
- [x] **m921** — [Scoped API keys see environment names and values only with Render's values permissions](done/m921/README.md) (6 tasks, ~2h45m) ← from `/pm-brainstorm one aspect of render parity for w36` 2026-12-09 (environment variables, secret files and environment groups), item 1, filed by `/pmx 1,2,3 to w36`; absorbs w34-routine/254, 249, 403
- [x] **m922** — [A `render.yaml` that ungroups or renames an env group plans and syncs as Render says](done/m922/README.md) (6 tasks, ~2h40m) ← same brainstorm, item 3; absorbs w34-routine/317, 305
- [ ] **m950** — [Adopting existing resources plans Render's "Associate … with this Blueprint", and the Blueprint then manages and lists them](m950/README.md) (8 tasks, ~4h15m) ← from `/pm-brainstorm one aspect of render parity for w36` 2026-12-10 (Blueprints / `render.yaml`), re-verified at `origin/main` `933fe620c7` and filed by `/pm`, item 1; absorbs w34-routine/304, 447, 310, 312
- [ ] **m951** — [What Blueprint validation passes, the apply does not refuse after it has written](m951/README.md) (8 tasks, ~4h30m) ← same brainstorm, item 2; absorbs w34-routine/300, 299, 419, 282 (338 went to w5/m931)
- [ ] **m952** — [A Blueprint plan lists, and its sync applies, every change the file declares, with every error](m952/README.md) (9 tasks, ~4h) ← same brainstorm, item 3; absorbs w34-routine/307, 420, 445, 288; run after m950
- [ ] **m953** — [A sync's page and Approve answer only for the plan Render would approve, in sanitized words](m953/README.md) (7 tasks, ~2h40m) ← same brainstorm, item 5; absorbs w34-routine/245, 528, 330, 439, 448

## Inbox

- [x] **001** — [Auto-detect local Node toolchain (`~/.local/toolchains/node-*/bin`) in `scripts/ship-gates.sh`](done/001.md) (~30m) ← from `w36` Build Sources retrospective 2026-12-07
- [x] **002** — [Pin `LC_ALL=C` in `lego/operator/internal/build` shell tests and `lego/operator/Makefile`](done/002.md) (~35m) ← from `w36` Build Sources retrospective 2026-12-07
- [x] **003** — [Eliminate ephemeral-port reuse flake in `sniproxytest.RequireNothingOpensWhileTheListFails`](done/003.md) (~45m) ← from `w36` Build Sources retrospective 2026-12-07
- [x] **004** — [Accept `--session` after subcommands in `scripts/loopx-guard.py` and document non-Claude harness usage in `/loopx`](done/004.md) (~35m) ← from `w36` Build Sources retrospective 2026-12-07
- [x] **005** — [The dashboard saves secret files up to Render's 1 MB limit: GraphQL reads a body as large as its route allows](done/005.md) (~30m) ← same brainstorm, item 2; transferred from w34-routine/227
- [x] **006** — [A values-write-only key learns no variable or file name from an environment patch's answer](done/006.md) (~45m) ← from w36/m921's Render parity task (t003), 2026-12-10
- [ ] **007** — [Generate Blueprint exports a repeated selection once, and keeps Auto-Deploy off on a build-source service](007.md) (~40m) ← same Blueprints brainstorm, item 4 (sub-hour once w34-routine/397 went to w5/m931); transferred from w34-routine/135, 292
