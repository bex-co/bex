# w37 · m1147 — A static site's cached redeploy goes live within 5 s of its build command

**Worker:** worker37 **Goal:** a cached redeploy of the 30-byte static site stops waiting on three container ends that the API learns of a second late each, so both cached redeploys of a walk go live within 5 s of their build command, where on production pin `21240698efad` they took 4.4 s and 5.1 s (Render's public log: 4 s). **Status:** blocked (t001, t002, t005, t006 done in `99bb6bd78e`; t004 waits for a production pin carrying it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Find what each container end on the path costs, and which cuts to take — **DONE** | 1h | — |
| [t002](done/t002.md) | The publish pod stages the site beside the upload, with no init container before it — **DONE** | 2h | t001 |
| [t003](t003.md) | The publish pod starts while the build's push is still being reported (only if t004's walk misses the bar) | 3h | t001, t004 |
| [t004](t004.md) | Live check in `bex-canary` | 45m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t002 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t002 |
| [t007](t007.md) | Closeout | 10m | t003, t004, t005, t006 |

Total: **7 tasks, ~8h**.

## Definition of done

1. Each cut t001 picks ships with a test that fails with the cut reverted. A cut t001 rules out is recorded here with its evidence, and its task is closed as abandoned. t001 held t003 behind t004's walk (§ Findings): if both cached redeploys meet the bar there, t003 closes as not needed with that walk as its evidence.
2. What the publish keeps holding, each pinned by a test: a staging step that fails or is killed still fails the deploy under its own step name, a missing publish directory in Render's sentence (`Publish directory <dir> does not exist!`). A publish never reads as succeeded before its build's image phase did (`build.PushedImage`). The tenant's files are never staged or encoded in a container that holds the store credential. Signature admission (`Options.VerifyImage`) still covers the pod that runs or reads the tenant's image.
3. On production, a disposable free static site of w37/m1139's 30-byte shape in `bex-canary` gets a first deploy and two cached redeploys, and both cached redeploys are live within 5 s of their build command. Each deploy's build command's end, `Uploaded in`, live, and the publish pod's step times are recorded here and in [ADR029](../../../../docs/ADR029-static-sites.md).

## Findings (t001, 2026-12-24)

- **Each container end, split into its parts.**
  - **The process's exit to containerd's event: 0–22 ms** (median 1–2 ms). This is `/tasks/exit`'s `exited_at` against the time `ctr -n k8s.io events` printed it, over 16 pods on the mock cluster's kind node (`bex-mgmt`, kubelet v1.37.0, containerd 2.3.4).
  - **containerd's event to the kubelet: up to one relist.** Without `EventedPLEG` the kubelet reads no event: it relists the runtime every second and acts on what changed. On production's tenant nodes `kubelet_pleg_relist_interval_seconds` averaged 1.003 s and `kubelet_pleg_relist_duration_seconds` 2–4 ms (`bex-tenant-lg`, a `bex-tenant-0` and a `bex-tenant-burst` node, 8,867 to 524,244 relists each).
  - **The kubelet to the API: a fixed part.** On the mock node the API watch saw a container's end 0.16–1.09 s after its exit: about 0.16 s fixed, plus the wait for the relist. On production the watch's way to this workstation adds to it.
- **The three ends on a cached redeploy's path.**
  - **The build pod's `push`** is a plain container end, read 1.24–1.32 s after `Uploaded in` on production. That is its relist wait, the fixed part, and the watch's way to this workstation.
  - **The init container `extract`** costs a whole relist cycle more than its own end. The relist that sees `extract` end starts `variants` and `upload` (on the mock node the next container was created 0.48–1.09 s after the init container's exit). Their ends wait for the next relist, exactly one period later. That is the 1.00–1.01 s between `extract`'s and `upload`'s ends on production.
  - **`upload`** is a plain container end again, followed by the operator and bex-api's 0.4 s.
- **The publish pod's start** (mock node, from the create call): sandbox created at 0.48–0.97 s, each container started 0.08–0.40 s (median 0.13 s) after it was created, one after another. Production's API keeps whole seconds only. Its kubelets serialize image pulls (`serializeImagePulls: true`), so `extract`'s pull of the built image queues behind any other pull on its node.
- **The method, to measure again.** Create a pod on a kind node. Record `docker exec <node> ctr -n k8s.io events` (`/tasks/start`, `/tasks/exit` with `exited_at`) and the receive time of each change from `kubectl get pod -w -o json --output-watch-events`, on the same host clock. Read the relist cadence on production with `kubectl get --raw /api/v1/nodes/<node>/proxy/metrics | grep kubelet_pleg_relist`.
- **t002: taken, shipped.** The staging step runs beside `variants` and `upload`, which wait on FIFOs it writes to (ADR029 § The staging step beside the upload). On the mock node, a pod of each shape, with the real `static-variants`, a 250 ms upload stand-in and `busybox` as the built image, had its upload's end seen 2.38 s (median, 1.78–2.49 s, 10 runs) after its creation as an init container, and 1.86 s (median, 1.33–2.39 s, 10 runs) beside it. The gain is the relist cycle between the copy and the upload, about 0.5 s on average. Applied to w37/045's walk (4.4 s and 5.1 s), it projects about 3.9 s and 4.6 s. An OOM kill mid-copy (a 48 Mi limit) left `extract` exit 137 and both steps exit 4 with nothing written, and the pod failed. A missing publish directory left exit 65 with Render's sentence.
- **t003: held behind t004's walk.** By its own test it is not ruled out: creating the publish pod before the push's end is read would hide the push's 1.24–1.32 s, and the pod's sandbox and helper starts. But the kubelet cannot pull an image that is not pushed yet. So the staging step would have to read the image from Zot itself: an OCI client, layers flattened with whiteouts and links as `cp -a` resolves them, a credential granting the App's own repository alone, and a publish pod alive for the whole build, which a failed build must remove. That is a design of its own. Whether it is needed is the walk's to say: t003 runs only if a cached redeploy on a pin carrying t002 misses 5 s. Its own Simplify and Test coverage then come with it. Basis: this milestone's own "Weigh doing nothing beyond t002", and t004's "A new cut if the bar misses: record the breakdown and park the milestone with what is left".
- **`EventedPLEG`: worth an item, parked on the user's sign-off (w37/051).** On v1.35.12 it is alpha and off (the kubelet's `kubernetes_feature_enabled{name="EventedPLEG",stage="ALPHA"} 0`). With it the kubelet acts on containerd's event stream rather than its relist, which would take up to a second (0.5 s on average) off every container end the API reads, two per cached redeploy after t002 (`push` and `upload`), and off every other pod's. Turning it on changes the kubelet configuration CAPI renders for every pool, which rolls every node of production.

