# w4 · m200 — Preserve logical records in mixed stdout/stderr pod logs

**Worker:** worker4 **Goal:** complete stdout and stderr records survive live/fallback pod-log reads without joining or splitting their message bytes. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Prove complete-record framing at the Kubernetes log producer — **DONE** | 50m | — |
| t002 | Build and pin the proved producer artifact through the worker-image workflow — **DONE** | 55m | w4/m200/t001 |
| t003 | Audit and verify the global producer consumers and temporal options — **DONE** | 50m | w4/m200/t001 |
| t004 | Verify the producer artifact through the real pod API and live dashboard — **DONE** | 45m | w4/m200/t002, w4/m200/t003 |
| t005 | Render parity — **DONE** | 20m | w4/m200/t004 |
| t006 | Simplify — **DONE** | 15m | w4/m200/t005 |
| t007 | Test coverage — **DONE** | 50m | w4/m200/t005 |
| t008 | Closeout — **DONE** | 20m | w4/m200/t006, w4/m200/t007, w4/m199/t006 |

## Definition of done

- Repeat the quiet owned Free Python fixture from [finding.md](finding.md): short stdout, short stderr, a 48,065-byte stdout-only JSON control, and a 48,067-byte stdout JSON surrounding an independent 89-byte stderr line. Both larger batches produce exactly the **five complete expected messages** through SSE and generic REST/GraphQL history. In particular the mixed pair is intact 48,067 + 89 bytes; neither the 32,857-byte joined prefix nor the 15,299-byte orphan suffix exists.
- Repeat after a fresh page load/new live connection. The 24 KB control remains complete. Preserve original message bytes, instance and first-chunk logical timestamps; the message fields must survive byte comparisons, not just line counts.
- At fresh desktop and 390×844, Application logs + search `qa-a179-b2-mixed` show exactly the complete stdout and stderr records with Live off, on, after reload and after toggling. This complete identity guarantee requires m199's first-chunk timestamp correction to be deployed and verified; do not bypass it with lossy dedupe.
- Keep the pod-backed Live availability contract from ADR010. Verify the scoped/global producer behavior and all required sibling/lifetime/temporal checks from t003/t007 before declaring the artifact suitable.
- Walk all four original m96 DoD items: two scheduled + one manual Cron, equal messages with literal data-space/newline variants, successful/manual/canceled-run controls, and the Cron deletion/detail-404/Overview disappearance. Those are required follow-up checks, not a179 live coverage.
- Delete every owned fixture, verify public/detail 404 plus workspace absence, revoke only the run's QA session, and retain complete probes with the actual producer artifact identity.

## Source + Goal linkage

- **Source:** continuous functional `$qa-find-bugs w4`, 2026-10-11 UTC, pass a179; [finding.md](finding.md) includes two independent emissions, desktop/mobile replays, exact history/SSE bytes and an executed declared-version CRI reader probe. Local screenshot/ledger paths are supplementary; complete probes are embedded durably.
- **Goal linkage:** ADR008's Render-alternative hosting promise and ADR010 observability: developers must be able to read their application's actual logs through the supported API/dashboard.
- **Expected outcome:** mixed stdout/stderr partial output retains its original complete messages through the pod-log response; no fabricated prefix+stderr record or orphan stdout suffix reaches customers.
- **Why now:** two normal below-cap messages are corrupted in Live while historical ingestion is correct. Reload/toggle adds the corrupt record beside the correct historical pair. A frontend repair cannot reconstruct the erased stream boundary.
- **Severity / size:** major; 305m across eight tasks. The wider artifact/consumer work warrants a milestone.
- **Scope:** global node log-producer correction with an explicit consumer audit. Prefer a demonstrated upstream artifact; a narrow source-pinned kubelet patch/build is the documented fallback. No node configuration or product code was changed by the hunt.
- **Dependencies:** m199 retains ownership of first/final CRI timestamps and gates this milestone's combined identity closeout. w4/256 owns cap alignment independently. Blocked m174's fast-exit ingestion loss remains open.
- **Render parity:** included because message integrity/identity affects user log surfaces. Preserve the existing Render-shaped envelopes and supported/refused transports rather than inventing a new public record format.
- **Unverified:** live node version, the proposed producer patch/artifact, non-web resources, WebSocket/CLI/MCP, node rollover, and the original Cron controls. Concrete verification work is assigned, not claimed complete.

