# w22 · m964 — The weekly render-examples-live run deploys changed templates that ask for values, from committed placeholder values

**Worker:** worker22 **Goal:** when Render changes a template that asks for values, the next Monday run deploys it on bex from its committed values file, or opens an issue naming the keys it has no line for, instead of skipping it in silence. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The weekly runner passes a template's committed values file and admits a changed template whose keys all have a line — **DONE** | 45m | w22/m962/t001 |
| [t002](done/t002.md) | A changed template with a key that has no line opens or updates an issue naming the keys — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Dispatch the workflow on `main` with an asked-for-values template and record the run — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 25m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

1. `scripts/ops/test_render_examples_live_weekly.py` covers three cases: a changed template whose keys all have a line is run with `--values`; one with a key that has no line is not run and opens or updates its issue, naming the keys and no value; a changed template that asks for no value runs as before.
2. A `workflow_dispatch` run of `.github/workflows/render-examples-live.yml` on `main` ran an asked-for-values template from its committed file and passed, with every value masked in the log. Its run id is recorded here. **Run `48704820954`** (2026-12-11, `main` at `f0df93b438`, pin `6cd8f5d7e37c`): `webhook-github-action` went live with 6 asked-for values given, every check passed and cleanup reported `ok`. No credential placeholder or workflow id appears in the log; its owner and repository values appear only as the step's name and the template's own name.
3. The live ledger's § Weekly production run says which changed templates are admitted and what happens to one with a missing key.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (third run), item 4, filed by `/pm them to w22` at `origin/main` `a2b515b56a`.
  - `is_eligible_changed_manifest` in `scripts/ops/render_examples_live_weekly.py` (~line 167) returns `(False, "asks for values (sync: false)")` for any changed template with a service-level `sync: false` key, and the dispatch input `include_changed` reads "Include no-value templates whose render.yaml changed in the last 7 days".
  - Of the 50 deployable templates Render created from 2026-06-01 to 2026-12-10, 32 ask for values, so the weekly run cannot follow most of what Render now changes.
  - `python3 scripts/pm-search.py` found no item that changes this; [w6/m663](../../../w6/done/m663/README.md) built the weekly run and is done.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), kept true over time: w6/m663's aim that a template that ran on bex keeps running.
- **Expected outcome:** a Render change to an asked-for-values template is deployed on bex the next Monday, or named in an issue with the keys it now needs.
- **Why now:** without it, the coverage w22/m962 and w22/m963 record decays as Render edits those templates. It needs w22/m962 t001's committed files to exist.
- **Render parity task omitted:** this changes a CI script and its workflow, with no REST, GraphQL, MCP or UI change.
