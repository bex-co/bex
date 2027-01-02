# ADR046 — Payment-method onboarding + paid-tier gating

**Status:** Accepted · implemented 2026-07-31 (w1/m62) · **§1 (card-free signup) revised by [ADR075](ADR075-user-onboarding.md) (2026-08-19):** a bound payment method is now required for all usage (free tier included) via the `BEX_REQUIRE_PAYMENT_METHOD=all` gate mode; the mechanism here (§2–§7 — setup-mode Checkout, `payment_method_bound_at` marker, `PaymentGate`, emitter withholding) is unchanged and reused.

---

## Context

### Signup today has no billing step — and doesn't need one

Registration is Kratos self-service: the dashboard's `/auth/sign-up` page runs the flow, the only after-registration hook is `session` (`deploy/gitops/base/values/kratos.values.yaml`), and on success the page navigates straight to `/` (`dashboard/src/features/auth/pages/register-page/index.tsx`). The workspace is not even created at signup — it is minted lazily on the first authenticated API call (`EnsureTenant` → `CreateTenantWithMember(PlanHobby)`, `lego/backend/internal/api/tenancy.go`). There is no server-side "registration completed" hook to attach a billing step to, and Render — bex's parity baseline — does not require a card to sign up either.

### "Paid" already has a crisp boundary

Every product family's tier ladder starts at an explicit `free` id, and it is the default (`lego/types/tiers/tiers.yaml`):

| Family | Free tier | Paid tiers |
| --- | --- | --- |
| compute (`spec.tier`) | `free` (default) | `starter` `standard` `pro` `pro-plus` `pro-max` `pro-ultra` |
| postgres (`spec.plan`) | `free` (default, no backup) | `basic-256mb` `basic-1gb` `1c-2g` `pro-4gb` `basic-4gb` |
| valkey (`spec.plan`) | `free` (default) | `starter` `standard` |

The price sheet (`internal/pricing/pricing.yaml`) rates every free tier at $0, and the Stripe catalog (ADR040, `docs/runbooks/stripe-billing-setup.md`) provisions meters only for the non-free tiers. **Paid intent = any create or plan change that lands on a non-free tier.**

### The card-collection machinery already exists (ADR040)

`internal/billing` already ships the whole Stripe flow, Stripe-best-practice-compliant, on all three surfaces:

- `POST /v1/workspaces/{id}/billing/checkout-session` / `createBillingCheckoutSession` / `create_billing_checkout_session` → Stripe Checkout **`mode=setup`** (save a card, charge nothing; dynamic payment methods preserved — no `payment_method_types`). The verb calls `EnsureContract` first (`internal/billing/sessions.go`), so a fresh Hobby workspace can bind a card in one step.
- `checkout.session.completed` webhook re-verifies the SetupIntent against Stripe and idempotently binds the payment method as the Customer's and Subscription's default. **The signed webhook, not the browser redirect, is the source of truth.**
- `workspaceBillingReadiness` reports `CustomerReady` / `SubscriptionReady` / `PaymentMethodReady` (live from Stripe).
- The dashboard already has `BillingOnboardingView` + `useBillingOnboarding` (mounted on `/usage`).

What is missing is any **enforcement**: nothing today checks payment state on any create or plan-change path. Dunning enforcement (grace → enforcing → enforced) only suspends resources _after_ invoices go unpaid — the first invoice is the first time the platform learns there is no card.

### The uncollectable-invoice hole

Worse, the meter-event emitter auto-provisions a Stripe Customer + Subscription for **any** workspace whose sealed usage ships (`Emitter.ensureBillingSetup`, `internal/billing/emitter.go`). Egress, build seconds, and storage are flat-rated with no free allowance, so an all-free-tier workspace accrues real (tiny) invoices with no payment method on file, then walks the dunning path to suspension. Every drive-by signup also becomes Stripe Customer sprawl.

---

## Decision

### 1. Signup stays card-free