**Blocked 2026-10-11:** the patched kubelet is built, reproducible, published (`bex-kubelet/v1.34.9-cri-records.1`, sha256 `0857047b…`), wired into the Packer bake and guarded, and is proven on a real kubelet's pod API. Commits: 1f3d18dd3 and 7a93270cf. Production nodes still run the stock reader. The next step needs the user: approve the `production-snapshot` environment for a `snapshot.yml` bake, then canary and roll the nodes (`infra/packer/README.md`). After that come t002 steps 3–4, the t004 live replay, t005, the t007 zero-Loki check and t008. Evidence is in [verification.md](verification.md).

## 解阻记录 2026-12-21（复核证据，非用户决定）

- **涉及：** w4/m200 的 t002、t004、t005、t007、t008。**核查版本：** `origin/main` `b5666a1112`。
- **结论：** 2026-10-11 的卡点（批准 `production-snapshot`、烘焙镜像、滚动节点）已由 w5/m988 和 2026-12-18 的重建完成。`infra/packer/bex-worker.pkr.hcl` 固定 `bex-kubelet/v1.35.12-cri-records.1`；CAPH 模板使用 `bex-worker-k8s-1-35-r20261218`；2026-12-22T03:58Z 的 `app-cluster (CAPH)` 显示机群收敛于 v1.35.12。`production-snapshot` 环境也没有人工审批规则。
- **尚未验证：** 没有直接读取节点上 kubelet 的 sha256，也没有做线上重放。
- **worker 下一步：** 先确认 `r20261218` 快照的 `bex.co/kubelet` 标签或节点二进制为 `e7d1e31adc36…`，据此完成 t002 第 3–4 步；再做 t004 的线上重放、t005、t007、t008。版本号按 v1.35.12 更新。
- **验收不变。** 若本 checkout 缺少生产或 QA 凭据，按缺少的具体凭据重新停放。

## Gate (2026-12-22)

The live replay, the dashboard walk, the w4/m96 cron walk and the Loki-down check all pass ([verification.md](verification.md)). One fact is missing: which kubelet binary the production snapshot `bex-worker-k8s-1-35-r20261218` holds. The 2026-12-18 incident rebuild made that snapshot, and no `snapshot.yml` run exists for it (the last is 2026-12-11), so CI does not record its contents.

- **Needed from the user:** the production `HCLOUD_TOKEN` (made after the 2026-12-18 rebuild) in the `.env` of the checkout that runs the worker.
- **The step it is for:** read the `bex.co/kubelet` label of the snapshot whose `caph-image-name` label is `bex-worker-k8s-1-35-r20261218`; it must be `e7d1e31adc36`. If the label is absent, run `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>` (it needs the same token) and compare `sha256sum` of the kubelet on one node per pool, control plane included, with `kubelet_amd64_sha256` in `infra/packer/bex-worker.pkr.hcl`.
- **Then:** a match closes t002, t004 and t008. A mismatch means a bake through `snapshot.yml` and a node roll before they close.

## 解阻记录 2026-12-23（复核证据，`/unblock w4`）

- **涉及：** w4/m200 的 t002、t004、t008。**核查版本：** `origin/main` `15e7b6f0cf`。
- **结论：** 用户已在本 checkout 的 `.env` 放入 `HCLOUD_TOKEN`；2026-12-23 用它请求 Hetzner API 返回 200。上文 Gate 的条件已满足，快照标签尚未读取。
- **worker 下一步：** 按上文 Gate 的步骤核对 kubelet。一致则关闭 t002、t004、t008；不一致则写明结果，重新烘焙和滚动节点前先停放。
- **验收不变。**

## Closed 2026-12-24

The snapshot's `bex.co/kubelet` label is `e7d1e31adc36`, and the kubelet's sha256 equals the pin on 17 of 19 nodes, every pool included ([verification.md](verification.md) § Production producer identity). No bake or node roll was needed. t002, t004 and t008 close.
