# w22 · m1235 — A fixed pool that fell back to cpx returns to cx by itself once Hetzner creates the cx type

**Worker:** worker22 **Goal:** after a stock-out moves a fixed pool or the control plane onto its [ADR053 § Fallback](../../../../docs/ADR053-node-instance-types.md#fallback-fsn1-cx-stock-out) cpx template, a watcher probes for the cx type every day and moves the pool back right after a probe create succeeds, one pool at a time, workers before the control plane, with git as the pools' source of truth; after seven refusals in a row it hands the move to the user with the history. **Status:** done (every task done; t005's first scheduled run, 2026-12-29 06:17Z, read on production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Each fallback template names the cx template its pool returns to, and the validator's expected types can be flipped mechanically — **DONE** | 45m | — |
| [t002](done/t002.md) | The watcher's decision: from the overlay, the cluster and the probe history, one next step, with the user's ordering — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The probe, the cluster read and the repoint as code, with a dry run that makes none of them — **DONE** | 1h15m | t001, t002 |
| [t004](done/t004.md) | ADR053 § Fallback says what watches and moves pools back — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | The watcher runs daily in the cluster: a CronJob in `bex-capi` probes, moves the pool back and starts the roll (the user's answer of 2026-12-28: "尽量少用 github actions") — **DONE** | 1h | t003, t004 |
| [t006](done/t006.md) | Exercise: a dry run against production prints the probe and the repoint and makes neither — **DONE** | 45m | t003 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t005, t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

Total: **9 tasks, ~6h50m**.

## Definition of done

1. [ADR053 § Fallback](../../../../docs/ADR053-node-instance-types.md#fallback-fsn1-cx-stock-out) says what watches and moves pools back: where it runs, how its change reaches the cluster, the order it moves pools in, where the probe history lives and how the seventh refusal reaches the user. The sentence "Whether something should watch for cx stock and start such moves is the user's decision … the user has not asked for one" is replaced by the user's decision of 2026-12-28 (t004).
2. The watcher's decision logic has tests for a refused probe, a successful probe, a mid-roll stock-out and the seventh refusal, and for its order: one pool at a time, workers before the control plane (t002).
3. One exercise shows it end to end without touching a production pool: a dry run against production prints the probe and the repoint it would make and makes neither, or a dev-N or mock-cluster pool pointed at a cpx template moves to its cx template (t006).
4. It runs by itself: a scheduled run of the cx-return CronJob in production reads the cluster and, with every fixed pool on cx, ends with nothing to probe (t005). Amended 2026-12-28 from "a scheduled run on `main`" by the user's answer on t005: not GitHub Actions.
5. Git stays the pools' source of truth: the watcher never leaves the cluster running a template that `cluster.yaml` or `sandbox-pool.yaml` on `main` does not name. Git names each pool's cx template and declares its fallback (`bex.co/returns-to`); which of the two a pool runs is chosen in the cluster, and an apply of the overlay keeps that choice (`scripts/ops/capi-apply.sh`). Amended 2026-12-28 from "a repoint is a commit on `main` before anything is applied" by the user's answer on t005.

## Constraints (the user's, 2026-12-28)

- One pool at a time. Workers before the control plane. The control plane one member at a time, so etcd keeps quorum.
- Git stays the pools' source of truth (definition of done point 5).
- No production pool is touched to prove it (definition of done point 3).
- A new credential, GitHub secret, or CI job that can write to the repository or the cluster is the user's grant. A worker does not create it: ship what the repository can carry (logic, tests, a dry run) and park with the exact grant (t005). On 2026-12-28 the user granted the watcher's writes to the cluster, outside GitHub Actions ("尽量少用 github actions"); a new secret or external credential is still theirs (t005).
- A worker on this milestone creates no Hetzner server except, if its exercise needs one, a single probe exactly as ADR053 § Fallback "Moving back to cx" step 1 says: IPv6 only, no placement group, `start_after_create: false`, deleted by id at once and the 404 confirmed. Production is read-only for this milestone's workers.

## Triage findings (2026-12-28, `/loopx w22`, `main` at `ff31e56ad8`)

- **The premise holds.** No code watches for cx stock: nothing under `scripts/`, `.github/`, `infra/` or `lego/` creates a probe server or repoints a pool. `resource_unavailable` appears only in the rollout wait (`scripts/ops/wait-capi-rollout.sh`, which retries a refused surge Machine) and the `HetznerServerCreateRefused` alert's tests. Every move back so far was by hand: w22/m1232 took 6 probes for the control plane, and 12 probes plus 16 surge retries for `bex-sandbox`.
- **Today every fixed pool is on cx**, in git and in Hetzner. The overlay's KubeadmControlPlane names `bex-control-plane-k135` (cx33) and `bex-sandbox` names `bex-sandbox-k135-cx53-ipv4`. Hetzner listed, at 21:38Z (read-only): 3 cx33 control plane, 3 cx33 `bex-platform`, 2 cx33 `bex-tenant-burst`, 8 cx43 `bex-tenant-0`, 1 cx43 `bex-tenant-lg`, 1 cx53 `bex-sandbox` and 2 cx53 `bex-tenant-xl`, and no cpx or ccx server. So the watcher acts only after the next stock-out, and its first scheduled runs end with nothing to probe.
- **The fallback pairs in the overlay today.** The control plane keeps `bex-control-plane-cpx32-k135` beside `bex-control-plane-k135`. `bex-sandbox` keeps `bex-sandbox-k135-cpx42` and `bex-sandbox-k135-cpx42-ipv4` beside `bex-sandbox-k135-cx53-ipv4`: a cx return that is not same-size, because the node's images outgrew a cx43's disk (w22/m1232). `bex-platform`, `bex-tenant-lg`, `bex-tenant-burst` and `bex-tenant-0` have no cpx template; § Fallback step 1 adds one when a stock-out needs it. The pairing is prose today (the KCP comment, `sandbox-pool.yaml`'s comment, the validator's messages), so the watcher cannot read it (t001).
- **The validator pins three types by hand.** `scripts/clusterapi-validate.sh` wants cx33 for the control plane, cx53 for `bex-sandbox` and cx33 for `bex-tenant-burst`, and each message says to flip it during a stock-out. § Fallback step 2 and "Moving back to cx" step 2 put the flip in the same commit as the repoint, so the watcher must be able to write it (t001).
- **Out of scope by design:** `bex-tenant-0-overflow`'s cpx42 (ADR053 § Overflow onto cpx, which already hands its nodes back) and `bex-tenant-xxl`'s ccx43, which has no cx of its size.
- **What a scheduled home needs.** `app-cluster.yml` runs on a push to `main` that touches the overlay, or on `workflow_dispatch`, in environment `production-cluster`, which already holds `HCLOUD_TOKEN`, `BEX_SSH_PRIVATE_KEY` and `BEX_SSH_KNOWN_HOSTS` (`scripts/production-secrets.txt`). A push made with `GITHUB_TOKEN` starts no `push` workflow, so a job that commits the repoint must also dispatch `app-cluster.yml` (`actions: write`). `deploy.yml`'s `deploy` job and `go-line-bump.yml` already push to `main` with `contents: write`. `bex-sandbox`'s `sandbox-pool.yaml` is applied by hand (`kubectl apply -f`), not by `app-cluster.yml`. A job that holds a credential runs scripts only from `scripts/ops/` (`scripts/ops_boundary_guard.py`). Such a job does not exist, and it writes to the repository and the cluster, so it is the user's grant (t005).

## Source + Goal linkage

- **Source:** promoted from [w22/153](../../done/153.md), filed by the `/loopx w22` orchestrator on 2026-12-28 from the user's provisioning review (item 2): the user decided to build the watcher ("做和 land"), which answers ADR053 § Fallback's open question.
- **Goal linkage:** cost per customer on the cluster bex runs itself. [ADR053](../../../../docs/ADR053-node-instance-types.md) decision 2, the user's principle of 2026-12-27: autoscaling opens whatever type is in stock, planned growth opens cx, and cx replaces the rest once it can. `bex-tenant-0`'s overflow already hands its cpx42 back by itself (w22/m1231); this milestone does the same for the fixed pools and the control plane.
- **Expected outcome:** a pool that a stock-out moved to cpx returns to cx within a day of Hetzner creating the type, with nobody probing by hand. The fallback costs 2.3 to 4.4 times its cx type (ADR053 § Context): the control plane on cpx32 cost about $96 a month more than on cx33, and the sandbox node on cpx42 about $47 more than on cx53.
- **Why now:** stock-outs recur (ADR053 § Context lists seven since 2026-07-09), and each move back so far cost an hour or more of probes by hand. The user decided to build it on 2026-12-28.
- **Render parity omitted:** pure infrastructure, with no REST, GraphQL, MCP or dashboard surface.

## Unblock record (2026-12-29, `/loopx w22`)

- **Affected:** t005 step 3, then t009.
- **Source:** verified evidence. The gate was `date gate: 2026-12-29T07:00Z`, and `date -u` read 07:00:54Z when the worker started. Production's newest pin is `d5e57e0cee5b`.
- **Remaining gates:** none. Production stays read-only: the worker read the run and the live templates and wrote nothing.
- **Next:** record the run in t005 against definition of done point 4, run t009's pair check, and close.

## Closed 2026-12-29 (`/loopx w22`)

Every definition-of-done point holds:

1. ADR053 § Fallback names the cx-return CronJob, its schedule, the order, the `cx-return-history` ConfigMap and `CxReturnNeedsYou`; the old "the user has not asked for one" sentence is gone (t004).
2. `python3 -m unittest scripts/test_cx_return.py scripts/ops/test_capi_keep_live.py`: 43 tests OK on 2026-12-29 (t002, t008).
3. The production dry run printed the probe and the move for `bex-sandbox` and the control plane and made neither (t006).
4. The first scheduled run, Job `cx-return-29975417` at 2026-12-29 06:17:00Z, completed in 11 s with exit 0, deleted no leftover probe, printed `next: nothing to do: no pool runs a fallback`, and wrote no `cx-return-history` (t005).
5. Git names each pool's cx template, and t009's check found both declared pairs on their live templates.

At 07:02Z a scale-up of `bex-sandbox` from one Machine to two was being refused for cx53 in fsn1 (`resource_unavailable`). The pool still names its cx53 template, so this is not a fallback, and the 06:17Z run's result stands. If someone moves the pool onto `bex-sandbox-k135-cpx42-ipv4` with `cx_return.py fallback bex-sandbox` (ADR053 § Fallback step 2), the next daily run probes cx53.
