# w22 · m1233 — A script sends a credential through a port-forward only after its own forward is up

**Worker:** worker22 **Goal:** every script that reaches a cluster service through `kubectl port-forward` uses one helper, so a key or token goes to that service and never to another process on the port. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | One port-forward helper in `scripts/ops/lib`, with its tests | 20m | — |
| [t002](t002.md) | The scripts that send OpenFGA and Hydra credentials use it | 30m | t001 |
| [t003](t003.md) | The scripts and the drill that send OpenBao credentials use it | 25m | t001 |
| [t004](t004.md) | The remaining port-forwards use it | 20m | t001 |
| [t005](t005.md) | A new hand-written port-forward fails a check | 20m | t002, t003, t004 |
| [t006](t006.md) | Simplify | 10m | t005 |
| [t007](t007.md) | Test coverage | 15m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~2h30m** of agent time.

## Definition of done

1. With `kubectl` stubbed to fail and another listener on 38080 and on 34445, `scripts/ops/authz-model.sh` and `scripts/ops/auth-bootstrap-client.sh` exit non-zero and the listener gets no request. The same tests fail against `d7bb76811f`.
2. The helper's tests pass under bash 3.2 and bash 5: `kubectl` exits early, it binds `[::1]` only, it never prints a port, it prints it late, and it forwards two ports.
3. Every site in the inventory below goes through the helper, or is on the guard's exception list with a reason. A raw background port-forward added to a script or a workflow fails the guard.
4. In the first `deploy.yml` run on production that carries the change, the authz-model, bootstrap-client and OpenBao steps succeed. Read each step: they are `continue-on-error`, so a green job does not show it.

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
- **Goal linkage:** platform credentials reach only the service they are for ([ADR019](../../../docs/ADR019-infra-credentials.md)).
- **Expected outcome:** a taken port ends a script with an error that names it, and the next port-forward bug is fixed in one place.
- **Why now:** the defect is live in scripts operators run by hand, and three of the four log-race fixes landed in the last week.
- **Collision:** [w22/146](../done/146.md) is editing `scripts/logs-verify.sh`. Land after it, or rebase onto it.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard surface changes.
