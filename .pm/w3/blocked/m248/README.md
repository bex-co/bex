# w3 · m248 — Git webhooks are acknowledged within GitHub's 10 s and redeploy out of band

**Worker:** worker3 **Goal:** every push webhook gets a `2xx` within GitHub's 10 s budget while the redeploys it triggers still happen exactly once; no delivery hangs for minutes or ends `502` on a rollout **Status:** blocked — t001, t002, t004, t005 done; t003 waits for the rollout of `f984ded79a` plus 24 h of edge logs

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Time every step of the webhook path and find what waits up to an hour — **DONE** | 1h | — |
| t002 | Acknowledge after claiming and persisting the delivery; redeploy from a worker — **DONE** | 2h | t001 |
| t003 | Production check: delivery durations and outcomes after the rollout | 20m | t002 |
| t004 | Simplify — **DONE** | 15m | t002 |
| t005 | Test coverage — **DONE** | 30m | t002 |
| t006 | Closeout | 10m | t003, t004, t005 |

## Definition of done

- The step that held deliveries for up to an hour is identified and fixed (or made unreachable), with evidence.
- `POST /v1/webhooks/git` returns `2xx` within 10 s for every accepted delivery; the redeploy work runs out of band with the existing replay protection (a redelivery never redeploys twice; a failed persist returns `5xx` so GitHub redelivers).
- After rollout, 24 h of edge logs show no `/v1/webhooks/git` request over 10 s and no `502` on rollouts; a push still deploys (recorded).

## Evidence (from `w3/046`)


Why: GitHub gives up on a webhook delivery after 10 s, yet the edge logs show `POST /v1/webhooks/git` requests running 30 s – 3 639 s and ending `502` when a bex-api rollout drains the pod (Loki `{namespace="bex-system"}` Traefik access lines, 2026-10-27 – 10-29, found by `w3/044`). The handler (`lego/backend/internal/apps/webhook.go:285` `ServeHTTP` → `redeployMatching`/`redeployCandidates`) does the redeploy work synchronously inside the request, so a slow or blocked step holds the connection, GitHub records the delivery as failed, and whatever was still running is cut at the next rollout — a push-to-deploy can silently not happen.

- Find what blocks for up to an hour (per-candidate Kubernetes writes, the delivery-claim DB row, blueprint sync intents) using bex-api logs at those timestamps.
- Acknowledge fast (claim the delivery, enqueue, `202`) and do the redeploy work out of band, the way blueprint auto-sync already enqueues intents; keep replay protection.
- Verify: a webhook delivery returns in < 10 s in production (GitHub delivery log) and a push still deploys; a regression test proves the handler returns before the redeploy work finishes.

## Findings (2026-10-30, loopx w3)

