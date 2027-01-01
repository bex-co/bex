# w33 · m1199 — A platform deploy rolls bex-api, the SSH gateway and the dashboard once each, in the order the release needs

**Worker:** worker33 **Goal:** a deploy replaces each control-plane component once, and no new gateway pod serves before its release's migrations and grants. **Status:** done (2027-01-01)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A deploy with an unchanged control-plane token leaves bex-api running — **DONE** | 10m | — |
| [t002](done/t002.md) | The agent image is pinned beside the platform images, so one Argo CD sync carries both — **DONE** | 35m | — |
| [t003](done/t003.md) | `operator-pins.sh` waits for bex-api, the gateway and the dashboard as it waits for the operator — **DONE** | 35m | — |
| [t004](done/t004.md) | A new gateway pod takes no session before its release's migrations and grants — **DONE** | 45m | — |
| [t005](done/t005.md) | `deploy.yml` stops restarting the three, and a check refuses the restarts' return — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Read 24 hours of production deploys — **DONE** | 15m | t005, t010 |
| [t007](done/t007.md) | Simplify — **DONE** | 10m | t005 |
| [t008](done/t008.md) | Test coverage — **DONE** | 25m | t005 |
| [t010](done/t010.md) | A new gateway pod waits for its release's newest migration, not only for tables and grants — **DONE** | 45m | t004 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t006, t007, t008, t010 |

Total: **10 tasks, ~4h10m** of a worker's time, waits for a deploy left out. The estimates are not measured.

## Definition of done

- Over 24 hours of production, starting after the first deploy that carries t005, each deploy that moves a pin makes one new ReplicaSet for each of bex-api, `bex-ssh-gateway` and the dashboard whose image moved. ReplicaSets a config commit makes do not count.
- In those deploys, no new gateway pod is Ready before its release's migrations and grants are in the database.
- A test shows a gateway of a release that adds a table and its grant waiting, not Ready, until bex-api has made both, and then serving.
- A test shows a rotated control-plane token reaching bex-api through one restart, and an unchanged one restarting nothing.
- `scripts/gitops-validate.sh` refuses a `deploy.yml` that restarts any of the four Deployments again.

## Shipped (2026-12-28)

Points 3, 4 and 5 of the definition of done hold in the code. Points 1 and 2 are t006's: [read on production](#second-reading-t006-2027-01-01-the-order-holds).

- **bex-api makes one roll (t001, t002, t005).** `cp-token-secret.sh` restarts it only for a new token. The agent image is pinned in `bex.yaml` with the others, so one sync carries both. `deploy.yml` waits where it restarted.
- **The wait (t003).** `operator-pins.sh operator | api | ssh-gateway | dashboard` is one function. It waits for the pinned digest and Argo CD's rollout. It restarts a Deployment once when that stalls, or when a Secret or ConfigMap its pods read at start changed. The operator still counts only what `env` and `envFrom` name, because it reloads the certificates it mounts.
- **The order (t004).** The gateway and `bex-log-forwarder` roll in bex-api's sync wave. bex-api grants after it migrates. The gateway answers `/healthz` 200 and `/readyz` 503 until both are there. The forwarder needs no such gate: it uses bex-api's own role and reads its settings again every 30 s.
- **t007 and t008 came before t006.** Neither needs production's read, so their `depends_on` now names t005. Three reviews read the whole diff for t007. For t008, each test was seen to fail with its fix undone in a copy: the gateway's wait and its readiness gate, bex-api's call, the older release's pod taking a grant back, two pods granting at once, the token's restart and its record, and a mounted Secret.
- **Still more than one roll, on purpose:** a release that adds a Secret or ConfigMap reference restarts that Deployment once after Argo CD rolled it, because a later step of the deploy may have written the Secret after the pods started. A manual rotation with a script that restarts a Deployment itself (`scripts/push-secret.sh` and others) is followed by one restart at the next deploy.

## Second reading (t006, 2027-01-01): the order holds

Unblocked on 2027-01-01: production's pin `6a7307d2dd9f` carries `a509aba0c9`, and the date gate (2026-12-31T16:00Z) had passed. Eight deploys carry t010, from 2026-12-30T08:49Z to 2027-01-01T01:57Z. The first five are the 24 hours the definition of done asks for.

| Pin | Run | Migrations it adds | bex-api is past migrations and grants by | First new gateway `listening` | In order |
| --- | --- | --- | --- | --- | --- |
| `d0abfb805cce` | 52710976433 | 0477 | 08:49:22.17 | 08:49:24.33 | yes |
| `39e121a2cb3b` | 52773551527 | 0478 | 15:21:17.13 | 15:21:18.15 | yes |
| `003121fb07fb` | 52842600466 | none | 21:47:02.19 | 21:47:10.44 | yes |
| `852a2b2747cb` | 52856833467 | none | 23:17:08.99 | 23:17:12.55 | yes |
| `7b83507c8c7c` | 52907303124 | 0479, 0480 | 05:43:24.69 | 05:43:25.55 | yes |
| `8f3f6ddb2044` | 52959951408 | 0481 to 0484, and a grant | 12:18:52.67 | 12:18:53.84 | yes, **after it waited** |
| `1c55e0776e65` | 53016360749 | 0485, 0486 | 18:51:39.76 | 18:51:40.50 | yes |
| `6a7307d2dd9f` | 53068898394 | none | 01:57:13.09 | 01:57:16.20 | yes |

