# w33 · m919 — Adding and verifying a custom domain pass the billing gates

**Worker:** worker33 **Goal:** a workspace under billing enforcement can neither add a custom domain nor make one live, as for every other billable create, and an add that would be charged asks for a payment method first, the `402` Render's create-custom-domain documents. **Status:** todo (t001–t004, t006–t008 done; t005 and t009 left)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add and verify refuse under billing enforcement — **DONE** | 30m | — |
| [t002](done/t002.md) | The verification sweep holds promotion while a workspace is enforced — **DONE** | 30m | t001 |
| [t003](done/t003.md) | An add past the included custom domains asks for a payment method while the meter is live — **DONE** | 45m | t001 |
| [t004](done/t004.md) | The dashboard's Add Custom Domain dialog explains both refusals — **DONE** | 30m | t001, t003 |
| [t005](t005.md) | Replay the definition of done on a dev environment | 30m | t002, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Nine tasks, 240m (4h).

## Definition of done

- With a workspace's billing lifecycle `enforcing`, `enforced` or `recovering`, adding a custom domain and verifying one answer `409` `BILLING_ENFORCED` on REST, GraphQL, MCP and the dashboard, and write nothing. The background sweep promotes none of the workspace's pending claims, and promotes them on its first pass after enforcement lifts.
- With the custom-domain meter on (`BEX_STRIPE_CUSTOM_DOMAIN_METER=1`), an add that takes a workspace without a payment method past its plan's included custom domains answers `402` `PAYMENT_REQUIRED` (GraphQL `payment_info_required`), and the dashboard offers to add a payment method. With the meter off, or within the allowance, adds behave as today.
- Both replays are recorded in this README.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/356](source.md), from `/qa-find-bugs-mcp w31` 2026-11-30, transferred by `/pm-brainstorm one aspect render parity aspect for w33` (custom domains), item 3, 2026-12-09.
  - Reproduced on `e4f90afd1d` with the existing `enforcingBillingGate` test double: under enforcement, `AddDomain` and `VerifyDomain` both succeed and never consult the gate, while `Scale` answers "workspace billing enforcement is active".
  - Cause: `addOne` and `VerifyDomain` / `checkAndPromoteClaim` (`lego/backend/internal/apps/domains.go`) call no billing gate. The sweep in `domain_verification_worker.go` runs the same promote path.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and bex's billing rule. Render's [create-custom-domain](https://api-docs.render.com/reference/create-custom-domain) reference lists `402` "You must enter payment information to perform this request" (read 2026-12-09). Render's plans include 2, 15 or 25 custom domains, then $0.25 a domain-month ([custom-domains](https://render.com/docs/custom-domains)), which bex meters ([ADR030 §16](../../../docs/ADR030-pricing.md), [ADR018 custom domains](../../../docs/ADR018/custom-domains.md)). [ADR040](../../../docs/ADR040-billing-metronome.md) says "billable creates, upgrades, deploys, and tenant resume attempts are gated while enforcement/recovery is active".
- **These are the proposal's choices, not Render's documented rules or user decisions:**
  - asking for a payment method only past the allowance and only while the meter is live. The Stripe meter is held until w7/080 creates the live price, and without this condition a card would be asked for a charge that does not exist yet;
  - holding the sweep under enforcement. Render documents nothing about custom domains during unpaid billing.
- **Expected outcome:** a workspace with unpaid billing can no longer add metered domains or make them live, and a workspace without a card is asked for one before a domain it would be charged for.
- **Why now:** an extra custom domain is a metered item, and its charge starts as soon as w7/080 releases the meter. The gate should be in place before the first charge.
- **Render parity:** included, because the refusals reach REST, GraphQL, MCP and the dashboard.

## Blocked 2026-12-10

- **Done:** t001–t004 and t006–t008. The backend refusals, the sweep's hold, the payment gate behind the meter, the dashboard dialog, the ledger rows and the tests have shipped with this park. Each gate's test fails with that gate removed.
- **Gate:** t005, the dev replay, needs a `dev-N` stack for w33, and none can run here. `bash scripts/dev-env.sh 33 status` refuses because slots are 1–10. The shared CAPD workload cluster `bex` reports `CP AVAILABLE 0` and `W AVAILABLE 0` (`kubectl get clusters` on the management cluster), and its API at `172.18.0.3:6443` refuses connections. This is the same gate as [m804](../done/m804/README.md). Production cannot stand in, as t005's out-of-scope line says: no workspace there can safely be put into enforcement, and the meter is held (w7/080).
- **Next:** once a w33 slot and a working Kubernetes API exist, run t005 as written: put a test workspace into `enforced`, then try add and verify on every surface and run the sweep, before and after enforcement lifts. Then, with `BEX_STRIPE_CUSTOM_DOMAIN_METER=1`, try a third add from a Hobby workspace with no card. Record the results here, then close out with t009.

## 解阻记录 2026-12-30（用户动作，`/unblock w33` D1）

- **卡点已消失：** 用户当天把本机的 `fs.inotify.max_user_instances` 调到 1024（04:14 UTC 读到），`scripts/dev-env.sh` 也已接受 33。若重启后低于 512，请用户重跑 [w33/m804](../done/m804/README.md) 里的那条命令。
- **worker 下一步：** 用 `scripts/mock-cluster.sh` 把共享的本地集群拉起来，`scripts/dev-env.sh 33 up`，按 t005 原文重放两种拒绝，把结果写在这里，再做 t009。
- **范围不变：** 不在生产上重放。真实收费仍由 w7/080 控制。