No Kratos hook, no forced onboarding interstitial, no change to registration or lazy workspace creation. This matches Render (free tier requires no payment information) and protects signup conversion. **The card is collected just-in-time, at the moment of first paid intent.**

### 2. The gate: paid intent requires a bound payment method

A workspace must have a payment method on file before any verb may set a non-free tier:

- service create / plan update (`spec.tier`), including Blueprint deploys that declare a paid plan,
- Postgres create / plan update (`spec.plan`),
- Key Value create / plan update (`spec.plan`).

Free-tier creates, and every other verb, are untouched. Exempt: `tenants.billing_excluded` (Mode A) and `tenants.billing_comped` (Mode B) workspaces.

### 3. Mechanism: local marker, injected checker, env-gated

- **Marker.** The `checkout.session.completed` handler — already the binding source of truth — additionally stamps `billing_provider_mappings.payment_method_bound_at`. The gate check is one local SELECT; no Stripe call ever sits on a create path. `workspaceBillingReadiness` keeps reading Stripe live for the billing UI; the marker is the enforcement snapshot.
- **Checker.** A small `core.PaymentGate` interface (following the injected-source pattern of `logs.PodLogSource`) is implemented by `internal/billing` and wired in `cmd/api/main.go`. Feature packages (`apps`, `postgres`, `keyvalue`) consume the interface and never import `billing`.
- **Env gate.** `BEX_REQUIRE_PAYMENT_METHOD=1` enables enforcement. Startup refuses any other non-empty value. Requiring a card nobody can add or persist would brick creates, so the gate needs `BEX_STRIPE_SECRET_KEY` (the control-plane database it also needs is required of every bex-api since w22/m1227): with the publishable key or the webhook secret but not that one, startup is refused, and with no Stripe credential at all the gate is off and bex-api logs a warning. Production's value is in Git (`lego/operator/config/prod/api-settings.yaml`) and the credentials are in a Secret, so a rebuilt cluster has to start before that Secret is installed. Unset/`0` ⇒ nil gate and the pre-ADR behavior, so local/dev clusters and Stripe-less installs are unaffected.

### 4. Error shape — three-surface parity

