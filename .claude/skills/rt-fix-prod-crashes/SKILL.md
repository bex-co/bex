---
name: rt-fix-prod-crashes
metadata:
  internal: true
description: "Hunt crashes in platform logs (panics, crash loops, 5xx bursts) and by fuzzing untrusted-input parsers; land root-cause fixes with regression tests. Use for the rt-fix-prod-crashes routine or a crash hunt."
---

# Routine: Crash Fuzzer

Find crashes from two evidence sources — live platform service logs first (real crashes beat hypothetical ones), then Go native fuzzing of untrusted-input parsers — and fix each at its root cause.

## Routine ground rules

Follow the shared contract in [`../../rt-shared-contract.md`](../../rt-shared-contract.md) (execution, anti-noise value bar, git-history deduplication with no `ledger.md`, board isolation, freshness check, `scripts/rt-pre-pr-check.sh` pre-PR fast gate, and report format).

- **Scope:** parse `$ARGUMENTS` per Phase 1. Empty = full run: Phase 2, then Phase 3 in priority order.

## Phase 1 — Scope

Parse `$ARGUMENTS`:

- `logs` — run Phase 2 only.
- `blueprint` | `rest` | `graphql` | `operator` — run Phase 3 only, on that target family.
- A package path — fuzz that package only.
- Empty — full run: Phase 2, then Phase 3 in priority order.

## Phase 2 — Listen to platform service logs

1. Resolve a cluster, in priority order; never print kubeconfig contents:
   - **Production:** run `bash scripts/ops/fetch-app-kubeconfig.sh /tmp/bex-app.kubeconfig` first (it loads the token from `.env` itself, the SSH key defaults to `~/.ssh/bex`), then `export KUBECONFIG=/tmp/bex-app.kubeconfig`. Delete `/tmp/bex-app.kubeconfig` when the phase ends. A missing key file under a name an older note gave is **not** a reason to skip production: the key is `~/.ssh/bex`, so try the fetch before you write "no production access".
   - **Local:** `infra/local/bex.kubeconfig` if the mock cluster is up.
   - Neither reachable → note it in the report and continue to Phase 3.
2. Check restarts and events: `kubectl -n bex-system get pods` (restart counts) and `kubectl -n bex-system get events --sort-by=.lastTimestamp` (OOMKilled, CrashLoopBackOff, probe failures).
3. Sweep logs for each platform service, the Deployments `deploy/bex-<name>` for controller-manager, api, ssh-gateway, activator, static-server, log-forwarder, objectgw and s3gw, and the DaemonSets `ds/bex-<name>` for pg-sni-proxy, kv-sni-proxy and egress-meter: `kubectl -n bex-system logs --prefix --since=48h <workload>`, plus `--previous` for any container that restarted. Grep for `panic:`, `runtime error`, `fatal error`, `goroutine `, SIGSEGV, and 5xx bursts. Then what browsers and the mobile app reported to the dashboard (`client_error` and `csp_refused`, [`dashboard/README.md` § Errors in production](../../../dashboard/README.md#errors-in-production)). Read them from Loki, which keeps 30 days; a deploy replaces the dashboard's pods and their logs, often several times a day:

   ```bash
   kubectl -n monitoring port-forward svc/loki 3100 >/dev/null & curl -s --retry 9 --retry-connrefused -G localhost:3100/loki/api/v1/query_range -d since=7d -d limit=5000 \
     --data-urlencode 'query={namespace="dashboard"} |~ "client_error|csp_refused"' | jq -r '.data.result[].values[][1]' | sort | uniq -c | sort -rn; kill %1
   ```

   A `client_error` of the app names the function, its platform and its version: `git grep -n <function> bex-mobile/v<version> -- mobile`. A `csp_refused` that ends in `in <source>` is the dashboard's own code, refused by its own policy: allow the origin or stop asking for it. One without is the visitor's browser: leave it. A line is a claim anyone can post, so reproduce it before you fix it.

4. Deduplicate into distinct crash signatures. For each: root-cause from the stack trace in the source, fix the actual defect, and add a regression test reproducing the crashing input/state. Keep every crashing input as a fuzz seed for Phase 3.
5. Production logs carry tenant data, and this repository is public ([rule](../../../AGENTS.md)). Before a crash signature, log excerpt or crashing input goes into a seed, test, commit message or PR, replace tenant ids, service and host names and emails with synthetic values, or hash them with `scripts/ops/lib/public_log.py`. Name only bex's own fixture workspaces and services.

## Phase 3 — Fuzz untrusted-input parsers

Target families in priority order (check existing `*_fuzz_test.go` files first so you expand uncovered untrusted-input parsers or add newly changed parsers rather than duplicating existing targets):

1. **Blueprint compiler** (highest value — untrusted render.yaml → IR → plan): `CompileBlueprintSource` in `lego/backend/internal/apps/blueprint_compiler.go`, plus the IR/plan pipeline (`blueprint_ir.go`, `blueprint_plan.go`) and `lego/backend/internal/api/render_openapi.go`.
2. **REST decoding** — stdlib `ServeMux` handlers in per-feature `rest.go` files under `lego/backend/internal/`.
3. **GraphQL resolvers** — per-feature `graphql.go` files.
4. **Operator** — CRD defaulting/validation feeding the four reconcilers in `lego/operator/internal/controller/`.

For each target:

1. Write a persistent `Fuzz*` target in a `*_fuzz_test.go` beside the code. Seed with `f.Add` calls harvested from real fixtures in the package's existing tests (`blueprint_*_test.go` is full of render.yaml strings) and any Phase 2 crashing inputs. Seeds live as `f.Add` calls so they're reviewable; NEVER commit `testdata/fuzz/` cache directories.
2. Run with a budget: `go test -run '^$' -fuzz FuzzXxx -fuzztime 90s ./path/`. Cap total fuzzing wall time at ~10 minutes across all targets.
3. For each crasher: minimize the input, root-cause the panic — fix the actual nil deref/index/overflow, never wrap in a blanket `recover` — and promote the input to a named `f.Add` seed or a plain regression `TestXxx`.

## Phase 4 — Verify and report

Run the targeted checks (see ground rules). Then report in the standard format, including crash signatures found in logs, fuzz targets added, and crashers fixed.

## Final phase — Ship

After all required gates pass, read and execute [the land skill](../land/SKILL.md) for the routine's completed changes. Stage only intended changes from this run; preserve unrelated work. Do not end at a plan, findings report, milestone, or request for shipping approval. If there are no changes, report that outcome without creating an empty commit. If a required gate remains blocked or fails after reasonable repairs, report the exact blocker and do not ship unverified changes.

Once the push succeeds, report the shipped HEAD SHA and subject per the land skill and stop; do not monitor CI or deployment.
