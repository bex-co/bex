# w33 · m804 — A Blueprint sync rolls each changed service once, with its `fromService`/`fromGroup` copies already set

**Worker:** worker33 **Goal:** one Blueprint sync opens at most one deploy per changed service, every release it starts already holds the variables the file copies (`fromService.envVarKey`, `fromGroup`), and an unchanged re-sync opens none. **Status:** done (2026-12-31)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A sync writes a service's changed and new env copies in one store write, with one projection, one audit row and at most one rollout (`w31/410`) — **DONE** | 35m | — |
| [t002](done/t002.md) | A key leaves `spec.Env` only in the same write that puts its copy in the store, and a sibling's `sync: false` copy is stored from the first deploy (`w31/411`) — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Prove both on a local dev environment: deploy counts per service and the variable present from the first pod — **DONE** | 35m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 3h10m**.

## Definition of done

- A sync that changes two existing `fromService.envVarKey` copies and adds a third on one service opens exactly one deploy for it, with no self-superseded canceled deploy, through MCP `deploy`, REST `POST /v1/blueprints/deploy`, `sync_blueprint`/`approve_blueprint` and GraphQL `syncBlueprint` (one shared path, `applyStackServices`).
- A sync that moves a literal into a `fromService.envVarKey` copy (or a `fromGroup` copy) opens at most one deploy, and no release of the service is ever created whose environment lacks the variable (checked on the `App` revisions and the projected Secret, not only the final state).
- A Blueprint whose consumer copies a sibling's `sync: false` literal stores the copy on the first deploy, and an immediate identical re-sync opens zero deploys.
- A failed copy write leaves the key on `spec.Env`.
- Replayed on a local `dev-N` (`scripts/dev-env.sh <N>`), then on `bex-canary` once production carries the commits; `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-06), item 4, checked against `HEAD` `b9a1f0b2ee` and Render's docs the same day; promotes and absorbs [w31/410](../../../w31/done/410.md) and [w31/411](../../../w31/done/411.md) (`/qa-find-bugs-mcp w31`, 2026-12-02).
- **Render reference:** render.com/docs/infrastructure-as-code: "Each push to the linked branch that modifies your Blueprint file triggers a deploy of any added or modified resources" (captured 2026-12-02 in [docs/render-artifacts/blueprint-pages.md](../../../../docs/render-artifacts/blueprint-pages.md#when-the-next-sync-runs)) and "Whenever you update a Blueprint, Render automatically redeploys any affected services to apply the new configuration" (read 2026-12-06). render.com/docs/blueprint-spec: a `fromService` `envVarKey` copy takes the referenced variable's value on each Blueprint sync (paraphrase; the section was read through a summary on 2026-12-06, not verbatim).
- **Not captured on Render:** how many deploys Render opens for one service in one sync. "A deploy of any … modified resources" is read as one per resource; bex opening N+1 self-superseding deploys and rolling a release without the copied variable contradict that reading and the copy's documented outcome.
- **Goal linkage:** ADR008 § Render parity first; ADR049 `render.yaml` parity ([docs/ADR049-render-yaml-parity.md](../../../../docs/ADR049-render-yaml-parity.md)).
- **Expected outcome:** no Blueprint sync serves traffic without a variable the file copies, and a sync of several copies costs one deploy, not N+1 canceled ones.
- **Why now:** `w31/411` serves live traffic with the copied variable missing on an ordinary second sync, and every cited line is unchanged at `b9a1f0b2ee` (`internal/secrets/copy.go:76-96`, `internal/apps/deploy.go:1631-1640`, `:4540-4543`).
- **Render parity:** included; Blueprint sync is a REST, GraphQL, MCP and dashboard surface (Manual sync and approve).


## Progress and replay gate

The copy write now merges all resolved values for a consumer in one quota-checked CAS and one release patch. The activity feed gets one action, while the workspace audit log keeps Render’s per-kind create and update events. Targeted tests cover a mixed generated/live batch, one deploy for two changed and one new key, no writes on quota refusal, a failed copy retaining the original literal, and a sibling seed copy present on create and unchanged on immediate re-sync.

The live replay needs an isolated w33 harness with OpenBao and a working local Kubernetes API. On 2026-12-08 the harness refused `bash scripts/dev-env.sh 33 status` because it accepts only slots 1–10, and the shared CAPD control-plane endpoint refused its readiness check. The mixed-copy regression now verifies that the copied binding and changed service settings reach one release, a failed copy preserves the preceding release, and an identical retry opens no new release. The local and production replays and closeout remain open.

## 解阻记录 2026-12-30（用户动作与复核证据，`/unblock w33` D1）

- **卡点已消失：** 用户当天把本机的 `fs.inotify.max_user_instances` 调到 1024（04:14 UTC 读到，`scripts/mock-cluster.sh` 要求 512）。`scripts/dev-env.sh` 自 `f9fd1e3321` 起接受 1 到 53，所以 `33` 可用。这个设置重启后失效；若读到低于 512，请用户重跑 `sudo sysctl -w fs.inotify.max_user_instances=1024 fs.inotify.max_user_watches=1048576`。
- **t002 的核心修复早已上线：** `55a75928ff`（2026-12-08）让变量留在 `spec.Env`，直到副本写入，生产当前的 pin 带着它。之后 Blueprint 的写入路径又改过多次（w34-routine/571、w34-routine/580、w36/034 至 w36/036、w7/m1093），行号已过时。
- **worker 下一步：** 先对照现有测试核实 t002 的两条验收，缺哪条补哪条；然后做 t003 的本地重放，再在 `bex-canary` 用一次性 Free 服务重放并删除。
- **对标依据：** 不变，仍是 Render 的“每个被修改的资源触发一次部署”。

## Results (2026-12-31)

**Rule:** one sync, one deploy for each service it changes, and every release starts with the variables the file copies. Each round below edited two copied values on the source and added a third copy, sent the file again, turned a literal into a copy, and sent it again.

- **Tests:** `TestABlueprintSyncDeploysAServiceOnceForAllItsCopies` runs the round on six entry points and reads the variables after every App write. Each of the three old behaviors, put back alone, fails it ([t006](done/t006.md)).
- **Local, `dev-33`** on the shared cluster, with an OpenBao of its own:
  - REST and MCP `deploy`; REST, GraphQL and MCP sync; approval through REST and MCP: one `blueprint_sync` deploy for each changed file and none for a repeated one. 21 deploys in all, none canceled.
  - Each deploy was one change of the App, whose `spec.env` and projected Secret together held every variable, and the first pod of each new release had them.
  - The dashboard's **Manual sync** and **Approve**: one deploy, listed as a Blueprint sync, with the copies in its pod. The sync's page lists the change to the consumer and links it.
  - With OpenBao out of reach the sync answered `503` while it planned: the literal and the deploy list stayed as they were. The same file afterwards opened one deploy.
  - The Blueprint file came from a local stand-in for a public repository, so nothing was pushed to GitHub.
- **Production, `bex-canary`** at `6a7307d2dd9f`, which carries `55a75928ff` and its follow-ups: 18 changed files through REST and MCP `deploy` and REST, GraphQL and MCP sync opened 18 deploys, all live, and 10 repeated ones opened none. Each new instance wrote hashes of its variables to its log as it started.
  - 17 of the 18 showed every copy from that first line. For `dep-dcritmr7ookc73f013qg` no line reached the logs within a minute, and the service was deleted before its variables were read another way. Eight more releases on the same entry point, read from the log and from the served page, all had them.
  - Fixtures, all Free, $0, 9 minutes at most: `srv-dcriqn37ookc73f01270`, `srv-dcriqmr7ookc73f0125g`, `srv-dcrisjf2ad5s73f2f0cg`, `srv-dcriumf2ad5s73f2f21g`, `srv-dcriumf2ad5s73f2f200`, `srv-dcriv0f2ad5s73f2f26g` and the Blueprints `exs-dcrisjf2ad5s73f2f0b0` and `exs-dcriv0f2ad5s73f2f250` (disposable). Each was deleted and answered `404`.
- **Render:** its public GitHub deployment records show one deploy for each service a sync changes, which the section above still calls not captured ([capture](../../../../docs/render-artifacts/github-deployments.md#how-many-deploys-one-blueprint-sync-opens)).
