---
name: rt-fix-logic-bugs
metadata:
  internal: true
description: "Model a tricky logic unit (billing math, authz, preview-vs-execute, state machines) with invariants and property tests, and fix the bugs it surfaces. Use for the rt-fix-logic-bugs routine or a logic-bug hunt."
---

# Routine: Logic Bugfixer

Model tricky business logic explicitly, then let the model surface real bugs. Keep the regression tests alongside the fixes they prove.

## Routine ground rules

Follow the shared contract in [`../../rt-shared-contract.md`](../../rt-shared-contract.md) (execution, anti-noise value bar, git-history deduplication with no `ledger.md`, board isolation, freshness check, `scripts/rt-pre-pr-check.sh` pre-PR fast gate, and report format).

Logic-bugfixer additions:

- **Scope:** parse `$ARGUMENTS` per Phase 1. Empty = pick a high-priority domain from Phase 1.
- **No-bug = no PR (hard stop on test-only padding):** if the audit finds **no real, user- or caller-observable behavioral bug**, discard any exploratory tests, leave the working tree clean, make **no commit**, and open **no PR** — report the audited invariants in your summary only. Do **not** open `test-only` PRs, doc/comment-only PRs, routine `ledger.md` edits, or fixes for unconsumed fields / synthetic edge cases with no real user, security, or crash/DoS impact. The one exception is a [class guard](../../rt-shared-contract.md#class-guards) for a kind of bug that `--chains` prints.
- **Cover the whole invariant surface:** whenever you fix a logic invariant (rounding/total agreement, plan-vs-apply gating, redaction, authz enforcement), audit and fix **every sibling projection, caller, and client consumer** (including `dashboard/`, `mobile/`, CLI, MCP, and sibling auth/validation helpers) in the same PR so one invariant never splits across follow-up PRs. Never mirror a sibling implementation without checking whether the sibling itself has the same bug.
- **Guard-ordering & lifecycle checklist (mandatory before editing):**
  1. **Auth / OAuth capability first:** OAuth scope/capability checks (`checkCapability` / `RequireCapability`) MUST run before OpenFGA or DB existence lookups so narrowed tokens get `insufficient_scope` without probing resource existence; resource authorization MUST run before query-param / body validation so unauthorized callers get `401`/`403`/`404` instead of `400`.
  2. **Cancellation vs upstream failure:** in streaming / SSE / proxy loops, always check `ctx.Err() != nil` before treating a read error as an upstream/driver failure or emitting error frames/logs.
  3. **Verify sibling state-transition semantics:** never assume how a mutation works from one file alone — verify whether sibling verbs mutate state in-place (e.g., `Scale()` updating `Spec.Replicas` without a new deploy), bump release generations, or run before/after side effects (e.g., `payOverdueInvoices` vs updating Customer email).
  4. **Never bend production code to appease a broken test:** if a fix fails an existing test, inspect the test fixture first (e.g., reused state across subtests). Fix the fixture or stop and report conflicting intent — never add spurious production side effects (like emitting audit/activity-feed events on a no-op) just to turn CI green.
- **No test theater:**
  1. Preview-vs-execute / projection-vs-verb tests **must invoke the real verb** in every cell — never stub the verb to `return nil`.
  2. Seeded/property generators **must** compute loop bounds outside the loop (`target := 1 + rng.Intn(N); for len(s) < target`) and assert coverage counters proving that every claimed cap/boundary branch was actually hit.
  3. Every behavior claimed in the PR summary (e.g., client disconnect, bytes vs characters copy across locales) must be verified by an actual test or code check.

## Phase 1 — Scope

Parse `$ARGUMENTS`: any path, directory, package, or logic topic. Scope is **all production code in the repository** (Go services/plugins, JS/TS apps and drivers, Python/shell scripts, and any future language or module) — exclude only non-production trees (`examples/`, `**/testdata/**`, `**/fixtures/**`, `docs/`, `.pm/`, `.internal/`, `external/`, generated files).

When `$ARGUMENTS` is empty, discover the target dynamically from git history:

1. **Check recent routine history:** run `git log origin/main --since=14.days --author=bex-co --stat --oneline` to see which packages and invariants were recently fixed, then read the past 14 days' rejected PRs and their closing reasons as the shared contract's **Read what was rejected** step says: a rejected approach is not a candidate. Then run `bash scripts/rt-pre-pr-check.sh --chains origin/main`: each group it prints is one kind of bug fixed three times or more, one place at a time. If you take a kind from that list, write its [class guard](../../rt-shared-contract.md#class-guards) first and fix what it finds.
2. **Prefer recently changed production logic:** run `git log origin/main --since=7.days --name-only --diff-filter=AMCR` across the whole repo, exclude tests and non-production trees above, group by package/feature directory, and filter out units a routine already fixed (step 1's list) unless their production code changed _after_ that fix. Among the remaining high-risk logic units, pick by UTC time slot (`$(date -u +%H) % N`) so consecutive empty runs rotate across packages instead of re-auditing the same clean unit.
3. **Fallback when quiet:** if no logic-bearing production code changed in the past 7 days, survey the repo's production source trees (excluding non-production trees above), skip units in step 1's list, and pick a high-risk logic unit by UTC time slot.
4. Announce the chosen target and invariant before modeling.

High-value logic shapes to prioritize (examples, not a closed list):

- **Agreement / preview-vs-execute pairs** — any place where one function predicts, validates, estimates, or previews what another performs, and the two must agree (plan vs apply, admission vs write, estimate vs spend/payment gate, client vs server rule).
- **Billing, pricing, quotas & caps** — monotonicity, cent/rounding alignment across all output projections, proration, limits, and cooldown windows.
- **Authz, scopes, credentials & tenant isolation** — deny-by-default matrices, grant/scope narrowing, expiry, redaction, and cross-tenant boundaries.
- **State machines, lifecycle & scheduling** — deploy/rollback eligibility, session/automation scheduling and overlap policies, UI/mobile form and workflow state, queues, retries, idempotence, and storage/ACL rules.

Within the chosen package/unit, take one resource kind or one invariant per run, and check `git log origin/main --since=14.days --oneline -- <unit>` so each run digs somewhere new.

## Phase 2 — Model the logic

Before hunting bugs, state the intended invariants in the conversation: e.g. "pricing is monotonic in replica count and disk size", "scope checks are deny-by-default", "plan(apply(plan)) is empty", "compile is deterministic", "the plan refuses exactly what the apply refuses", "a plan that says update names every field the apply moves", "client eligibility matches server enforcement". Build truth tables for boolean decision functions. Read the governing ADRs or specs — the model must capture intent, not implementation.

## Phase 3 — Encode the model as tests

Write property or table-driven tests beside the code using that tree's native test framework (e.g., `*_test.go` with `testing/quick` or hand-rolled generators for Go; `*.test.ts(x)` for JS/TS apps and drivers; `test_*.py` for Python; `*.test.sh` for shell scripts). Keep these tests only when they prove a real behavioral bug fixed in this run, or are a class guard; if every invariant holds, discard the scratch tests and exit cleanly with zero commits.

## Phase 4 — Judge each failure

A failing property is one of:

- **Model error** — the code is right and your invariant was wrong. Fix the test and record the true invariant in a test comment.
- **Real bug** — root-cause and fix the code, keeping the failing case as a named regression test.

## Phase 5 — Verify and report

Run the targeted checks (ground rules); report per the standard format, listing invariants encoded, bugs fixed, and model errors learned. Tests, commit messages and PRs are public ([rule](../../../AGENTS.md)): when a case comes from production data, use synthetic ids and names, never another tenant's.

## Final phase — Ship

After all required gates pass, read and execute [the land skill](../land/SKILL.md) for the routine's completed changes. Stage only intended changes from this run; preserve unrelated work. Do not end at a plan, findings report, milestone, or request for shipping approval. If there are no changes, report that outcome without creating an empty commit. If a required gate remains blocked or fails after reasonable repairs, report the exact blocker and do not ship unverified changes.

Once the push succeeds, report the shipped HEAD SHA and subject per the land skill and stop; do not monitor CI or deployment.