- **The message (revised 2027-01-01)** is the same on every surface: "You must enter payment information to perform this request. Add a payment method on the Billing page of the bex dashboard, then retry." While a workspace that removed its card waits to add one (§ 7), the second sentence gives the date instead. It used to say "paid plans", which is wrong for a domain, a disk, a sandbox, an invite, a new workspace and the `all` gate mode, and to name an MCP tool that REST, GraphQL, CLI and mobile callers do not have. Creating a workspace has its own second sentence (the last bullet below).
- **REST:** `402 Payment Required` in bex's existing Render-shaped error dialect: `id` (`payment_required`) and `message`, plus bex's additive `error` and `params.checkoutTool`. The `PAYMENT_REQUIRED` code is only on bex's own routes, because Render's operations carry only Render's codes ([ADR006](ADR006-bex-api.md)). The gate applies uniformly to all three product families. This accepted, evidence-bounded divergence is recorded in [the dated artifact](render-artifacts/paid-create-without-card.md).
- **What is known of Render.** Its public OpenAPI describes the `402PaymentRequired` response as "You must enter payment information to perform this request.", which is where the message's first sentence comes from, and gives it the generic error body (optional `id`, `message` and `code`). It declares that response on creating and updating a service, adding a custom domain, creating dedicated IPs, and creating and updating a registry credential, and not on Postgres or Key Value. **What is not known:** the body Render really sends, which has never been captured, so nothing here says that bex repeats Render's message; and what a Postgres or Key Value create without a card answers.
- **GraphQL:** error with `extensions.code = PAYMENT_REQUIRED` and the same message.
- **MCP:** tool error with the code, the same message and "You can also call create_billing_checkout_session for a link to add one.", so that an agent can hand the URL to the human (`core.MCPError`).
- **A connected app is sent to the dashboard (2026-12-27, user decision 2026-12-26).** An app a person connected over OAuth makes no billing call ([ADR012 § 7](ADR012-auth.md)), as on Render, whose OAuth reaches only an MCP server with no billing tool ([ADR018 § Billing & invoicing](ADR018/billing-invoicing.md)): it cannot open Checkout or the Portal, remove the card or read the workspace's readiness, and its MCP `tools/list` carries none of those tools. Its refusal keeps the code, status and message on every surface, but carries no `checkoutTool` and, on MCP, does not name the tool (`core.Base.RequirePaymentMethod`). The dashboard, the bex CLI, the desktop and mobile apps and API keys get both, as above.
- **Creating a workspace names the New Workspace page (2027-01-01).** A new workspace never uses another workspace's card, as on Render, whose page says that billing is unique to each workspace ([new-workspace.md](render-artifacts/new-workspace.md)), and Checkout needs a workspace that exists. So adding a card on a Billing page and retrying was refused again. The code, the status and the first sentence stay, and neither refusal carries `checkoutTool`. Both are GraphQL only: REST, MCP, the CLI and the mobile app create no workspace that needs a card.
  - `createWorkspace` takes no card, so it is refused for every plan in `all` mode and for a paid plan in mode `1`: "A new workspace needs its own payment method. Create the workspace on the New Workspace page of the bex dashboard, which asks for one." The dashboard does not call it.
  - `finalizeWorkspaceCreation` is refused while the card the creation started is not saved: "The new workspace's payment method is not saved yet. Save one under Payment Method on the New Workspace page of the bex dashboard, then create the workspace." The New Workspace page shows it to a person who opened the form of an optional card, left it empty and chose Create Workspace.

### 5. Onboarding UX — interception, not a wall

> **Superseded for the primary path by [ADR075](ADR075-user-onboarding.md) D7 as revised 2026-08-29:** the dashboard now collects the card as a dedicated sign-up step (`/setup/payment`), driven by a new `paymentMethodOnboardingRequired` readiness field derived from this very gate. The interception below remains as the backstop (API/CLI/MCP callers, members who cannot bind a card) and is otherwise unchanged.

The dashboard intercepts the paid intent in place: plan pickers and create flows catch structured `PAYMENT_REQUIRED` and open the existing `BillingOnboardingView` flow—Checkout in a new tab, poll readiness until `PaymentMethodReady` flips (webhook latency means the success redirect alone is not proof), then resume the exact interrupted mutation. A focus event also refreshes readiness; if Stripe readiness leads the local webhook commit, retry stays bounded at the same cadence. No new billing UI is built; the `/usage` mounting stays.

### 6. Stop shipping meter events for card-less workspaces

`Emitter` gains the same gate: a workspace's sealed rows ship only once it is payment-bound or comped. Mode A excluded rows remain filtered before this point; Mode B comped workspaces keep shipping because their coupon zeroes the invoice. Consequences:

- No Stripe Customer/Subscription is auto-created for drive-by free workspaces; Customer creation moves to first paid intent (checkout) or comping.
- Sealed rows stay durably in the outbox; when a card later binds, up to the 34-day `BackfillHorizon` back-bills, and older card-less history falls off the floor — an explicit, bounded write-off of pennies of free-tier egress/build/storage.
- Free-tier resource abuse is bounded by quotas (ADR043 `ResourceQuota`, `BEX_MAX_*`), not by billing.

### 7. Card lifecycle drift is dunning's job

A card that expires or is declined after binding leaves the marker as it is: the failed charge lands in the existing dunning lifecycle, which already suspends reversibly.

