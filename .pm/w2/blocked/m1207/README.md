# w2 · m1207 — A push payload up to GitHub's 25 MB deploys

**Worker:** worker2 **Goal:** every push GitHub can send reaches bex's deploy decision, without letting an unauthenticated caller exhaust bex-api's memory. **Status:** blocked (implemented in stash `loopx/w2/m1207`; it waits for the ship gate to pass on this host, w2/m1207 § Parked)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Large webhook bodies share one memory budget, before and after the signature](t001.md) | 20m | — |
| t002 | [The git webhook takes 25 MiB and answers 413 past it](t002.md) | 10m | t001 |
| t003 | [A failed push of any size GitHub sends can be redelivered](t003.md) | 10m | — |
| t004 | [The redelivery pass counts App deliveries bex answered 4xx, and an alert names them](t004.md) | 15m | — |
| t005 | [The security and webhook records state the new cap](t005.md) | 5m | t002, t003, t004 |
| t006 | [Render parity](t006.md) | 10m | t005 |
| t007 | [Simplify](t007.md) | 10m | t006 |
| t008 | [Test coverage](t008.md) | 15m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

Total: **9 tasks, ~1h45m**. `est` is a `/loopx` worker's own execution time, with focused test runs. It leaves out CI, the production pin and the waits for them.

## Definition of done

1. Correctly signed pushes of 1 MiB + 1 byte, 2 MiB + 1 byte and about 25 MB each deploy once, through the server's own wrappers (tests).
2. A body over the cap is answered 413, never a false 401 (test).
3. Eight concurrent unsigned 25 MB bodies stay inside the budget, those refused for want of room are answered 503, and small signed pushes sent meanwhile are still answered 202 (test).
4. The inbox worker holds no more large bodies at once than the same budget allows (test).
5. A push over 4 MiB that was answered 503 is redelivered. One whose payload cannot be read is given up on and counted, not retried without end (tests).
6. An App delivery answered 4xx raises the new counter and its alert (rule test), and the runbook says what to do.
7. On production, a push over 2 MiB of payload to a bex-owned fixture repository deploys.
8. ADR028 and ADR026 § 7c state the new cap; `go test ./...` in `lego/backend` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-24), item 3. Verified against Render and bex by an independent agent on 2026-12-25 and filed by `/pm to w2`.
- **Render, documented:** [deploys](https://render.com/docs/deploys): "Whenever you push or merge a change to that branch, by default Render automatically rebuilds and redeploys your service"; [GitHub](https://render.com/docs/github): "every push to its linked branch". Neither names a size limit; that is the whole basis.
- **GitHub, documented:** "[Payloads are capped at 25 MB](https://docs.github.com/en/webhooks/webhook-events-and-payloads)"; larger ones are not delivered. An answer that takes over 10 seconds [counts as a failure](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Git connections row of [ADR018 deployment sources](../../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** merging a long-lived branch or syncing a fork deploys, as any other push does.
- **Why now:** the loss is permanent. bex cuts the body at 1 MiB, the signature no longer matches, and an answer of 4xx is never redelivered (w37/m1141's definition of done), so the push is lost until the next one.
- **How often:** rarely. A commit is about 0.8 to 2 KB of payload, so 1 MiB takes roughly 510 to 1,300 commits, or about five commits of 3,000 files.
- **Reproduced on 2026-12-25** at `d0e1caa77c`: 1 MiB + 1 byte to 2 MiB answers `401 invalid or missing signature`; over 2 MiB the outer limit already answers 413.
- **Render parity task included** (t006): tenant-facing behaviour, with no new field.
- **Not here:** storing less than the whole body in the delivery inbox. A processed row is deleted, a failed one is kept for 7 days, and the worker needs the exact bytes for its replay digest.

## Parked (2026-12-25, `/loopx w2`): implemented, not landed

- **Where the work is:** stash `loopx/w2/m1207` in `/Volumes/nvme4tbfish/projects/bex2`, rebased on the park commit, one commit's worth: the code, tests, migration 0459, the alert with its rule test and Grafana panel, the runbook, ADR028 § 3, ADR026 § 7c, ADR018 and the filters artifact, and this milestone with w2/m1207/t001 to w2/m1207/t008 moved to `done/` with their records. What it does: `POST /v1/webhooks/git` reads a body up to 25 MiB and answers 413 past it; bodies over 1 MiB share a 64 MiB budget (503 when full), the inbox worker included; the redelivery pass reads a failed push's fields from GitHub's answer as a stream and counts each delivery bex answered 4xx once (`GitWebhookDeliveryRejected`).
- **Checked here:** the `apps`, `github`, `store` and `api` tests it reaches pass; ten fixes, each reverted alone, fail a test; `bash scripts/gitops-validate.sh` and `bash scripts/docs-links-validate.sh` pass. In the ship gate the backend suite, golangci-lint, deadcode, the CLI and the operator tests passed.
- **Why it could not land:** the change reaches the mobile suite (`mobile-test.yml` runs on `lego/backend/internal/store/*.go`), and on this host's Node v22.17.1 `a suspended database's insights say so, and recover once it answers` fails with `executing a cancelled action` on `main`'s mobile code too, three runs of three, while CI's newest Node 22 passes it: [w6/428](../../../w6/done/428.md). The pre-push hook refuses a tree without a passing gate. Earlier the same run found Docker Desktop read-only (`/Volumes/nvme4tbfish` full); that has cleared.
- **Next:** once w6/428 lands or the host runs a newer Node 22, `git stash pop` the stash, commit it as `fix(api): a push payload up to GitHub's 25 MB deploys, under one memory budget for large bodies (w2/m1207)`, run the gate and land it; then park the milestone again on the commit it gets, for w2/m1207/t009's walk on production.
