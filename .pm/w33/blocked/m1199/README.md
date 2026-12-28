# w33 · m1199 — A platform deploy rolls bex-api, the SSH gateway and the dashboard once each, in the order the release needs

**Worker:** worker33 **Goal:** a deploy replaces each control-plane component once, and no new gateway pod serves before its release's migrations and grants. **Status:** blocked (t001 to t005, t007 and t008 done; t006 waits for production's pin to carry `9989cf33ae` and for 24 hours of deploys after it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A deploy with an unchanged control-plane token leaves bex-api running — **DONE** | 10m | — |
| [t002](done/t002.md) | The agent image is pinned beside the platform images, so one Argo CD sync carries both — **DONE** | 35m | — |
| [t003](done/t003.md) | `operator-pins.sh` waits for bex-api, the gateway and the dashboard as it waits for the operator — **DONE** | 35m | — |
| [t004](done/t004.md) | A new gateway pod takes no session before its release's migrations and grants — **DONE** | 45m | — |
| [t005](done/t005.md) | `deploy.yml` stops restarting the three, and a check refuses the restarts' return — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](t006.md) | Read 24 hours of production deploys | 15m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 10m | t005 |
| [t008](done/t008.md) | Test coverage — **DONE** | 25m | t005 |
| [t009](t009.md) | Closeout | 10m | t006, t007, t008 |

Total: **9 tasks, ~3h25m** of a worker's time, waits for a deploy left out. The estimates are not measured.

## Definition of done

- Over 24 hours of production, starting after the first deploy that carries t005, each deploy that moves a pin makes one new ReplicaSet for each of bex-api, `bex-ssh-gateway` and the dashboard whose image moved. ReplicaSets a config commit makes do not count.
- In those deploys, no new gateway pod is Ready before its release's migrations and grants are in the database.
- A test shows a gateway of a release that adds a table and its grant waiting, not Ready, until bex-api has made both, and then serving.
- A test shows a rotated control-plane token reaching bex-api through one restart, and an unchanged one restarting nothing.
- `scripts/gitops-validate.sh` refuses a `deploy.yml` that restarts any of the four Deployments again.

## Shipped (2026-12-28)

Points 3, 4 and 5 of the definition of done hold in the code. Points 1 and 2 are t006's.

- **bex-api makes one roll (t001, t002, t005).** `cp-token-secret.sh` restarts it only for a new token. The agent image is pinned in `bex.yaml` with the others, so one sync carries both. `deploy.yml` waits where it restarted.
- **The wait (t003).** `operator-pins.sh operator | api | ssh-gateway | dashboard` is one function. It waits for the pinned digest and Argo CD's rollout. It restarts a Deployment once when that stalls, or when a Secret or ConfigMap its pods read at start changed. The operator still counts only what `env` and `envFrom` name, because it reloads the certificates it mounts.
- **The order (t004).** The gateway and `bex-log-forwarder` roll in bex-api's sync wave. bex-api grants after it migrates. The gateway answers `/healthz` 200 and `/readyz` 503 until both are there. The forwarder needs no such gate: it uses bex-api's own role and reads its settings again every 30 s.
- **t007 and t008 came before t006.** Neither needs production's read, so their `depends_on` now names t005. Three reviews read the whole diff for t007. For t008, each test was seen to fail with its fix undone in a copy: the gateway's wait and its readiness gate, bex-api's call, the older release's pod taking a grant back, two pods granting at once, the token's restart and its record, and a mounted Secret.
- **Still more than one roll, on purpose:** a release that adds a Secret or ConfigMap reference restarts that Deployment once after Argo CD rolled it, because a later step of the deploy may have written the Secret after the pods started. A manual rotation with a script that restarts a Deployment itself (`scripts/push-secret.sh` and others) is followed by one restart at the next deploy.

## Evidence (production, 2026-12-21 to 2026-12-28)

| component | ReplicaSets in 7 days | made by deploys | needed (27 pins) |
| --- | --- | --- | --- |
| bex-api | 97 | 94 | 27 |
| dashboard | 55 | 50 | 27 |
| `bex-ssh-gateway` | 53 | 50 | 27 |

- bex-api rolled four times in 18 of the 25 deploys that rolled in their window, and three times in 7. Three causes: `cp-token-secret.sh`, the agent image pinned in another file, and `deploy.yml`'s own restart.
- New gateway pods led the restart that follows the grants by 62 to 386 s (median 98).

## Source + Goal linkage

- **Source:** `/pm-brainstorm simplification and quality, performance improvement` 2026-12-27, item 1, checked and reshaped by an independent verifier. The verifier added t002 and t006 and replaced t004's design. [w5/196](../../../w5/done/196.md) fixed the same restart for the operator (`2a4e2f4a28`) and left bex-api out. [w8-routine/446](../../../w8-routine/done/446.md) named one roll per deploy as a follow-up.
- **Goal linkage:** the control plane every surface runs on stays up through a release ([ADR008](../../../../docs/ADR008-vision.md)); the deploy path loses three special cases.
- **Expected outcome:** about 110 fewer rolls a week, roughly 80 s off a deploy job of 7.5 to 12.5 minutes, and a release that adds a gateway table can no longer block itself.
- **Why now:** deploys run about four times a day, and the next release that adds a gateway grant would meet the deadlock t004 describes.
- **Limits, said plainly:** customers see almost nothing today. Seven days of deploys held 16 bex-api `503`s, none of them in the last deploy, and open sessions already drain for an hour. The value is a correct order and a simpler deploy.
- **Render parity:** no task. Nothing changes on REST, GraphQL, MCP or the dashboard's pages.
