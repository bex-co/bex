# w4 · m689 — A Pro or Scale workspace with no services and no activity in a month pays no plan fee for that month, as on Render

**Worker:** worker4 **Goal:** a workspace (or organization) on a paid plan that held no service and saw no activity for a whole month gets that month's plan fee waived on its invoice, and sees why on every surface, as Render's pricing page promises. **Status:** blocked (t001–t003, t005, t007, t008, t010 and t011 done: the fee, the notice and the waiver shipped in `b5bfa1e10e`, switched off; t004 and t012 wait for the user's Stripe test-mode key, then t006 and t009; see § 记录 2027-01-01)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Decide what counts as a service and as activity, and record it in ADR030 §19 — **DONE** | 45m | — |
| [t010](done/t010.md) | The Pro and Scale plan fees go on the workspace's Stripe invoice, switched off — **DONE** | 2h | t001 |
| [t011](done/t011.md) | A workspace already on Pro or Scale is told 30 days ahead, and every surface shows the fee and its start date — **DONE** | 1h30m | t010 |
| [t002](done/t002.md) | The month's invoice carries a "Plan fee waived" line for a qualifying workspace or organization — **DONE** | 1h30m | t010 |
| [t003](done/t003.md) | The waiver shows on `GET /v1/usage`, GraphQL `usage`, MCP `get_usage` and the Billing page — **DONE** | 1h | t002 |
| [t004](t004.md) | Stripe test mode on dev-4: an empty Pro workspace's invoice carries the waiver, one with a suspended service does not | 45m | t003 |
| [t005](done/t005.md) | ADR018's Billing & invoicing section records the waiver — **DONE** | 20m | t003 |
| [t012](t012.md) | Production: send the notices, then charge from the announced date | 45m | t004, t011 |
| [t006](t006.md) | Render parity | 25m | t004, t005, t012 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t003, t011 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t007 |
| [t009](t009.md) | Closeout | 10m | t006, t008 |

Total: **12 tasks, about 9h55m**.

## Definition of done

- A Pro or Scale workspace (an organization once, on its primary workspace) is charged its listed plan fee on its Stripe invoice. A workspace that was already on Pro or Scale when the fee went live had a notice by email at least 30 days before its first charge.
- ADR030 §19 states the rule, quoting Render's FAQ sentence, with bex's definitions of a service and of activity.
- A qualifying workspace's (or organization's) invoice carries exactly one negative line equal to that month's plan fee; a workspace that held any service, even suspended, or saw any member or API-key action other than sign-in, sign-out and billing reads, pays the fee.
- REST `GET /v1/usage`, GraphQL `usage`, MCP `get_usage` and the Billing page show the waived month alike.
- In Stripe test mode an empty Pro workspace's invoice nets the fee to zero and one with a suspended service does not.
- No ADR071 credit machinery is used.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6`, 2026-11-26 (the aspect: what Render publishes outside its API pins that bex's parity ledger never read — its docs pages, its pricing page, and the Cloudflare headers its docs tell apps to use), filed to w4 by `/pm them to w4 and ship`. Re-checked at `origin/main` `f32c8164fb` before filing: no open, blocked or done item on any workstream owns it. Item 3.
- **Render:** render.com/pricing FAQ, read 2026-11-27: "If a workspace has no services (live or suspended) and no activity during a month, the workspace subscription fee for that month will be waived."
- **bex today:** no ADR, ledger row or code mentions a waiver (`waive` appears in none of ADR030, ADR040, `docs/ADR018/billing-invoicing.md` or `lego/backend/internal/billing/`). `docs/render-artifacts/pricing.md` (2026-07-13) and the plan-table fixtures captured the pricing tables, not the FAQ.
- **Gate:** t004 needs the Stripe test-mode key w6/blocked/m625 t004 waits for. t001–t003 and t005 do not.
- **Anti-goal check:** the waiver is an automatic invoice line, not an ADR071 credit (`.pm/DO_NOT_DO.md`, ADR071 line).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for billing: a paid workspace left empty is not charged for it on Render.
- **Expected outcome:** a team that pauses a Pro workspace by deleting its services stops paying the plan fee, as it would on Render.
- **Why now:** bex's billing parity work (w6/m625–m628) covers the Billing page's invoices and payment; this rule is the one Render billing promise with no row at all.
- **Render parity:** included: three API surfaces, the Billing page and the invoice change.

## Parked 2026-11-26 (`/loopx w4` triage)

- **Render's rule holds.** render.com/pricing, re-read 2026-11-26, still says "If a workspace has no services (live or suspended) and no activity during a month, the workspace subscription fee for that month will be waived." `render.com/docs/llms.txt` has no "waive".
- **The fee this milestone waives is not charged.** bex lists the Pro and Scale fees ($17.50 and $349.30, ADR030 §2) and charges neither:
  - `lego/backend/internal/pricing/pricing.yaml` says attaching them "as licensed subscription items is a billing follow-up".
  - `docs/runbooks/stripe-billing-setup.md` creates no Price for them.
  - `EnsureContract` puts only metered Prices on a Subscription, and `lego/backend/internal/billing/contracts.go` refuses any other.
  - `Sheet.WorkspaceUSDPerMonth` (`internal/pricing/pricing.go`) has no caller outside its package.
  - `workspaces.Service.ChangePlan` only writes the tenant's plan.
  - w7/m464 found the same thing on 2026-11-17 ("bex charges no plan fee at all today"), and w7/082 is parked on it. No board item owns charging the fee.
- **So every Pro and Scale workspace already pays no plan fee, empty or not.** A negative "Plan fee waived" line on an invoice that bills no fee would discount the workspace's usage, or carry a negative balance to its next invoice. That is a credit, which the definition of done rules out. t002's own step 3 skips a workspace whose fee was not billed, and today that is every workspace. t003's field would be absent everywhere, and t004 would have no fee to net. None of the three can ship before the fee exists.
- **Done now.** t001: [ADR030](../../../../docs/ADR030-pricing.md) §19 states the rule for the day the fee is charged, with the definitions of a service and of activity, the organization rule, the calendar month and the next-invoice line. It also states that no fee is charged today. t005: the [ADR018 Billing & invoicing](../../../../docs/ADR018/billing-invoicing.md) row records the waiver, its five unsigned choices (charging no plan fee among them) and this item as owner.
- **Gate (the user, `/unblock w4`):** decide whether bex charges the listed plan fee on Stripe.
  - _Yes:_ the plan-fee Subscription item (licensed, once per organization on the primary, ADR030 §2) ships first, as its own item. Then a worker runs t002–t003 against it, then t004 with a Stripe test-mode restricted key (`rk_test_…`, the key w6/m625 t004 waits for). Neither `.env` nor the Stripe CLI login on this host holds one today. t006–t009 close it.
  - _No:_ sign off ADR018's difference (5) in `docs/ADR018/billing-invoicing.md`, that bex charges no plan fee. The waiver is then moot, and this milestone closes on t001 and t005 with ADR030 §19 trimmed to that fact.

## 解阻记录 2026-12-31（用户决定，`/unblock w4` D5）

涉及 t002–t004、t006–t012。

- **来源：** 用户选了“提前通知后开始收”。
- **采用：** bex 开始收取已公布的套餐月费：Pro $17.50，Scale $349.30。
  - 上线时已在 Pro 或 Scale 的 workspace：先收到邮件，30 天后才开始计费，期间可以降级。
  - 上线后新升级的 workspace：从升级时起计费。
  - 整月没有服务、也没有活动的 workspace：按 ADR030 §19 免收，与 Render 相同。
- **理由与对标：** Render 收 $25 和 $499，价格页 FAQ 写明闲置月份免收（2026-12-31 重读 render.com/pricing）。bex 的选套餐页一直显示价格，账单却没有这一项。
- **影响面（2026-12-31，生产只读）：** 需要付费的有 2 个 Pro 和 3 个 Scale workspace，每月约 $1,083；另有 1 个 Scale 和 1 个 Enterprise 标记为 `billing_excluded`，不收。
- **范围变化：** 收费原计划另立条目，现在直接并入本里程碑（t010–t012），因为免收只有在收费之后才有意义。
- **剩余 gate（用户，只影响 t004 和 t012）：** 在 Stripe 测试模式创建一把受限 key（`rk_test_…`；Customers、Products、Prices、Subscriptions、Invoices、Invoice items、Payment methods、Test clocks 可写），写入本机 `.env` 的 `BEX_TEST_STRIPE_KEY`，不要贴进对话。w6/m625 t004 等的是同一把。t010、t011、t002、t003 不需要它。
- **worker 下一步：** t010。

## 记录 2027-01-01（`/loopx w4`，代码已交付，开关未开）

- **已上线但不收费：** `b5bfa1e10e` 实现了收费、30 天通知和免收。开关 `BEX_STRIPE_PLAN_FEE_START` 未设置；在设置之前，不发通知、不收费，任何界面也不显示这笔费用。
- **与原计划不同：** 月费按日历月后付，记为 Stripe 发票上的一行（与 cron 最低收费同一条路径），按秒折算。原计划是 Subscription 上的固定价格项目，但 Stripe 限制每个 Subscription 最多 20 项，目录已用满。因此不需要新建 Stripe Price。
- **剩余 gate（用户）：** 在 Stripe 测试模式创建受限 key（`rk_test_…`，权限见上一节），写入本机 `.env` 的 `BEX_TEST_STRIPE_KEY`，不要贴进对话。今天检查时 `.env` 里没有这一行。然后运行 `/unblock w4`。
- **key 到位后的顺序：** w4/m689/t004（测试模式核对两张发票）→ w4/m689/t012（设置开始时间，发送通知，30 天后核对第一张发票）→ w4/m689/t006 → w4/m689/t009。
