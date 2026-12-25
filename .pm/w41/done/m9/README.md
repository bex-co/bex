# w41 · m9 — Each instance reads a Managed OIDC token of its own, so bex's tokens carry Render's `jti`

**Worker:** worker41 **Goal:** every container bex runs for a service reads its own tokens, signed with a `jti` of its own, at the same path as today (`/var/lib/render/oidc/<file>`). This covers every instance, the instance a rolling deploy starts, each cron run, the pre-deploy step and the initial deploy hook. A node driver writes them into the pod's memory before the container starts and keeps them fresh, as Render's OIDC Daemon does. Anthropic's single-use check (`check_jti`, on by default) and OpenAI's opt-in "Prevent assertion replay" then apply to a bex token as to Render's. A build's token carries a `jti` too. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR116 D9 records per-instance delivery through a CSI driver, its refresh cadence and the `jti` — **DONE** | 45m | — |
| [t002](done/t002.md) | The signer signs a UUID `jti` on request, and the shared Secret's tokens stay without one — **DONE** | 30m | t001 |
| [t003](done/t003.md) | bex-api signs a pod's own tokens for the pod that proves it is that pod — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The node driver `managed-oidc.csi.bex.co` writes a pod's tokens before it starts and refreshes them — **DONE** | 2h | t003 |
| [t005](done/t005.md) | The driver runs on every node that runs tenant workloads, in production and kind — **DONE** | 1h | t004 |
| [t006](done/t006.md) | A new release mounts the driver's volume in every container, and the shared Secret serves only the releases decided before — **DONE** | 1h30m | t004 |
| [t007](done/t007.md) | A build's token carries a `jti`, and each build attempt reads its own — **DONE** | 30m | t002 |
| [t008](done/t008.md) | Kind proof: distinct `jti`s per instance, and each instance's token is exchanged once with a replay-checking verifier — **DONE** | 1h15m | t005, t006, t007 |
| [t009](done/t009.md) | ADR116 D3, ADR018, the docs ledger and FUTURE-MAYBE drop the gap — **DONE** | 30m | t008 |
| [t010](done/t010.md) | Render parity — **DONE** | 30m | t009 |
| [t011](done/t011.md) | Simplify — **DONE** | 15m | t010 |
| [t012](done/t012.md) | Test coverage — **DONE** | 30m | t010 |
| [t015](done/t015.md) | Turn per-instance delivery on once a pin carries the driver — **DONE** | 30m | t012 |
| [t013](done/t013.md) | Production walk in `bex-canary` — **DONE** | 45m | t011, t012, t015 |
| [t014](done/t014.md) | Closeout — **DONE** | 10m | t013 |

Total: **15 tasks, about 12h10m**.

## Definition of done

- **A token per instance.** Two instances of one service each read a token at `/var/lib/render/oidc/<provider>.jwt` whose `jti` is a different UUID. So do the instance a rolling deploy starts, a cron run and the pre-deploy step. An SSH session reads its instance's token. Each container's file variable (`AWS_WEB_IDENTITY_TOKEN_FILE`, `ANTHROPIC_IDENTITY_TOKEN_FILE`, `OPENAI_IDENTITY_TOKEN_FILE`, `GOOGLE_APPLICATION_CREDENTIALS`, `MONGODB_ATLAS_IDENTITY_TOKEN_FILE`) and path are unchanged.
- **Single use holds.** A test exchanges each instance's token once with a verifier that refuses a `jti` it has already seen, as Anthropic's `check_jti` does, and every exchange passes. The same verifier refuses a second exchange of one token.
- **`jti` on every new token.** Every token the driver writes, every build token and `/api oidc-test-token`'s token carries `jti`, a UUID v4 that is new for each signing. Each provider's file holds its own token and `jti`, and the `.jwt` and legacy names of one provider hold the same token. The shared `<app>-oidc` Secret carries no `jti`. It still serves a release decided before this milestone until that release's next deploy.
- **Before start, then fresh.** A container does not start before its token files exist. The driver replaces them at t001's cadence, and a reader never sees a partial file. A downgraded workspace's running pods stop getting new tokens and keep the ones they hold, as ADR116 D9 says today.
- **Not in etcd.** A release deployed after the change keeps no runtime token in any Secret.
- **Docs.** ADR116 D3 and D9, the ADR018 § Identity, workspaces & account: Managed OIDC row and the `oidc` row of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) say each instance reads its own token with a `jti`, and drop the gap. The `.pm/FUTURE-MAYBE.md` memory-only entry is updated to cover only what is left: builds.
- **Live.** On production, in `bex-canary`, two instances of one service and a redeploy's new instance each read a token with its own `jti` (t013).
- **Suites.** These pass:
  - `go test ./...` in `lego/backend`;
  - `make test` and `make lint` from `lego/operator/`;
  - `bash scripts/oidc-issuer-verify.test.sh`, t008's kind script and its self-test;
  - `bash scripts/docs-links-validate.sh`.

