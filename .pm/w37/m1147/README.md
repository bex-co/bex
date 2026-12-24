# w37 · m1147 — A static site's cached redeploy goes live within 5 s of its build command

**Worker:** worker37 **Goal:** a cached redeploy of the 30-byte static site stops waiting on three container ends that the API learns of a second late each, so both cached redeploys of a walk go live within 5 s of their build command, where on production pin `21240698efad` they took 4.4 s and 5.1 s (Render's public log: 4 s). **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Find what each container end on the path costs, and which cuts to take | 1h | — |
| [t002](t002.md) | The publish pod stages the site beside the upload, with no init container before it | 2h | t001 |
| [t003](t003.md) | The publish pod starts while the build's push is still being reported | 3h | t001 |
| [t004](t004.md) | Live check in `bex-canary` | 45m | t002, t003 |
| [t005](t005.md) | Simplify | 20m | t002, t003 |
| [t006](t006.md) | Test coverage | 45m | t002, t003 |
| [t007](t007.md) | Closeout | 10m | t004, t005, t006 |

Total: **7 tasks, ~8h**.

## Definition of done

1. Each cut t001 picks ships with a test that fails with the cut reverted. A cut t001 rules out is recorded here with its evidence, and its task is closed as abandoned.
2. What the publish keeps holding, each pinned by a test: a staging step that fails or is killed still fails the deploy under its own step name, a missing publish directory in Render's sentence (`Publish directory <dir> does not exist!`). A publish never reads as succeeded before its build's image phase did (`build.PushedImage`). The tenant's files are never staged or encoded in a container that holds the store credential. Signature admission (`Options.VerifyImage`) still covers the pod that runs or reads the tenant's image.
3. On production, a disposable free static site of w37/m1139's 30-byte shape in `bex-canary` gets a first deploy and two cached redeploys, and both cached redeploys are live within 5 s of their build command. Each deploy's build command's end, `Uploaded in`, live, and the publish pod's step times are recorded here and in [ADR029](../../../docs/ADR029-static-sites.md).

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/045](../done/045.md), 2026-12-24, after its walk on pin `21240698efad`. That note's two fixes shipped: `a7c7ea1dd7` ends a publish on its last step's exit and runs the pass that closes a release at once, and `10f79e2b47` runs the variants step beside the upload.
- **Findings at promotion** (`main` at `8fe8e298ef`; the walk is in [w37/045 § Unblocked, walked, and promoted](../done/045.md#unblocked-walked-and-promoted-2026-12-24-pin-21240698efad)):
  - **Where a cached redeploy's 4.4–5.1 s goes.** The push takes 0.6 s. The API reads the build pod's `push` exit 1.24–1.32 s after its `Uploaded in` line. The operator creates the publish Job within 10 ms of that. The API reads the publish pod's init container `extract` exit 1.16–1.78 s after the pod was created, and `variants`' and `upload`'s exits 1.0 s after that. The deploy row reads `live` 0.4 s later.
  - **The operator's part is already small.** `planePodDone` (`lego/operator/internal/controller/plane_wake.go`) wakes the App on `build.PushedImage` and on `publish.Stored`. What is left is the kubelet's report of three container ends and the publish pod's start.
  - **The kubelet finds a container's end by relisting the runtime every second**, unless the `EventedPLEG` feature gate is on. Production runs Kubernetes v1.35.12 on containerd 2.3.3. A cluster-wide kubelet change rolls every node, so t001 weighs it and does not make it.
  - **`extract` runs the tenant's image** (`extractContainer`, `lego/operator/internal/publish/publish.go`), as an init container before `variants` and `upload`. Its `sh -c` may be any shell the image carries, so a step beside it cannot count on `flock` or any bex binary in that image. Only the kubelet pulls that image, through `bex-registry-pull`, the build namespace's shared pull secret (`imagePullSecrets`). Signature admission selects the pod by `Options.VerifyImage`.
  - **The kubelet cannot pull an image that is not pushed yet.** A publish pod created before the push ends cannot stage by the kubelet's pull of `o.Image`. It would wait out the pull's back-off. So t003 needs a staging step that reads the image once it exists. Any registry credential that a container holding the tenant's files can read must grant the App's own repository only. Zot's htpasswd holds one entry per App (w37/m1146), and `bex-registry-pull` is shared.
  - **The pattern to reuse.** `10f79e2b47` moved `variants` from an init container to the pod's first container. It holds `/variants/running` locked while it runs, and `static-publish upload -variants-running` waits for that lock (`lego/operator/internal/staticpublish/upload.go`, `stepStartWait`). The pod still fails under the step's own name (`stepFailureFallback`).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), because a deploy's timing is customer-facing behavior. Render's public log goes from the build command's end to live in 4 s. [ADR029](../../../docs/ADR029-static-sites.md) owns the publish Job's shape.
- **Expected outcome:** a small static site's redeploy goes live a second or two sooner, within 5 s every time rather than straddling it. A static site's first deploy and a no-build publish also gain the cuts that apply to them.
- **Why now:** w37/045 shipped every cut the operator controls alone and still straddles its bar. What is left is in the publish pod's shape and the kubelet, which take design across several tasks.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard field, error or shape changes. The parity is the timing, which t004 measures, as w37/m1139/t005 did.
