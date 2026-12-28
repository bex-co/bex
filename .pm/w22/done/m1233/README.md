# w22 · m1233 — A script sends a credential through a port-forward only after its own forward is up

**Worker:** worker22 **Goal:** every script that reaches a cluster service through `kubectl port-forward` uses one helper, so a key or token goes to that service and never to another process on the port. **Status:** done (t001 to t007 shipped in `11e38d6799`; definition of done point 4 read on production's first deploy that carries it, 2026-12-28)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | One port-forward helper in `scripts/ops/lib`, with its tests — **DONE** | 20m | — |
| [t002](done/t002.md) | The scripts that send OpenFGA and Hydra credentials use it — **DONE** | 30m | t001 |
| [t003](done/t003.md) | The scripts and the drill that send OpenBao credentials use it — **DONE** | 25m | t001 |
| [t004](done/t004.md) | The remaining port-forwards use it — **DONE** | 20m | t001 |
| [t005](done/t005.md) | A new hand-written port-forward fails a check — **DONE** | 20m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 15m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~2h30m** of agent time.

## Definition of done

1. With `kubectl` stubbed to fail and another listener on 38080 and on 34445, `scripts/ops/authz-model.sh` and `scripts/ops/auth-bootstrap-client.sh` exit non-zero and the listener gets no request. The same tests fail against `d7bb76811f`.
2. The helper's tests pass under bash 3.2 and bash 5: `kubectl` exits early, it binds `[::1]` only, it never prints a port, it prints it late, and it forwards two ports.
3. Every site in the inventory below goes through the helper, or is on the guard's exception list with a reason. A raw background port-forward added to a script or a workflow fails the guard.
4. In the first `deploy.yml` run on production that carries the change, the authz-model, bootstrap-client and OpenBao steps succeed. Read each step: they are `continue-on-error`, so a green job does not show it.

## Progress (2026-12-28)

- **t001 to t007 done.** `scripts/ops/lib/port-forward.sh` defines `pf_start <kubectl command...> -- <resource> <remote port>...`, `pf_stop` and `pf_stop_all`. It runs `kubectl port-forward --address 127.0.0.1 <resource> :<remote>`, so the kernel picks the local port, and returns only once kubectl's own `Forwarding from 127.0.0.1:<port> -> <remote>` line names a port for every remote port and kubectl is still running. A kubectl that exits, binds only `[::1]` or prints nothing within `PF_TIMEOUT` (90 s by default) ends `pf_start` with status 1, kubectl's output on stderr and its first line in `pf_error`, and nothing is left running. A shell function in place of kubectl, or a remote port that is not a number, is refused with status 2.
  - Every site of the inventory below uses it, the OpenBao restore drill and both port-forwards of ADR037's rekey runbook included. `BAO_PF_PORT_START` and `BAO_RESTORE_LOCAL_PORT` are gone, since no port is fixed any more. The readiness probe of `scripts/ops/authz-model.sh` carries no key.
  - With a real kubectl (v1.37.1) against production, `pf_start` had Loki's port in 2 s and `/ready` answered 200 through it; a forward of both of Loki's ports reported two ports; `pf_stop_all` stopped it.
- **Definition of done 1.** `scripts/ops/test_authz_model.py` and `PortForwardTest` in `scripts/ops/test_auth_bootstrap_client.py` hold a listener on 38080 and on 34445 and stub `kubectl` to fail: both scripts exit non-zero, with and without `DRY_RUN=1` for authz-model, and neither listener gets a request. Run against `d7bb76811f`'s two scripts, the same tests fail, the listeners' included. The tests also check that the key goes to the port kubectl reported and that the forward is stopped when the run ends.
- **Definition of done 2.** `scripts/ops/lib/port-forward.test.sh` runs every case under each bash it finds, bash 3.2.57 and 5.3 here, each with `set -euo pipefail`: kubectl exits early, it binds `[::1]` only, it never prints a port, it prints it late, two ports, one of two ports reported, an ERR trap under `set -E`, the library sourced twice, and the refusals. All pass. With `pf_start` made to return before kubectl's line, it and `test_authz_model.py` fail.
- **Definition of done 3.** `scripts/ops/lib/test_port_forward_callers.py` reads every tracked shell script under `scripts/` and every workflow, and fails on a `kubectl port-forward` outside the helper unless its file is one of the five exceptions in the inventory's last row, each with its reason. Planted forwards in a script, on a line split with a backslash, in a workflow block and in a one-line `- run:` step fail it, and so does an exception that matches nothing. Over `d7bb76811f`'s tree it names the hand-written forwards this milestone moved. `scripts/run_tests.py` runs it for any change under `scripts/`.
- **t007.** The milestone's 8 test files passed 10 runs of 10, four at a time, next to two busy CPU loops.
- **Definition of done 4 (2026-12-28).** The first `deploy.yml` run whose `deploy` job ran on a commit carrying `11e38d6799` is run 52327425819 on `eb53e34e2499`, the run that pinned it in `d62aa7a5f3`; the `deploy` job of every earlier run since `11e38d6799` was skipped or never started. In its `deploy` job (161860967152), read step by step:
  - `seed bootstrap client`: `auth-bootstrap-client.sh` passed on its first attempt, with no `attempt 1 failed` line. It updated the `bex-bootstrap` client and nine other fixed clients. It refused `bex-obs` and `bex-openstatus` for their missing secrets, as the deploy of the pin before it (run 52253270615, `b7bae1633e48`) did too.
  - `apply authorization model`: `store bex exists`, `model unchanged`, `seed tuples already present`.
  - `unseal OpenBao + configure Kubernetes auth`: `already initialized`, then `already unsealed` for each of the three pods, on `127.0.0.1:35339`, `:43767` and `:36167`. These are kernel-picked ports from the helper, where the deploy before it read the fixed `38200` to `38202`. It then configured Kubernetes auth and wrote its four policies and roles.
  - No `##[error]` line anywhere in the job. The steps API reports all three steps `success`.
- **Points 1 to 3 again on 2026-12-28,** on `origin/main` `40c3817a35`: `test_authz_model.py` (3 tests), `test_auth_bootstrap_client.py` (10), `test_port_forward_callers.py` (5) and `port-forward.test.sh` under bash 3.2 and 5.3 pass.

## Decision record (2026-12-28): production's pin carries the change, the milestone closes

- **Affected:** w22/m1233/t008.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images` on `origin/main`, `d62aa7a5f3`, pins `eb53e34e2499`, and `git merge-base --is-ancestor 11e38d6799 eb53e34e2499` succeeds. The pin before it, `b7bae1633e48`, does not carry `11e38d6799`.
- **What was done.** The milestone moves from `blocked/` straight to `done/`, because the step-by-step read of point 4 ran in the same sitting (above).
- **Remaining gate:** none.

## Inventory (verified 2026-12-28)

35 sites in 21 scripts, plus `scripts/dev-env.sh` and one workflow. Paths are under `scripts/`; "chosen" means the kernel already picks the local port.

| Group | Sites |
| --- | --- |
| Sends an OpenFGA or Hydra credential (t002) | `ops/authz-model.sh:42`, `ops/auth-bootstrap-client.sh:91`, `secrets-verify.sh:136-138`, `logs-verify.sh:153,155`, `auth-verify.sh:46,48`, `ops/verify-sandbox-isolation-live.sh:363,366,369` and `:420` (chosen) |
| Sends an OpenBao credential (t003) | `ops/bao-endpoints.sh:37`, `ops/restore-openbao.sh:245`, `bao-verify.sh:37`, `secrets-verify.sh:139`, `.github/workflows/openbao-restore-drill.yml:165` |
| Sends another credential, port chosen (t004) | `ops/verify-tenant-isolation.sh:278`, `ops/lib/sandbox-measure.sh:387`, `ops/lib/verify-agent-retention.sh:109` |
| Sends none (t004) | `funnel-counters.sh:86`, `auth-verify.sh:44`, `logs-verify.sh:140,316`, `secrets-verify.sh:265`, `alerts-verify.sh:159`, `ops/request-logs-liveness.sh:82`, `alerts-unowned.sh:124` (chosen), `ops/alerting-heartbeat.sh:63` (chosen), `ops/lib/sandbox-measure.sh:326,357` (chosen) |
| Stays as it is, with a reason (t005) | `dev-env.sh:269` (a supervised forward on the ports the dev issuer and browser URLs name); the throwaway kind clusters of `verify-egress-meter.sh:146`, `verify-egress-gateway.sh:126`, `verify-sandbox-transparent-broker.sh:912` and `verify-ingress-tls.sh:41` |

## Source + Goal linkage

- **Source:** `/pm-brainstorm code simplification and quality improvement` 2026-12-28, item 1, reshaped by an independent verifier and filed by `/pm` at the user's request. The verifier moved the helper to `scripts/ops/lib` (`scripts/ops_boundary_guard.py`, ship gate 20, refuses it in `scripts/lib`), added three sites the proposal had missed, and replaced a definition of done that a kernel-chosen port makes impossible to test.
- **Evidence:** reproduced twice with a stub `kubectl` and a dummy key. With another process on 38080, `scripts/ops/authz-model.sh:42-48` sent `OPENFGA_PRESHARED_KEY` to it in its first readiness probe, because the probe carries the bearer and any HTTP answer counts as ready. Under `DRY_RUN=1` it then exited 0.
- **A second reason, apart from the first:** reading a forward's log too early was fixed one script at a time in `e5dff5697b`, `e8cd3c4700`, `aeda84c654` and `f1012f7bcc`. One helper holds that fix once. None of the four concerns credentials.
- **Reach:** `deploy.yml` runs `authz-model.sh` on a hosted runner, where nothing else holds the port. The exposure is an operator's own machine, where another forward, to another cluster for example, can hold it.
- **Goal linkage:** platform credentials reach only the service they are for ([ADR019](../../../../docs/ADR019-infra-credentials.md)).
- **Expected outcome:** a taken port ends a script with an error that names it, and the next port-forward bug is fixed in one place.
- **Why now:** the defect is live in scripts operators run by hand, and three of the four log-race fixes landed in the last week.
- **Collision:** [w22/146](../../done/146.md) is editing `scripts/logs-verify.sh`. Land after it, or rebase onto it.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard surface changes.
