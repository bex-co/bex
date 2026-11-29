# w6 · m663 — Render templates that run on bex keep running: a weekly production run of the passing set, plus every template changed that week

**Worker:** worker6 **Goal:** a scheduled GitHub Actions workflow deploys a fixed set of templates every week, on production in `bex-canary`. The set is templates that went live in w6/m644 and w6/m653, plus each no-value template whose `render.yaml` changed in the last 7 days, capped per run. The workflow opens or updates one issue per failing template and closes it on the next pass. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Choose the weekly set and the rule for changed templates](done/t001.md) — **DONE** | 30m | — |
| t002 | [Add the weekly workflow](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [One issue per failing template, closed when it passes](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [First dispatched run on production, recorded in ADR049](done/t004.md) — **DONE** | 45m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

## Definition of done

1. `.github/workflows/render-examples-live.yml` runs weekly and on dispatch, and passes `scripts/github-actions-validate.sh` and `scripts/ci_test_inputs.py`. It shares `deploy-canary.yml`'s concurrency group (`deploy-canary`), so the two never write to `bex-canary` at once.
2. A dispatched run on production deploys the set, prints each template's result line, and leaves `bex-canary` holding none of the resources it created.
3. A deliberately broken check opens an issue named for its template, and the next passing run closes it. A refusal for the one-free-Postgres limit counts as a skip, not a failure.
4. ADR049's corpus-guard paragraph says what runs weekly, and [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md) names the workflow.

## Source + Goal linkage

- **Source:** item 5 of `/pm-brainstorm one aspect of render parity for w6` (the sixth run on 2026-11-26), re-verified against `origin/main` `68561888fd` before filing.
  - The weekly `render-examples` job in `render-schema-drift.yml` only validates the corpus ([w33/001](../../../w33/done/001.md)).
  - `deploy-canary.yml` is the only scheduled probe that writes to production, and it deploys bex's own fixture.
  - Render's corpus keeps moving: 181 files on 2026-11-16, 185 now, with `umami` added on 2026-11-22.
  - Nothing guards the 46 templates that went live in w6/m644 and w6/m653, or the fixes for w6/183, w6/184, w6/186 and w6/189, against a later regression.
- **Goal linkage:** ADR008 § Render parity first: a Render template that deploys with one click on Render must keep deploying unchanged on bex. The ledger rows are ADR018 [`deployment-sources-iac.md`](../../../../docs/ADR018/deployment-sources-iac.md), "Blueprint / `render.yaml` IaC", and [ADR049](../../../../docs/ADR049-render-yaml-parity.md)'s corpus guard.
- **Expected outcome:**
  - A regression in a passing template, or a new or changed Render template that bex cannot run, shows as an issue within a week, not at the next manual sweep.
- **Why now:**
  - [w6/m716](../m716/README.md) (renumbered from m659) and w6/184, 188 and 189 are about to turn more templates green, and only a live run keeps them that way.
  - A run of 6–10 creates a week fits within the shared GitHub budget even before [w6/185](../185.md) ships.
- **Render parity task omitted:** CI and scripts only. No REST, GraphQL, MCP or dashboard surface changes.
- **Assumption, not a user decision:** the weekly set prefers templates on free plans. Changed templates are deployed as written in `bex-canary` (a first-party workspace), capped per run, as w6/m653 did.
