# w8-routine · m83 — Supply automatic compression for web responses

**Worker:** worker8 **Goal:** eligible ordinary web responses transfer compressed with exact decoded content and correct neighboring HTTP behavior. **Status:** done — 2026-11-01: both native first deployments, all76 HTTP and12 streaming checks, two finite upgrades and shared settings pass; exact resource, quota and session cleanup passes.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Wire compatible automatic web compression — **DONE** | 50m | — |
| [t002](done/t002.md) | Audit shared route callers and HTTP neighbors — **DONE** | 25m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 10m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 35m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

Six tasks,160m total.

## Definition of done

- Fresh permitted Free web services through both native clients reach first-deployment Live with exact source/artifacts, then eligible responses negotiate smaller Brotli/gzip over HTTP1/2 and decode exactly without tenant changes.
- Current identity, authored gzip, no-transform and separate finite SSE events keep working; meaningful negotiation/framing/validator/range and other shared routing neighbors are verified on the actual reviewed proxy.
- Maintained projection and actual-proxy tests fail before/pass after; shared routing/ownership/cost bounds and existing public-surface settings are audited. Required checks and explicit live/source limits are recorded.
- Owned services/children/metadata are absent, original baselines remain and quotas terminate at0. Tasks/milestone move to done through /pm with synchronized statuses and no stubs; static m79 retains its independently accepted scope.

## Source + Goal linkage

- **Source:** [functional CLI sweep352](evidence/cli-sweep352/README.md), [edge diagnosis](finding.md).
- **Goal linkage:** ADR008 usable hosting, ADR018 web-service compatibility and the current shared ingress architecture.
- **Expected outcome:** compressible web responses transfer fewer bytes while exact content and streaming behavior are preserved.
- **Why now:** both native services are healthy, all16 payload checks pass, but10 normal encoding offers stay at full size; authored gzip proves the transfer saving and source projection lacks a compressor. No matching repair is on fresh main.
- **Render parity included:** Render documents load-balancer Brotli/gzip for app responses. Identity is legal HTTP; this is a minor hosting/performance gap, distinct from completed static-handler m79.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m83。
- **结论来源：** 当前固定 Traefik 3.7.5 配置与既有真实代理测量复核。裸 compress 违反 no-transform / ETag，Brotli 大 Range 也有错误；现有 guard 的 Yaegi wrapper 又会缓冲 streaming。
- **处理：** 不能为了移出 blocked 删除这些未达成的验收，或让用户替 worker 选择破坏 HTTP 邻居。优先在保持原 DoD 的前提下修复/升级供应方；worker 先核实最新官方修复是否可用，再准备具体最小变更。本批 D2 的 19 份 render-oss/cli 补丁不包括本项尚未准备的 Traefik/Yaegi PR。
- **剩余门槛：** 若仍需对外提交，具体补丁可评审后另取授权；若仅已有官方修复可用，按真实代理回归自行恢复。未证实可用修复，本项继续 blocked。


## 解除阻塞记录（2026-10-31，`/unblock w8-routine`）

- **涉及 ID：** w8-routine/m83
- **结论来源：** 用户明确决定（`/unblock w8-routine` B，2026-10-31）。
- **结论：** 选项 1：现在就上线 Traefik 自带的 `compress`（流式安全）。用户签字接受两处与 Render 的差异，由 worker 记入 ADR018：带 `Cache-Control: no-transform` 的响应也会被压缩；强 ETag 压缩后保持为强 ETag。
- **约束：** 不能引入**错误**行为。如果启用 `br` 会让大的 Range（206）响应编码错误，就只用 gzip，或把 Range 响应排除在压缩之外，直到证明正确。保留 allowlist，去掉 `compressguard`。
- **后续：** 上游修复（traefik/yaegi 的 Flusher 包装，或 compress 增加 no-transform/ETag 选项）出来后可以消除这两处差异，worker 另立 follow-up。
- **用户门槛：** 无。
- **worker 下一步：** 从 t001 起实施（基于 [attempt](evidence/edge-compression-attempt/README.md) 的补丁），覆盖 t002 的共享路由和 HTTP 邻居审计；验收：可压缩响应解码后内容与原文逐字节一致，流式响应不被缓冲，Range 响应正确；记录 ADR018 的签字差异。


## Actual rollout gate — 2026-10-31 (`/loopx w8-routine`)