- **Point 2 holds, and one deploy shows the gate at work.** In `8f3f6ddb2044` a new gateway was up 9 s before its release's grant. It logged `not Ready until its database has this release's migrations and grants` at 12:18:43.60, bex-api logged the grant at 12:18:52.67, and the gateway listened at 12:18:53.84.
- **Point 1 still holds.** Each of the eight made one ReplicaSet of each of the three for its pin. One made a second of bex-api's: somebody changed the Secret `bex-stripe` by hand at 04:39:12Z on 2026-12-31 and restarted bex-api, and the next deploy restarted it once more and named that Secret. This is the "on purpose" case above, so t006 leaves that deploy out of the count. The other new ReplicaSets in those days came from that restart by hand and from config commits.
- **No gateway exited or stalled.** No `database preflight` line in Loki, no container restart of a gateway or bex-api pod in three days of Prometheus, and all eight runs succeeded with `not restarted` for the gateway.
- **How each value was read:**
  - ReplicaSets: taken, from the objects themselves. `listening`, `not Ready` and the grant of `8f3f6ddb2044`: taken, from Loki.
  - Migrations and grants, the other seven: inferred, from `Managed OIDC issuer on`, a line bex-api prints in the same sequence after both. They ended at that time or earlier.
  - Gateway Ready: taken for the last deploy only (01:57:17Z). For the other seven it is lost, because their pods are gone and Prometheus holds no Ready times. It is inferred to be no earlier than `listening`, because `/readyz` answers 503 until the statement before that line.
  - The line t006 expected in the first deploy, bex-api's grant of `schema_migrations`, never came. The role had the grant already. Inferred: the deploy before it (run 52658469245) had rebased its checkout onto `a509aba0c9` to push its pin, and its own grants step then ran from that tree.

**Correction to the first reading below.** It took bex-api's `PLATFORM Meta` line for the first one after the migrations. bex-api prints it before it opens the database; `8f3f6ddb2044` shows 9.6 s between that line and the grant. Read again with the right line, bex-api was past its migrations by 06:45:47.83, 13:20:36.27 and 19:51:07.55, and by 02:23:27.59 in the deploy watched as it rolled. The first deploy stays out of order, and the second and the watched one in order. The third cannot be told: its gateway turned Ready between 19:51:07.37 and 19:51:08.67. None of the four carried t010.

## First reading (t006, 2026-12-30): one roll holds, the order does not

The gate had cleared: production's pin `6bf2db0d4fd7` carries `9989cf33ae`. The window is the 24 hours after run 52405183257, which finished on 2026-12-28 at 23:38:31Z. That run is the first with the new steps, and restarted bex-api, the gateway and the dashboard once each to record their inputs, as expected.

| Pin | Run | New ReplicaSets (bex-api, gateway, dashboard) | Migrations it adds | bex-api is past them by | First new gateway Ready | In order |
| --- | --- | --- | --- | --- | --- | --- |
| `d5e57e0cee5b` | 52463298894 | 1, 1, 1 | 0471 | 06:45:47.7 | 06:45:39.5 to 06:45:40.3 | **no** |
| `e8d740059970` | 52524032856 | 1, 1, 1 | 0472, 0473 | 13:20:36.1 | 13:20:39.0 to 13:20:40.1 | yes |
| `6bf2db0d4fd7` | 52595412977 | 1, 1, 1 | 0474 | 19:51:07.3 | 19:51:08 | yes (corrected above: cannot be told) |

- **Point 1 holds.** All three images moved in each deploy, and each made one ReplicaSet. All three run logs say `not restarted` for the operator, bex-api, the gateway and the dashboard. Two more ReplicaSets in the window came from config commits, by the difference between the templates: the gateway's at 03:12:53Z (connection and memory limits) and bex-api's at 08:55:04Z (`BEX_ACME_DELEGATION_ZONE`). That confirms what [w33/042](../../done/042.md) saw.
- **Point 2 does not hold.** In the first of the three deploys a new gateway was Ready seconds before its release's migration ran. t004 made the gateway wait for tables and privileges, and a migration that adds a column to an existing table changes neither. Nothing failed: the gateway's queries do not name that column, and its logs hold no SQLSTATE 42xxx in the window. They can name such a column, though: 15 migrations of December 2026 added one to a table the gateway uses, and two of them (0457, 0461) columns that `GetAgentSession`, which the gateway calls, reads. t010 closes this.
- **One more deploy, watched as it rolled,** after the window and still without t010: pin `bb57edb6331b`, run 52658469245, migrations 0475 and 0476. One ReplicaSet each, `not restarted` for all four, and in order: bex-api was past its migrations at 02:23:27.4 and the first new gateway was Ready at 02:23:34. So without t010 the order is a race that most deploys win.
- **How each value was read:**
  - ReplicaSets: taken, from the objects themselves, which production still had. Prometheus gives the same count for the window: 4, 4 and 3.
  - `not restarted`: taken, from the run logs.
  - Gateway Ready: taken for the last deploy only. The older pods are gone, so for the other two it is inferred: after the new pod's `listening` line and before the old pod's `terminated` line, since the Deployment ends no old pod before a new one is Ready.
  - Migrations: inferred for all three, and from the wrong line, as corrected above. bex-api does not log them; its first line was taken to come after them, and in the watched deploy less than a second after its container started. When its container started in the first deploy is lost.
  - Grants: nothing to read. None of the three releases adds one, and no gateway logged that it waited.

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