**A removed payment method refuses paid intent until one binds again (amended 2026-12-23, w10/080).** This section used to accept a removed card too. Render does not: a team whose `billingStatus` is `PAYMENT_METHOD_REMOVED` can pick no plan that needs payment info ([evidence](render-artifacts/team-invite-dialog-2026-12-13.md#a-team-that-needs-payment-info-read-2026-12-14-for-w10071)), and [ADR008](ADR008-vision.md#render-parity-first) puts parity first.

- **What counts as removed.** Stripe has no default payment method left to charge, neither the Subscription's own nor the Customer's. Another card that is attached but the default of neither is never charged, so it does not count.
- **Where it is kept.** `billing_provider_mappings.payment_method_removed_at` (migration `0441`), beside `payment_method_bound_at`, which is never cleared. The emitter reads only the bind marker, so usage already incurred, and usage that keeps running, still bills. The one exception is a card the workspace removed itself (Remove card, below). A workspace that never bound a method has none to remove.
- **Who writes it.** The `customer.updated` handler, from the live Customer and Subscription, and the Subscription poll (`BEX_STRIPE_RECONCILE_INTERVAL`, 5 minutes by default, only with dunning on), which also catches a missed webhook and a card removed before this shipped. The endpoint needs no new event. A verified Checkout clears it, and so does choosing a card in the Billing Portal.
- **What it refuses.** Whatever the gate refuses a workspace with no card, with the same `PAYMENT_REQUIRED` on REST, GraphQL and MCP: paid creates, plan upgrades and invites on a paid workspace plan, and in `all` mode every create and plan change, free ones included. Excluded and comped workspaces stay exempt.
- **What clients read.** The readiness read carries `paymentMethodRemoved`: true only while the removal is what refuses the workspace, so false for one that never added a card. `paymentMethodOnboardingRequired` is false meanwhile: the sign-up wall would lock the workspace out of the services it runs, which Render does not do.
- **What a page asks before an upgrade (w37/068, 2026-12-28).** The readiness read also carries `billingStatus`, Render's `owner.billingStatus` as a paid plan change's own gates answer it (`core.RequirePlanBilling`): `SUSPENDED` while dunning holds billed changes, `PAYMENT_METHOD_REMOVED` or `PAYMENT_METHOD_REQUIRED` while this gate refuses, `ACTIVE` when both pass, and `UNKNOWN` when a check cannot be answered. An excluded or comped workspace reads `ACTIVE`. A database's Plan page asks for a card from it, so it never asks while bex-api would accept the upgrade.
- **Running services** are not touched by the refusal. What stops them is the next rule.

**A workspace left with no card has its paid resources suspended after a wait (decided 2026-12-23, w10/m1208; built, not shipped).** Whether it ships waits for the user, since Remove card (below) and dunning now cover most ways to lose a card ([w10/m1208](../.pm/w10/blocked/m1208/README.md)). Until then nothing is suspended for a removed card. Render has a `Payment Method Removed` suspender, and refuses the removal itself while paid services run ([evidence](render-artifacts/payment-method-removed.md)); in bex, Remove card refuses it too, and so does Stripe's Billing Portal under an active Subscription, so a card is lost another way: a detach through Stripe's API or Dashboard, or a Subscription that is not active.

- **When it applies.** No card is attached to the Customer at all. A card that is attached but the default of neither the Customer nor the Subscription still refuses paid intent, and suspends nothing: Render has no such state, and stopping a workspace that has a card on file would surprise its owner.
- **What it holds.** Services that run a paid plan or have one saved, paid Postgres databases and paid Key Value instances. Free resources, static sites, object storage and the workspace plan's own fee are not touched, nor are excluded, comped and operations workspaces.
- **The wait** is dunning's `BEX_STRIPE_GRACE_PERIOD` (7 days by default). This is bex's choice: Render publishes no period. It starts when bex first finds the workspace without a card and running paid resources, never earlier, so a card removed before this ships gets the whole wait too. Usage keeps billing meanwhile.
- **Notices.** The owner is mailed when the wait starts, with its end; when the resources are suspended; and when a new card resumes them. A card added inside the wait ends it with no further mail.
- **Resume.** A new card resumes what the removal suspended and nothing else: a resource that its owner or dunning also suspended stays suspended. Until then a manual resume of a paid resource is refused on every surface with `PAYMENT_METHOD_REMOVED`, a 402.
- **Its own state.** The hold has its own table and its own annotation on each resource, apart from dunning's, so neither recovery lifts the other's hold. It runs only with dunning enabled.
- **Refusing the removal in the portal needs no code (settled 2026-12-23, w10/085).** Stripe's portal requires a customer with an active Subscription to keep at least one payment method ([evidence](render-artifacts/payment-method-removed.md#removing-a-card-in-stripes-billing-portal-which-bex-uses)), and every workspace that can open the portal has a Subscription. So no second portal configuration is needed; Checkout still replaces the card. This rests on Stripe's published FAQ, not on a test-mode run.

**A workspace that runs nothing paid can remove its card (decided 2026-12-23, w10/m1209).** Render's Remove Card dialog takes the card off a workspace that pays for nothing, and says what is in the way otherwise ([evidence](render-artifacts/payment-method-removed.md#removing-a-card-on-render)). Stripe's portal cannot do it, because it keeps the last card of an active Subscription and bex keeps that Subscription. bex therefore has its own Remove card on the Billing page, `DELETE /v1/workspaces/{workspaceId}/billing/payment-method`, GraphQL `removeWorkspacePaymentMethod` and MCP `remove_payment_method`, for whoever holds `can_manage_billing`, except an app connected over OAuth (§ 4). Each rule below names its source: Render's bundle, or bex's own choice.

- **What refuses it, from Render.** A running service on a paid plan that is not a static site, a paid Postgres, a paid Key Value even while suspended, custom domains above the plan's included number, and a workspace plan above Hobby.
- **What else refuses it, bex's choice.** Whatever goes on billing with nobody starting it: the disk of a suspended service, a suspended paid Postgres (its storage bills), a running sandbox, a stored sandbox image or snapshot, and an active agent session. A service counts as running while only billing enforcement holds it or while its Resume is still rolling out, and as paid while its saved or its running plan is. Object storage does not count, because it is not charged for yet. An excluded or comped workspace is never charged, so nothing in it refuses. The stricter part waits for the user's sign-off ([w10/087](../.pm/w10/blocked/087.md)).
- **The refusal** is `PAYMENT_METHOD_IN_USE`, a 409 with Render's sentence and every resource that causes it (`resources`: `kind`, `id`, `name`). If the cluster or the database cannot be read, the removal is refused too.
- **Unbilled usage is charged first (Render).** The settle before a workspace delete does it ([ADR091](ADR091-agent-model-pricing.md) D10.4). A declined charge is `BILLING_BALANCE_DUE` with the invoice's link, and `BILLING_SETTLING` asks for a retry while Stripe still counts usage. Either leaves the card where it was.
- **The order.** A two-minute lease (`payment_method_removing_until`, migration `0446`) refuses paid intent first. bex then looks at what bills, settles, looks again, and only then detaches. A paid create that passed the gate just before the lease is caught by the second look, unless it writes after that. Any failure gives the lease up.
- **Every attached payment method goes (bex's choice)**, the one Stripe charges last. A card left attached would still count as a card on file.
- **The wait for a new card (Render).** None can be added until the 1st of the next UTC month: `paymentMethodLockedUntil` on the readiness read, `PAYMENT_METHOD_LOCKED` from Checkout, and the date on the Billing page and in every refusal of paid intent. The Billing Portal is refused too (bex's choice), because it can add a card, so its invoice view is closed as well; the invoices stay on the Billing page. A card added after the removal, in a Checkout or Billing Portal page opened before it, is detached. Where `BEX_REQUIRE_PAYMENT_METHOD=all`, the wait also refuses free creates.
- **Usage that arrives after the settle (bex's choice)** is held back from Stripe until a card binds again, so it opens no dunning on a workspace that did as it was told. Hours of the period that the settle closed are then never billed, and neither is anything older than the 34-day backfill horizon. The withheld-workspaces metric counts them.
- **Resuming a paid service, Postgres, Key Value or sandbox needs a payment method**, as a paid create does. Render's confirmation says the same: "I cannot create / restore my paid services".
- **Not yet run against Stripe.** The portal's refusal, one real removal and the next invoice of a Subscription with no card wait for a test-mode key ([w10/m1209/t005](../.pm/w10/blocked/m1209/t005.md)).

**A cancellation of a workspace that never bound a card is no payment failure (w21/098, 2026-11-16).** The abandoned-checkout reclaimer ([w3-routine/m172](../.pm/w3-routine/done/m172/README.md)) cancels a cardless workspace's Subscription itself, and the dunning reducer used to read the resulting `customer.subscription.deleted` (or a poll that sees status `canceled`) as a failed payment: 11 workspaces that never owed anything were put in grace, enforced and mailed. The reducer now records such a cancellation but changes no state and queues no notice when the workspace's marker is unset and Stripe did not attribute the cancellation to a failed payment or a dispute (`cancellation_details.reason` is neither `payment_failed` nor `payment_disputed`). A card-bound workspace's cancellation, and a cancellation Stripe itself ends after failed collection whatever the marker says (a mapping from before the marker existed has none), still enter grace.

**A recovery that restored nothing says so, and every billing notice carries the platform's Stripe mode (w21/104, 2026-11-16).** Recovering the 11 workspaces above through the operator `recover` override mailed each owner "[bex Test Mode] Billing recovered: Payment recovered and resources changed by billing enforcement were restored". Both claims were false: those workspaces never paid, billing never suspended one of their resources, and production's Stripe account is live mode. The notice wording is bex's own; Render documents emails for a failed payment and a suspension but no recovery mail and no test/live label, so there is no Render wording to match.

- **Wording.** The healthy notice of an operator-driven recovery (a transition whose reason starts `operator_`: `ForceBillingRecovery`, or an exclusion or comp removed with `SetBillingException`, whether it settles through the worker or goes straight to `healthy`) carries the reason `nothing_restored` when the workspace's mapping never stamped `payment_method_bound_at` (or it has no mapping) and no `billing_enforcements` row exists for it, recovered or not: the enforcer writes that row before it suspends anything, so no row means billing suspended nothing. The mail then reads "Billing status is healthy: your workspace billing status is healthy, billing enforcement did not suspend any resource in this workspace so there was nothing to restore, and a billing notice about a failed payment or a suspension no longer applies". It claims no payment and no restore, and states only what the rows prove. A payment-driven recovery (a Stripe success event, reason `payment_recovered`), and an operator's recovery of a workspace that bound a card or had a resource suspended, keep "Billing recovered: Payment recovered and resources changed by billing enforcement were restored…" unchanged. The transition and its audit row are recorded as before.
- **Why a corrected mail and not silence.** Every way into `healthy` follows a notice that said otherwise (grace, suspended, excluded), so silence would leave the owner holding an uncorrected "payment failed" or "compute suspended" mail, which for a cardless workspace is the bex mistake w21/098 fixed. A mail that asserts only the status and the absence of any suspension, and retracts the earlier notices conditionally, never states something false. An operator's recovery of a card-bound workspace that had no resource suspended keeps the payment wording; that case is not changed here.
- **Label.** The subject and footer say "Stripe Live Mode" or "Stripe Test Mode" by the platform's configured mode (the mode of `BEX_STRIPE_SECRET_KEY`, `StripeClient.ExpectedLivemode()`, handed by the billing worker to the notifier), the same for every notice and every workspace. This supersedes the w21/m336 t001 rule that a workspace with no provider mapping reads as test mode: a mapping that is gone cannot say which mode it was in, and the webhook and the reconciler already refuse any other mode than the configured one. A notice row records no mode any more (`billing_notifications.livemode` is nullable since migration 0280 and written by no one; a later migration drops it).

---

## Architecture

![Architecture: the user signs up card-free through the dashboard and Ory Kratos; the dashboard calls the bex-api auth gate, which mints the free workspace (EnsureTenant) and routes to the apps, postgres and keyvalue services and to internal/billing; a non-free create or plan change asks PaymentGate, which returns 402 unless payment_method_bound_at is set; billing opens a setup-mode Stripe Checkout, the checkout.session.completed webhook stamps the marker, and the hourly meter-event emitter sends meter events to Stripe only for card-bound or comped workspaces](assets/ADR046-payment-onboarding-and-paid-gating.svg)

Registration touches only Kratos (no card); paid intent hits `PaymentGate`'s local marker check in the service layer; the marker is stamped exclusively by the `checkout.session.completed` webhook after a setup-mode Checkout; and the emitter consults the same marker before any meter event leaves for Stripe.

---

## Consequences

- **Backend:** migration `0058_payment_method_bound` (`0057` was already occupied) adds `payment_method_bound_at` to `billing_provider_mappings`; the webhook handler stamps it monotonically after both provider defaults bind. `core.PaymentGate` is wired in `cmd/api`; gate checks cover `apps` / `postgres` / `keyvalue` / hosted-sandbox create and both dedicated and REST-PATCH plan-change paths, including Blueprint deploy/sync before any grouping/resource write. Every sandbox shape is metered, so every sandbox create is paid intent. The emitter's store selection receives the same env flag; false retains the earlier query behavior.
- **Dashboard:** paid-intent interception reusing `BillingOnboardingView`; readiness polling after checkout return.
- **Docs:** AGENTS.md env-table row; `docs/ADR018-render-parity.md` row for the 402 behavior; a `docs/render-artifacts/` capture of Render's own card-less paid-create response.
- **Tests:** gate allows free / blocks paid / exempts Mode A+B; webhook stamps the marker; emitter withholds card-less rows and back-bills after binding; `TestAuthzGuardsEveryVerb`-style sweep that every paid-intent verb consults the gate.
- **Unchanged / non-goals:** registration flow, lazy tenant creation, dunning state machine, `estimatedCost` (ADR030), free-tier _allowance pools_ for egress/build (Render's 100 GB / 500 min free-tier quotas enforced by throttling — a separate follow-up if free-tier egress abuse materializes).

---

## Alternatives considered

**Mandatory card at signup.** Rejected: diverges from Render (free tier is card-less), taxes signup conversion, and bex's lazy workspace creation means there is no natural server-side signup hook anyway — enforcement would have degenerated into a dashboard-only wall.

**Frontend-only gating.** Rejected: bex has five surfaces (REST, GraphQL, MCP, CLI, dashboard); anything not enforced in the service layer is bypassed by an API key in one curl.

**Kratos after-registration webhook.** Rejected: the tenant does not exist yet at registration time, and card entry requires a browser Checkout round-trip a server-side hook cannot perform. It would only add a Kratos→bex-api deployment dependency.

**Live Stripe readiness check in the gate.** Rejected: puts Stripe latency and availability on every paid create. The webhook-stamped local marker is already the binding source of truth; enforcement reads it locally.

**Gating on a workspace plan upgrade (`tenants.plan`).** Rejected: bex's billing is usage-based per resource tier (ADR040); `tenants.plan` is a caps vehicle (`PlanLimits`), not a billing vehicle. Gating per-resource paid tiers matches where money actually starts accruing — and matches Render, which prompts for a card at paid instance-type selection.

**Keep shipping card-less usage and let dunning handle it (status quo for §6).** Rejected: suspending a free-tier workspace over uncollectable cents of egress is hostile, and auto-creating a Stripe Customer per drive-by signup is operational sprawl with no upside.