## Source + Goal linkage

- **Source:** [w41/017](../../done/017.md), filed by [w41/m7/t001](../../done/m7/done/t001.md) on 2026-12-22 and promoted by `/loopx w41` on 2026-12-23 at `origin/main` `b3e26cad75`.
  - **Render.** render.com/docs/oidc § Standard JWT claims (hash `cbcf7e0e3504`): `"jti": "8b7696d4-40d4-4bb6-a26a-36ad32f47a21"`, "A unique token ID, represented as a UUID string". Render's [build write-up](https://render.com/blog/how-we-built-render-oidc) (re-read 2026-12-23) says a few things:
    - "We've started running a service outside of each runtime container called the OIDC Daemon", which "has the ability to generate and sign OIDC tokens".
    - It "writes all of those tokens to the shared directory before the service ever starts". That directory is in the host's `/dev/shm`, behind "a read-only bind mount".
    - "the Daemon keeps watching the files and updates them periodically". The keys "need to be refreshed every few minutes".
    - It says neither whether each instance holds its own token nor how `jti` is assigned.
  - **Anthropic.** [WIF reference](https://platform.claude.com/docs/en/manage-claude/wif-reference) (re-read 2026-12-23):
    - § JWT verification: "An assertion that carries a `jti` claim can be exchanged only once for each issuer … The issuer's `check_jti` field (enabled by default) controls this check. Assertions without a `jti` claim are not subject to it."
    - § Troubleshoot a failed exchange: "A workload that resends the same JWT (a retry loop, or a refresh that rereads an unrotated token) fails on the second exchange … the reason `jti_reused`. To fix this, mint a fresh assertion for each exchange."
    - § Environment variables: the SDK "rereads this file on every exchange".
  - **OpenAI.** [Workload identity federation](https://developers.openai.com/api/docs/guides/workload-identity-federation): "Prevent assertion replay" accepts a `jti` once until the assertion expires, and it is off by default. AWS STS, Google STS and MongoDB Atlas document no replay check.
  - **bex at `b3e26cad75`:**
    - `Issuer.Mint` (`lego/backend/internal/oidcissuer/issuer.go:129`) signs ten claims and no `jti`, as [ADR116 D3](../../../../docs/ADR116-managed-oidc.md#d3--claims) records.
    - The minter writes one `<app>-oidc` Secret for each service (`lego/backend/internal/managedoidc/minter.go:174`) and refreshes it every 20 minutes. The operator mounts that Secret read-only at `/var/lib/render/oidc` in every container of the release (`managedOIDCVolume`, `lego/operator/internal/controller/managed_oidc.go:231`; ADR116 D9). So every instance, cron run, pre-deploy step and SSH session reads one token.
    - A build reads `<app>-oidc-build`, copied as `bld-<app>-oidc`, which is generation-scoped to the build (ADR116 D12). Its Job allows 2 retries (`build_failure_policy_envtest_test.go:63`).
    - Node agents already ship in the operator image and kustomize tree (`lego/operator/cmd/egress-meter`, `lego/operator/config/egress-meter`). A CSI node plugin with `csi-node-driver-registrar` already runs in production (`deploy/gitops/base/sfs-csi-nfs.yaml`).
    - Tenant namespaces enforce Pod Security `baseline` (`lego/backend/internal/store/namespaces.go:723`), which admits `csi` volumes. `bex-operator-workloads` (`deploy/gitops/base/operator-workload-admission.yaml`) admits the operator's workloads volume by volume, so it needs the new one. The build Jobs' policy admits only emptyDir and Secret volumes.
    - Production runs Kubernetes 1.35, which has ephemeral inline CSI volumes, `tokenRequests` and `requiresRepublish`.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render's token carries `jti` and bex's does not. A provider's replay protection, which Render's users get, never applies to a bex token. The ADR018 Managed OIDC row names this gap.
- **Expected outcome:** each bex token carries Render's eleven claims, and each container holds its own token. An Anthropic issuer with `check_jti` on accepts each instance's first exchange of each token, and refuses a stolen token's replay.
- **Why now:** [w41/m7](../../done/m7/README.md) shipped every other claim Render signs, and the production walk passed on 2026-12-23. `jti` is the last claim missing, and it needs the delivery change first.
- **Design (the note's open choices, decided for parity at promotion; t001 records them in ADR116):**
  - **A CSI node driver, Render's OIDC Daemon in Kubernetes' shape.** `managed-oidc.csi.bex.co` is an ephemeral inline CSI volume. A DaemonSet on each node writes a pod's tokens into a host tmpfs directory of its own and bind-mounts it read-only at `/var/lib/render/oidc`. Kubelet calls NodePublishVolume before the container starts, and `requiresRepublish` calls it again periodically for the refresh. That is the write-up's daemon outside the container, its in-memory host directory, its read-only bind mount and its "before the service ever starts". The other options were rejected:
    - **A Secret for each pod:** a Deployment's template names one Secret, a new pod's name is unknown until it exists, and the kubelet's Secret sync takes about a minute, so a new instance would start before its token.
    - **A sidecar writer:** it would add a container to the tenant's pod. It would count against the instance's resources, show in its metrics, logs and exec, and need the tenant pod to reach bex-api.
    - **Kubernetes' projected ServiceAccount tokens:** they come from the cluster's issuer, not `oidc.bex.co/<tea>`, and carry Kubernetes' claims, not Render's.
  - **The driver holds no key.** bex-api still signs, as ADR116 D9 decided ("the operator holds no key"). The CSIDriver's `tokenRequests` gives the driver the pod's own ServiceAccount token. bex-api reviews that token (TokenReview), takes the pod's name and uid from it, and reads the Pod. It signs from the App's subject, the plan label and the volume attributes in that Pod's own spec, which the operator wrote. It never signs from what the driver claims. A node can therefore obtain tokens only for pods the kubelet runs there.
  - **Each pod signs from its own template.** Today an old pod reads files written for a newer decision (ADR116 D10 and D11 residuals). A pod's volume attributes record its own release's providers, file names, Atlas audience and GCP inputs, so a rollout's old and new pods each read their own release's files, and those two residuals go away.
  - **Refresh "every few minutes".** The driver mints again once a pod's files are 5 minutes old, the value t001 records. Kubelet's republish runs about once a minute. A token lives 60 minutes, and a refresh failure keeps the old files. A short cadence narrows Anthropic's `jti_reused` window: "a refresh that rereads an unrotated token". t001 may pick another value from evidence. It is a decision the user will meet.
  - **`jti` is a UUID v4** (`github.com/google/uuid`), new for each signing, as in Render's example. The shared Secret stays without one. A release decided before the change keeps its Secret volume until its next deploy, because a decision never rolls a running release (ADR116 D9). A `jti` on that shared token would get every instance but the first refused.
  - **Builds keep their Secret.** A build's token already belongs to that build alone (generation-scoped), and the build Jobs' admission policy admits only Secret and emptyDir volumes. t007 adds the `jti` and gives a retried attempt a fresh token.
  - **Residual, recorded rather than built:** two processes in one instance that each exchange the same file with Anthropic before it rotates are refused `jti_reused` on the second. Examples are gunicorn or Puma workers, a Node cluster, and an SSH session's test exchange after the app's. The issuer's `check_jti` can be turned off. Render's per-instance file would behave the same; Render does not say. t001 records this in D9, and t013 reports it among the decisions.
- **Render parity task included (t010):** the token file in every container and build is tenant-facing. Managed OIDC has no REST, GraphQL, MCP or dashboard field (ADR116 D8), so no API surface changes.
- **Production walk (t013):** needs a production pin that carries t001–t012, then t015, which wires the driver in once a pin's image has its binary (added 2026-12-23: Argo applies a manifest at the push, the image moves at the pin, `scripts/manifest_flag_guard.py`), then a pin that carries t015. The milestone parks on each pin in turn.

## Unblock (2026-12-23): production carries `953355a2f4`

- **Affected:** w41/m9/t015, then w41/m9/t013 and w41/m9/t014.
- **Source:** verified evidence, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `f367d6a6a3` (pin `c021b2d71208`), and `git merge-base --is-ancestor 953355a2f4 c021b2d71208` holds. `git show c021b2d71208:lego/operator/cmd/oidc-csi/main.go` exists, and the pinned operator image (`ghcr.io/bex-co/bex-operator@sha256:29f7b302c745…`, which `bex-controller-manager`, `bex-api`, `bex-egress-meter` and `bex-listener-reader` run) has the `COPY /workspace/oidc-csi /oidc-csi` layer.
- **Chosen behavior and scope:** none changes. t015 wires the driver in as its steps say, and the milestone parks again on a pin carrying that commit.
- **Remaining gate:** a production pin that carries t015's commit, for t013's walk in `bex-canary`. t014 closes the milestone after.
- **Next:** ship t015 ([its record](done/t015.md)), park the milestone on ``pin must carry `<t015's commit>` ``, then walk t013.
- **Outcome (2026-12-23):** t015 shipped in `8c0ff451af` ([its record](done/t015.md)), which runs the driver in `config/default` and sets `BEX_MANAGED_OIDC_INSTANCE_TOKENS=true`. Argo applies it at the push, on the pinned image that already carries `/oidc-csi`. The milestone parks again on ``pin must carry `8c0ff451af` `` for t013's walk.

## Unblock (2026-12-24): production carries `8c0ff451af`

- **Affected:** w41/m9/t013, then w41/m9/t014.
- **Source:** verified evidence, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `a080e26fbd` (pin `5582f3d1acad`), and `git merge-base --is-ancestor 8c0ff451af 5582f3d1acad` holds. On production the CSIDriver `managed-oidc.csi.bex.co` exists, the `bex-oidc-csi` DaemonSet runs 9 of 9 pods, and the manager sets `BEX_MANAGED_OIDC_INSTANCE_TOKENS=true`.
- **Chosen behavior and scope:** none changes.
- **Remaining gate:** none. t013 walks it in `bex-canary`, and t014 closes the milestone if every definition-of-done item holds.
- **Next:** walk t013 ([its record](done/t013.md)), then t014.
- **Outcome (2026-12-24):** t013 walked it on pin `5582f3d1acad`: four instances and two pre-deploy steps, all in user namespaces, each read its own `jti`, a refresh replaced a token after 308 s, and `oidc-issuer-verify.sh` passed every check this milestone owns. t014 closed the milestone.