[Fresh inventory, actual signature and source verification](evidence/readiness-source-gate-20261031/README.md) establish healthy operator/API rollouts but reject the deployed operator: signed source d147703d predates a154 and both required critical-file checks fail. The one inventory run41251157373 performed no rollout or fixture action. Release triage finds a still-pending fix-containing pipeline and no qualified candidate from the two inspected canceled runs. t006 remains open; no tenant fixture or live PASS is claimed. The private plan's literal proxy-version precondition was corrected to UNKNOWN as a documented limit, preserving every actual wire/stream and signed-source requirement.


## Final runner and remaining rollout gate — 2026-11-01

[Final source preparation](evidence/live-transport-source-20261101/README.md) passes57 host controls, three syntax checks and independent retained-proof counterexamples. The original HTTP/stream/source/cleanup contract remains unchanged. All implementable runner corrections are complete; this is not live acceptance.

The latest fix-containing platform run41254794386/source818 has passed the four suites and pre-build gates but is still building images. The actual retained runtime observation lacks a154. Resume t006 after the platform pipeline completes a qualified rollout, then obtain fresh strict operator/API readiness and actual current legal Free allowance before either exact-owned fixture. No user decision or proxy-version choice is needed.


## Refreshed pipeline observation — 2026-11-01

[The single refreshed metadata snapshot](evidence/deploy-readiness-snapshot-20261101/README.md) still finds818 building its fifth image and the newerbbec run pending. Both source gates pass, but no qualified deployment or new actual readiness is shown. The blocked release condition is unchanged; no new inventory or tenant resource action was performed.


## Scan transport gate — 2026-11-01

[Actual release triage](evidence/deploy-scan-transport-20261101/README.md) finds818 passed its builds and signing but failed the first Trivy database transfer before analysis, so deployment was skipped. Peer5f20e81ab already fixes that transport path; a qualified fixed rollout remains unobserved. No inventory or tenant action was started. The source snapshot also needs a separately reviewed carrier refresh for later legitimate controller timing changes; required ancestry and full-file checks remain mandatory.


## Reviewed carrier snapshot — 2026-11-01

[The new data-only source capsule](evidence/carrier-source-refresh-20261101/README.md) passes Root and independent review, including26 focused controls. Both full critical-file identities and required a154 ancestry remain mandatory; all26 executable files are byte-identical to the final runner. The two source expectations and necessary metadata now describe the reviewed94cf carrier. The actual known041 pipeline was canceled before jobs, while the older a9c pipeline is still building; no qualified rollout or new Ready is observed. t006 remains blocked on that upstream rollout and subsequent fresh signed readiness/legal Free preflight.


## Verified rollout and corrected preflight — 2026-11-01

[Actual proof, attempts and source correction](evidence/ready-and-free-contract-20261101/README.md) clear the former rollout gate: a9 deploys successfully; actual operator/API image, strict signature and required compression-source checks pass. The06:54:12 observation is historical and expires07:54:12; renewed inventory41285461644 and the new07:55:54 source-bound Ready checks now pass.

The two attempted runners create0services and revoke both own sessions. V4 captures the previously missing refusal inputs. V5 binds the actualtian-personal name to the unchanged QA workspace ID and follows the real Free instance-second budget contract, retaining aggregate egress coverage as diagnostic. Primary API/store/sweeper source establishes the correction; this is a verified engineering finding, not a user waiver. Independent59host+36response controls and Root source preservation checks pass.

The worker resumes the original two native journeys after fresh readiness and current successful Free/capacity responses. All first-deployment, representation/stream, settings, source and exact cleanup criteria remain open. No user decision, new account/workspace, paid fixture or budget override is needed.


## Completed two-client acceptance — 2026-11-01

[The actual native acceptance](evidence/native-acceptance-20261101/README.md) completes t006 on the reviewed1feba platform. Both unchanged native clients create one permitted Free service, reach the first deployment Live with exact source/build/runtime artifacts, and pass38 HTTP, six streaming, one upgrade and shared-settings checks each. All owned parents/children/former URLs are absent, baseline/quota checks pass and both own credentials/sessions are removed and revoked. The actual runner exits0 with PASS and no cleanup errors.

The final runner passes93 host controls, with an independent focused review. Its log-query correction honors the public100-line paging contract and retains every original content/stream/source/cleanup oracle. Prior failed attempts remain unchanged. User-approved gzip-only/no-transform/strong-ETag behavior stays in ADR018, and the actual proxy version is explicitly unknown. All six tasks are done; the milestone is archived here with no stub.