## Parked (2026-12-24)

- **Shipped:** `99bb6bd78e` carries t002 with t001's findings, t005 and t006. The fix for main's red scripts suite went alone before it in `4abacc2d69`.
- **Gate:** pin must carry `99bb6bd78e`. Production runs the publish pod's earlier shape until then, so t004 has nothing to measure yet.
- **Next, once it does:** run t004. As the QA user in `bex-canary`, create a disposable free static site of w37/m1139's 30-byte shape, and give it a first deploy and two cached redeploys. Record each deploy's build command's end, `Uploaded in` and live, and each publish pod's step times: `extract`, `variants` and `upload` should all start in the pod's first second. Delete the site and confirm `404`.
  - If both cached redeploys are live within 5 s of their build command, close t003 as not needed with the walk as its evidence, record the figures here and in ADR029, and run t007.
  - If one is not, record the breakdown and take t003.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/045](../../done/045.md), 2026-12-24, after its walk on pin `21240698efad`. That note's two fixes shipped: `a7c7ea1dd7` ends a publish on its last step's exit and runs the pass that closes a release at once, and `10f79e2b47` runs the variants step beside the upload.
- **Findings at promotion** (`main` at `8fe8e298ef`; the walk is in [w37/045 § Unblocked, walked, and promoted](../../done/045.md#unblocked-walked-and-promoted-2026-12-24-pin-21240698efad)):
  - **Where a cached redeploy's 4.4–5.1 s goes.** The push takes 0.6 s. The API reads the build pod's `push` exit 1.24–1.32 s after its `Uploaded in` line. The operator creates the publish Job within 10 ms of that. The API reads the publish pod's init container `extract` exit 1.16–1.78 s after the pod was created, and `variants`' and `upload`'s exits 1.0 s after that. The deploy row reads `live` 0.4 s later.
  - **The operator's part is already small.** `planePodDone` (`lego/operator/internal/controller/plane_wake.go`) wakes the App on `build.PushedImage` and on `publish.Stored`. What is left is the kubelet's report of three container ends and the publish pod's start.
  - **The kubelet finds a container's end by relisting the runtime every second**, unless the `EventedPLEG` feature gate is on. Production runs Kubernetes v1.35.12 on containerd 2.3.3. A cluster-wide kubelet change rolls every node, so t001 weighs it and does not make it.
  - **`extract` runs the tenant's image** (`extractContainer`, `lego/operator/internal/publish/publish.go`), as an init container before `variants` and `upload`. Its `sh -c` may be any shell the image carries, so a step beside it cannot count on `flock` or any bex binary in that image. Only the kubelet pulls that image, through `bex-registry-pull`, the build namespace's shared pull secret (`imagePullSecrets`). Signature admission selects the pod by `Options.VerifyImage`.
  - **The kubelet cannot pull an image that is not pushed yet.** A publish pod created before the push ends cannot stage by the kubelet's pull of `o.Image`. It would wait out the pull's back-off. So t003 needs a staging step that reads the image once it exists. Any registry credential that a container holding the tenant's files can read must grant the App's own repository only. Zot's htpasswd holds one entry per App (w37/m1146), and `bex-registry-pull` is shared.
  - **The pattern to reuse.** `10f79e2b47` moved `variants` from an init container to the pod's first container. It holds `/variants/running` locked while it runs, and `static-publish upload -variants-running` waits for that lock (`lego/operator/internal/staticpublish/upload.go`, `stepStartWait`). The pod still fails under the step's own name (`stepFailureFallback`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), because a deploy's timing is customer-facing behavior. Render's public log goes from the build command's end to live in 4 s. [ADR029](../../../../docs/ADR029-static-sites.md) owns the publish Job's shape.
- **Expected outcome:** a small static site's redeploy goes live a second or two sooner, within 5 s every time rather than straddling it. A static site's first deploy and a no-build publish also gain the cuts that apply to them.
- **Why now:** w37/045 shipped every cut the operator controls alone and still straddles its bar. What is left is in the publish pod's shape and the kubelet, which take design across several tasks.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard field, error or shape changes. The parity is the timing, which t004 measures, as w37/m1139/t005 did.