- **Duration distribution** (Loki Traefik lines, 10-28 – 10-29): most deliveries finish in < 5 s, but many take 5–19 s (over GitHub's 10 s budget, so GitHub marks them failed and may redeliver), and some end `502` at 30.3 s, 34.8 s, 60.0 s and five at **3 601–3 639 s** (10-28 starts 09:08, 09:21, 09:37; 10-29 starts 16:23, 16:24) — the ~1 h ones are not aligned with rollouts, so something inside the handler waits about an hour.
- **Why 502 rather than a slow 200:** bex-api's `http.Server.WriteTimeout` is 30 s (`internal/api/graphql_cost.go:30` `HTTPWriteTimeout`). A handler still running at 30 s can no longer write its response, but it is not cancelled, so it keeps working while Traefik waits and eventually records 502. Any delivery whose work exceeds 30 s is therefore reported as failed even when the redeploy happened.
- **Synchronous work on the request path** (`webhook.go:285` `ServeHTTP`): a full `Apps` list per scope (`repoCandidates`), `prepareCheckedPush` → `awaitChecks` (optimistic-lock patch + GitHub `ResolveCommit`, 30 s client timeout per call), `enqueueBlueprintAutoSyncIntents`, then `redeployCandidates` (per candidate: billing gate, `dispatchCheckedCommit`/`redeployFetched`). bex-api logs nothing for webhooks, so the 1 h step is not yet identified.
- **Sizing:** acknowledging fast means a durable per-delivery queue (claim → persist intent → `202`, worker performs the redeploys with replay protection), reusing the blueprint auto-sync intent pattern — more than an hour across several tasks; promote to a milestone when this note's turn comes, with a first task that adds per-step timing logs to find the 1 h wait.


## Source + Goal linkage

- **Source:** promoted from `w3/046` (2026-10-30), found by `w3/044`'s edge-log correlation.
- **Goal linkage:** V0 roadmap 1 (deploy on push): push-to-deploy must not silently drop.
- **Expected outcome:** GitHub stops recording failed/timed-out deliveries; pushes deploy reliably across bex-api rollouts.
- **Why now:** deliveries routinely exceed GitHub's 10 s and some hang an hour; any push landing on a rollout can be lost.
- **Render parity omitted:** the inbound git webhook is a bex extension (ADR018 § bex ahead of Render); no REST/GraphQL/MCP/UI shape changes.

## Correction + gate (2026-10-30 evening, loopx w3)

- **The slowness is episodic, not routine.** Edge logs per hour (Loki, `/v1/webhooks/git`): 10-29 00:00–13:59 and 18:00–23:59 and all of 10-30 to 19:59 — every delivery ≤ 1.1 s (≈ 2 300 deliveries); **10-29 14:00–17:59: 7 deliveries over 5 s** (10.2–30.3 s, and the two ~3 600 s ones that ended 502). Earlier windows recorded in `w3/done/046.md` (10-28 04:00–10:00) fit the same pattern. The "5–19 s routinely" in 046 came from reading only the bad windows.
- Instrumentation (`c8b90f83c`, `slow delivery … steps=[…]`) is in production since the 2026-10-30 18:07Z deploy; no slow delivery has occurred since, so no step is named yet.
- **Gate:** the next slow episode. When `slow delivery` lines appear (Loki `{namespace="bex-system", container="api"} |= "slow delivery"`), name the step (t001) and choose the fix: a targeted fix of that step and/or the asynchronous acknowledgement (t002). No user decision needed — a worker re-checks the logs.

## Unblock (2026-12-01, loopx w3): the gate cleared, `candidates` is the step

- **Source:** verified evidence. Production Loki was read on 2026-12-01 (read-only, via `scripts/fetch-app-kubeconfig.sh`). No user decision was needed, as the gate said.
- **Window covered:** Loki keeps 720 h. The oldest retained `bex-system` line is from 2026-11-01T01:16Z, so the window read is 2026-11-01T02:07Z to 2026-12-01T03:12Z. The stretch from 2026-10-30T20:00Z to 11-01T02:07Z aged out before anyone read it.
- **`slow delivery` lines** (`{namespace="bex-system", container="api"} |= "slow delivery"`, any container, case-insensitive): exactly **one**, at 2026-11-14T03:32:40Z: `total=6.717s ctxErr=<nil> steps=[scopes=2ms candidates=6.711s blueprintTargets=3ms]`. The edge recorded the same delivery as 6.733 s, `200`.
- **Edge** (Traefik `type=request`, `RequestPath="/v1/webhooks/git"`, same window): 57,876 deliveries (57,869 `200`, 4 `401`, 3 `502`). 16 took over 5 s or ended in 5xx:
  - 12 at 5.2–19.3 s, all `200`. Four were over 10 s: 11.0 s, 11.0 s, 14.1 s and 19.3 s.
  - Two `502` at 59.7 s and 60.0 s (2026-11-26 14:24Z).
  - One `502` at 3,600 s (2026-11-04).
- **Step named (t001): `candidates`.** It is an uncached, cluster-wide `List` of every App CR, read straight from kube-apiserver (`repoCandidates`, `internal/apps/webhook.go`). bex-api's client is `client.NewWithWatch`, with no informer cache. Every push runs the list once per scope, and `serveCheckSuite` (`internal/apps/checks_pass.go`) runs the same list on every completed check suite.
  - The two 11-26 `502`s are that list waiting out kube-apiserver's 60 s request timeout during an apiserver brownout. At 14:24:27.529 bex-api logged `internal error: the server was unable to return a response in the time allotted … (get apps.app.bex.co)`. That is the instant the 60.015 s delivery ended. Every other bex-api loop logged the same apiserver timeouts from 14:23 to 14:25.
  - No `slow delivery` line came with those `502`s, because only push deliveries are traced. They were non-push deliveries, most likely `check_suite`. The other untraced slow deliveries were non-push events too. The `check_suite` feedback path also reads GitHub inside the request: at 11-21 12:06Z a 5.2 s delivery ended as bex-api logged `agent-session CI feedback: read the checks of …: github: list check runs`.
  - Pushes lost: an `internal error` on the candidates list answers 5xx and does nothing. GitHub does not redeliver a failed delivery by itself, so whatever that delivery should have deployed never deployed.
- **The 3,600 s `502` is not webhook work.** It carried no `GitHub-Hookshot` user agent. Six browser `POST /graphql` requests also ended as `502` at 3,600 s in the same window (11-05, three on 11-17, 11-20 and 11-23). The cut happens between the edge and bex-api, outside any handler step, and needs its own item: filed as [w3/176](../../176.md).
- **Fix chosen: t002, the asynchronous acknowledgement, for every delivery that does work.** That covers push, delete, completed check suite, PR feedback and pull_request. A targeted fix of `candidates` alone cannot meet the definition of done:
  - The slow steps are external reads (kube-apiserver, GitHub). No bound inside the request keeps them under 10 s and still does the work.
  - In a brownout the synchronous design loses the delivery for good.

  So the handler keeps its fast refusals (signature, shape, multitenant manual key), stores the verified delivery durably and answers `202`. A worker then runs today's processing with the existing per-scope replay claims, and retries 5xx outcomes with backoff after the brownout.

## Park (2026-12-01, loopx w3): t003 waits for the rollout

- `f984ded79a` shipped t002 (the asynchronous acknowledgement), t004 and t005.
- **Gate:** production's pin must carry `f984ded79a`, and 24 h of edge logs must exist after that deploy (date gate 2026-12-02T12:00Z, which assumes the deploy lands within a few hours of the push).
- **Then (t003):** read `{namespace="bex-system", type="request", service="bex-api"} |= "/v1/webhooks/git"` from the deploy on. Expect no request over 10 s, no `502`, and pushes answered `202`. Read bex-api's `webhook:` lines for retries and give-ups, confirm one push deployed (a deploy row with trigger `new_commit`), and record the result. If the deploy landed later than the date gate assumed, park again with the date 24 h after it.
