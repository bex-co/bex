---
name: rt-remove-dead-code
metadata:
  internal: true
description: "Delete provably unreachable code via deadcode (Go), knip (dashboard) and a scripts/ reference sweep, after reachability checks. Use for the rt-remove-dead-code routine or a dead-code sweep."
---

# Routine: Dead-Code Removal

Delete code that provably cannot run, and only that.

## Routine ground rules

Follow the shared contract in [`../../rt-shared-contract.md`](../../rt-shared-contract.md) (execution, tidy-routine value bar, batch cleanup & ≤15-line minimum threshold, git-history deduplication with no `ledger.md`, board isolation, freshness check, `scripts/rt-pre-pr-check.sh` pre-PR fast gate, and report format).

- **Scope:** parse `$ARGUMENTS` per Phase 1 (optional path or ecosystem filter). Empty = all production code trees per the shared contract (excluding `examples/`, `**/testdata/**`, `**/fixtures/**`, `docs/`, `.pm/`); batch all confirmed removals into one change and skip shipping if the entire sweep yields only one trivial ≤15-line deletion.

## Phase 1 — Scope

Parse `$ARGUMENTS`: `go` | `dashboard` | `scripts` | a path. Empty = all three.

## Phase 2 — Run the analyzers

- **Go** — exactly what CI runs: `cd lego/operator && make deadcode && bash hack/deadcode.sh "$PWD/bin/deadcode"` (the pinned `deadcode`, run per module with `-tags=e2e -test` and the shared `types` findings intersected; see the script header). `make lint` runs the same script after golangci-lint.
- **Dashboard** — `cd dashboard && yarn lint:unused` (knip; config in `dashboard/knip.jsonc`).
- **Scripts** — no analyzer sees a script's callers, so list each one nothing else names by file name or stem (its own tests and closed board history aside; about a minute):

  ```bash
  git ls-files 'scripts/**' | grep -vE '/(fixtures|lib)/|\.test\.(sh|mjs)$|/test_[^/]*\.py$|\.(json|txt|sql|yaml|yml|md|go|toml)$' |
  while read -r p; do
    stem=$(basename "${p%.*}")
    git grep -lF -e "$stem" -- ':!.pm/**/done/**' |
      grep -vxF -e "$p" -e "${p%.*}.test.sh" -e "$(dirname "$p")/test_${stem//-/_}.py" | grep -q . || echo "$p"
  done
  ```

## Phase 3 — Triage every hit

Before deleting anything:

- Public API surface, CRD types, generated code (`zz_generated*`, codegen outputs), and entry points → skip.
- Helpers used only by the env-gated `t.Skip` tests (envtest/e2e/live guards) are NOT dead; check the skipped tests before believing the tool.
- Grep the symbol repo-wide, including cross-language edges the analyzers can't see: dashboard clients, `scripts/`, workflow YAML, docs examples.
- A script the sweep lists may still run: a workflow can build its path from a variable (`sandbox-measure.yml` runs `scripts/ops/measure-sandbox-${leg}.sh`), so grep its name's parts too. A one-shot milestone proof or a finished migration is dead. An installer that is the only way to recreate a production Secret, or a verifier someone runs by hand, is not: name it in the doc that describes what it acts on, and keep it.

## Phase 4 — Delete

Remove confirmed-dead symbols and files together with their now-orphaned tests and imports; for a script, also its entries in `scripts/run_tests.py` and in scripts.yml's shellcheck list. Re-run both analyzers; repeat until the output is clean or every remaining hit has a one-line skip reason.

## Phase 5 — Verify and report

Run the targeted checks (ground rules) for the touched packages. Then run the whole-program analyzers once on the final tree: the CI-exact deadcode script from Phase 2, and a clean `yarn lint:unused` if the dashboard changed. They are this routine's own deliverable, so they stay whole-program. Do not run `make lint`: golangci-lint runs in CI. Report per the standard format.

## Final phase — Ship

After all required gates pass, read and execute [the land skill](../land/SKILL.md) for the routine's completed changes. Stage only intended changes from this run; preserve unrelated work. Do not end at a plan, findings report, milestone, or request for shipping approval. If there are no changes, report that outcome without creating an empty commit. If a required gate remains blocked or fails after reasonable repairs, report the exact blocker and do not ship unverified changes.

Once the push succeeds, report the shipped HEAD SHA and subject per the land skill and stop; do not monitor CI or deployment.
