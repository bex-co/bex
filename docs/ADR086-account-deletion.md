# ADR086 — Account deletion: durable identity and workspace offboarding

**Status:** Accepted (2026-08-29). Source: `.pm/w2/m84`. Composes with [ADR003](ADR003-control-plane.md), [ADR012](ADR012-auth.md), [ADR024](ADR024-members.md), and [ADR075](ADR075-user-onboarding.md).

## Context

Deleting only an Ory Kratos identity would leave live memberships, Hydra credentials, SSH keys, notification endpoints, and creator references. Deleting a personal workspace first without recording the account lifecycle is also unsafe: normal human-request middleware calls `EnsureTenant`, which would mint a replacement workspace for the still-valid identity on the next request.

Account deletion is therefore a control-plane workflow, not a dashboard call to Kratos. It must preserve shared workspaces, reuse established authorization and teardown mechanisms, fail closed once it begins, and tolerate a restart between any two steps.

## Decision

### Public contract and authorization

The Core feature is `accounts` and exposes:

- `GET /v1/users/deletion-preview` and GraphQL `accountDeletionPreview`, classifying every workspace as `delete`, `leave`, or `blocked`.
- `DELETE /v1/users` with `{ "confirmation": "sudo delete my account" }` and GraphQL `deleteAccount(confirmation: String!)`, durably requesting deletion and returning its state. The internal begin operation is idempotent; after intent commits, public requests from an old session fail closed with `ACCOUNT_DELETION_PENDING`.
- no MCP tool. An irreversible identity-boundary operation is intentionally unavailable to autonomous tool callers.

Every verb begins with the normal `can_view` Core authorization check. It then requires `Identity.Method == "session"` and `Identity.Human == true`; an API key, machine OAuth client, or delegated human OAuth token is refused even when it represents the same subject. Confirmation is case-sensitive and exact. The phrase is Render's: its Delete Account dialog asks for `sudo delete my account` (dashboard bundle, read 2026-12-23). bex asked for `delete my account` until then.

| code | status | meaning |
| --- | --- | --- |
| `ACCOUNT_DELETION_BLOCKED` | 409 | one or more workspaces would be orphaned |
| `ACCOUNT_DELETION_PENDING` | 409 | onboarding or an ordinary request followed a recorded intent |
| `ACCOUNT_DELETION_UNAVAILABLE` | 503 | a required deletion dependency is unavailable |
| `BILLING_BALANCE_DUE` | 409 | charging a workspace's unbilled usage failed; see § Settle before delete |

`ACCOUNT_DELETION_BLOCKED` includes workspace ids and display names, never Kratos identity ids. Each blocked row, in the preview and in the refusal's `workspaces`, carries a `reason`, and `organizationId` when the reason is about the workspace's organization (added 2026-12-24; both are nullable on GraphQL and absent from REST rows that do not block). The message and the dashboard say what to do about each reason present:

| `reason` | what unblocks it |
| --- | --- |
| `last_admin` | promote another member, remove the other members, or delete the workspace |
| `organization_primary` | promote another member of the primary, or another organization Owner joins it as admin; the only Owner makes someone else an Owner first |
| `last_organization_owner` | make someone else an organization Owner |

### Workspace disposition

Preview and the intent transaction apply the same matrix. The transaction locks the subject's memberships in deterministic workspace-id order and rechecks it; a stale preview never authorizes destruction.

| membership state | disposition | result |
| --- | --- | --- |
| caller is the only member | `delete` | invoke existing `workspaces.Service` teardown, including external purgers |
| another admin remains | `leave` | revoke OpenFGA membership, remove the member row and member-cascaded data; clear `tenants.owner_identity_id` if it names the caller |
| other members remain, but none is another admin | `blocked` | write nothing destructive; return `ACCOUNT_DELETION_BLOCKED` with actionable workspace details |

An organization ([ADR115](ADR115-organizations.md)) other people use outlives the account and keeps an Owner (added 2026-12-24). After the matrix, for each organization the caller belongs to:

| organization state | effect on the plan |
| --- | --- |
| every workspace in it goes with this account, and it has no other Owner | none: the organization goes with the account, its primary last |
| otherwise, and the primary would be deleted or is blocked | the primary is `blocked`, `organization_primary` |
| otherwise, and the caller is its only Owner | the primary is `blocked`, `last_organization_owner`, listed even when the caller is not in it |

The one who stays has to stay: an admin or Owner whose own account deletion is accepted counts neither here nor when another admin or Owner is demoted, removed or leaves. The transaction takes each organization's lock after the workspace locks, so of two Owners who delete at the same moment one is accepted and the other is blocked.

From the moment a deletion is accepted, its `delete` workspaces take no one in: accepting an invite, joining through the organization, a role change and a transfer into an organization that ends with it are refused as `404`; an invite answers `INVITE_INVALID`, "the workspace this invite is for is being deleted" (or "the organization"). A join that commits first is seen by the transaction, which then blocks. A join, a role change, a member's removal, a new webhook and the deletion itself each wait at most 5 seconds for another change to the workspace, then answer the retryable `503 WORKSPACE_BUSY`. The worker's teardown of a workspace waits for its mark in the same way (`StartTenantDelete`), and a pass that cannot get it is retried. So the plan stays true while the worker carries it out, and the worker never refuses a workspace on organization grounds. Its teardown removes the organization's OpenFGA tuples and audit-log keys with a primary, and records a deleted secondary in the surviving organization's log; plans stored in another order finish the same way.

This is deletion-specific offboarding, not general workspace ownership transfer. A surviving workspace is administered by its remaining admin; an owner-identity binding is an onboarding uniqueness key and is cleared rather than reassigned.

### Settle before delete

_Shipped 2026-11-05 ([ADR091](ADR091-agent-model-pricing.md) D10.4, w10/m14 t015)._ With Stripe billing enabled, every workspace deletion settles the workspace's balance before anything is torn down. That covers the public workspace delete (GraphQL `deleteWorkspace`, its only surface) and each `delete` workspace of an account deletion (REST `DELETE /v1/users`, GraphQL `deleteAccount`). With billing disabled (no Stripe key), deletion is unchanged.

1. **Contract.** The workspace's Customer and live Subscription are resolved without creating anything. No Customer, a Customer already carrying the `bex_deleted_at` retirement marker, or no live Subscription means there is nothing to settle: either nothing was ever billable, or an earlier attempt of this deletion already got past the Stripe purger (see 5). The settle is then a no-op and exports nothing.
2. **Export.** Every pending `usage_hourly` row of the workspace is sent to Stripe now, past the seal horizon. The billing floor, held meters, Mode A exclusion and the payment-method withholding still apply. Every closed hour is exported. The open hour is exported only for the agent-model cost meter, whose row stops growing after its first export attempt. A deletion that is then refused therefore cannot leave a half-exported row that keeps accruing.
3. **Invoice.** If the contract already has an open or uncollectible invoice (typically the invoice of an earlier declined settle), bex pays that and does not invoice again. Otherwise bex first waits until Stripe has aggregated everything it exported: it polls the meter event summaries (`GET /v1/billing/meters/{id}/event_summaries`, filtered by the Customer, over the Subscription's current period) of each meter bex exported to, with backoff for up to 20 seconds in an API request (less when the request's own deadline is nearer, so the refusal still arrives in time) and up to 150 seconds in the account-deletion worker's teardown (amended 2026-11-12: a Stripe test-mode probe measured 55–62 seconds of summary lag), until each covers what bex sent for that period, converted to meter units exactly as the export converts them. If Stripe has not caught up, the deletion is refused with the retryable 503 `BILLING_SETTLING` ("Final usage is still being processed; try deleting again in a minute") and the Subscription is not touched; the dashboard's deletion flows retry it every 15 seconds for up to 3 minutes, showing "Finalizing final usage…". A meter whose summary is short by more than the last hour's exports cannot be catching up (the event was dropped, or billed to an earlier Customer); that shortfall is logged and counted and does not block the deletion. bex then previews the upcoming invoice and, only when it is above zero, resets the Subscription's billing cycle anchor to now with `proration_behavior=always_invoice` and `payment_behavior=default_incomplete`. Stripe ends the service period early and invoices the shortened period's metered usage at once, without attempting payment and without cancelling anything; bex finalizes the invoice if it is still a draft. Cancelling with `invoice_now` would bill the same usage, but only after the Subscription is gone, which is the wrong order when the charge can fail.
4. **Charge.** Each invoice is paid exactly once, off-session, with the default payment method. If any charge is declined, the deletion is refused with 409 `BILLING_BALANCE_DUE`. Its params (REST body, GraphQL extensions) are `workspaceId`, `invoiceId`, `amountDueCents`, `currency` and `hostedInvoiceUrl`, Stripe's hosted payment page; the message carries the link too, for MCP-style text clients. Nothing has been torn down: the settle runs before membership revocation and every purger, so the workspace, its members, its resources and its live Subscription are intact. The open invoice keeps the agent-model mint refused (ADR091 D10.3) through its `invoice.payment_failed` webhook.
5. **Proceed.** Once the invoice is paid, the same deletion proceeds: the retry exports nothing new and its preview shows nothing due. The Stripe purger runs last among the pre-cascade purgers and cancels the Subscription with `invoice_now`, which bills whatever reached Stripe in between. Because it is last, a retry after it has run finds no live Subscription and settles nothing.

**Billing date.** Each settle that previews an amount due resets the Customer's billing cycle anchor, so a declined settle moves the customer's billing date to the moment of the attempt (one reset per attempt whose preview showed an amount due). A retry after a decline finds the open invoice and pays it instead of resetting again, so retrying never moves the date further. A settle with nothing due (a comped workspace, or usage already invoiced) leaves the billing date alone.

Account deletion settles each `delete` workspace synchronously in `DELETE /v1/users` / `deleteAccount`, **before** the intent commits and within 25 seconds (inside bex-api's HTTP write timeout), so a refusal reaches a user who can still sign in and pay. The worker's teardown settles again for usage between the request and the cleanup, except within 5 minutes of the intent, when the request's own settle stands. A refusal there is a worker failure: `last_error` stores only the code (`BILLING_BALANCE_DUE` or `BILLING_SETTLING`, never the link), the identity is kept, and the step retries with backoff until the invoice is paid (ADR091 D10.4, "the identity is kept until the balance is settled"). The first `BILLING_BALANCE_DUE` refusal of a deletion emails the hosted invoice link to the account's address, read from the identity provider, which still holds it at that step, because the account can no longer sign in to see the dashboard.

The dashboard shows the refusal as "This workspace has an unpaid balance of $X" with a **Pay invoice** link (new tab; only an https link on a `stripe.com` host is rendered), in both the workspace danger zone and the account Danger zone.

Known limits. Usage the rollup has not yet written cannot be settled: a Prometheus-metered meter's open hour, and a just-closed hour before the hourly rollup runs (up to about two hours of compute), plus a sandbox meter's open hour. This matches the pre-ADR091 behavior; that usage, and any usage that reaches Stripe after the settle, is billed by the purger's `invoice_now` invoice, which is charged asynchronously and goes through normal dunning. Exported usage itself is not at risk of missing the settle invoice: the settle waits for Stripe's meter summaries to cover it before invoicing. An unpaid invoice of an already-cancelled Subscription is not charged by a later settle (there is no live contract left to settle). The settle's Stripe calls are verified against a stub only.

### Durable state machine and ordering

`account_deletions` is a subject-keyed tombstone in the control-plane database. It contains state, the immutable anonymization marker and workspace plan, retry/claim timestamps, attempt count, and a bounded sanitized error. It never contains an email, display name, session, OAuth token, or bearer credential. The begin transaction deletes pending invites addressed to the normalized account email and anonymizes matching accepted invite, audit, workspace billing, and creation-attempt addresses after inserting the intent but before the atomic commit, so this PII never has to survive in worker state. It also retires nonterminal workspace-creation attempts. Subject cleanup later replaces every owned attempt's subject and billing address, including an address different from the account email; provider correlations remain available for financial cleanup.

| state | durable work | next state |
| --- | --- | --- |
| absent | authorize, preflight and atomically insert intent | `pending` |
| `pending` | claim with a lease; revoke credentials and transient state | `cleaning` |
| `cleaning` | delete sole-member workspaces; leave eligible shared workspaces; anonymize retained provenance | `identity` |
| `identity` | revoke all Kratos sessions, then delete the identity | `done` |
| `done` | no work; tombstone remains | `done` |

Every operation is idempotent and a worker resumes from stored state after Postgres, OpenFGA, Hydra, a workspace purger, or Kratos fails. Failure releases the claim, stores only a bounded operator-safe reason, and schedules retry with backoff. Operators may inspect and retry the row; users cannot cancel once intent is recorded.

Two ordering invariants are absolute:

1. Intent commits before cleanup. `EnsureTenant` consults the tombstone before cache use, invite redemption, or personal-workspace creation and returns `ACCOUNT_DELETION_PENDING`. This prevents workspace resurrection while the identity can still present a session. A tombstone that cannot be read fails the request closed with `503 tenant onboarding unavailable: account deletion check failed (workspace store)`, even for a person whose workspace is cached or recently resolved, because it could be a deletion in progress (w32/m446, [ADR012 §8f](ADR012-auth.md#8f-what-the-gate-answers-when-a-dependency-fails-w32m446)).
2. Kratos identity deletion is last. Before it, every failure is recoverable by the durable worker without asking the user to authenticate again. Kratos delete treats both `204` and `404` as success; afterward no cleanup remains. The `done` tombstone survives so the old subject can never be onboarded again.

### Data disposition

The opaque deleted marker is `deleted:<own-id>`. It retains event correlation but contains no email, name, or active Kratos subject.

| store / field | disposition | rationale |
| --- | --- | --- |
| `account_deletions.subject` | retain permanently | fail-closed tombstone prevents re-onboarding the deleted subject; contains no email or credential |
| `tenant_members.subject` | remove through member/workspace teardown | authorization source; dependent reconciliation and push rows cascade |
| API keys (`CreatedBy`) | hard-delete: unbind, then delete the Hydra client | a key is a delegation of the subject's authority, so it cannot outlive the subject. **No longer deletion-only (w2/m163):** the same `apikeys.AccountTeardown` path now runs on every membership exit, narrowed to the workspace being left ([ADR024](ADR024-members.md) § Guardrails). Account deletion stays **global by subject** — narrowing it here would leave a deleted account's keys alive in every workspace but one. **S3 access keys** (w21/m498, [ADR112](ADR112-object-storage.md) D3) are disposed in the same teardown: the rows and their OpenBao secrets are deleted, and a workspace's delete purges the rest |
| `tenants.owner_identity_id` | null on surviving workspace; workspace cascade otherwise | prevent remint binding without ownership transfer |
| `tenants.email` | clear when it is the account's email, so the workspace's email is its owner's again; workspace deletion removes the row | a shared mailbox is the workspace's, independent of the departing member |
| `tenants.billing_email` | anonymize matching account email on surviving workspaces, which reads as none set: the billing email is the owner's account email again, and no notice is mailed to the placeholder (`store.LiveEmail`, w3-routine/384). The Stripe Customer takes that address within about 15 minutes (`billing.CustomerEmails`, w3-routine/386), without the deletion waiting on Stripe; workspace deletion removes the row | alternate workspace-owned billing contacts remain financial contact data, independent of the departing member |
| `workspace_creation_attempts.owner_subject`, `.billing_email` | anonymize subject and every owned attempt address; also anonymize matching account email at intent time | keep provider customer/setup/payment/subscription correlations and cleanup state for retries; terminal rows still expire after 30 days, rather than deleting a financial-cleanup capability early |
| `owner_ids.subject` | replace with deleted marker and retain `own-*` mapping | keep public provenance stable without active subject |
| `notification_settings.subject` | hard-delete | personal preference; no FK cascade |
| `ssh_keys.subject` | hard-delete before identity deletion | bearer access credential |
| `ssh_sessions.subject` | anonymize | operational history, not active credential |
| `github_connect_transactions.subject` | hard-delete | transient authorization transaction |
| `github_claim_selections.subject` | hard-delete | the same class ([ADR078](ADR078-github-workspace-connections.md) §3a, w2/m162): a short-lived, single-use, subject-bound memo of a completed proof. Anonymizing would leave a selection nobody may complete but the row still names a workspace; the table also CASCADEs on its workspace, because expiry alone is not retention — its sweep is piggybacked on writes |
| `cli_telemetry_events.subject` | hard-delete | usage telemetry, not security history; the row's stable `installation_id` would re-link an anonymized subject |
| `deploys.triggered_by` | anonymize on surviving workspace resources; resource/workspace cascade otherwise | trigger provenance must not retain an active identity after deletion |
| `cron_run_actors.triggered_by`, `cron_run_actors.canceled_by` | anonymize on surviving workspace resources; app cascade otherwise | who triggered or canceled a cron run (w4/631) must not retain an active identity after deletion |
| `webhook_delivery_attempts.requested_by` | anonymize manual replay provenance; endpoint/workspace cascade otherwise | immutable evidence permits only replacing this field with the subject's recorded deletion marker, with every other field unchanged; replay idempotency and delivery evidence survive |
| `product_activity_events.actor_id`, `.actor_type` | clear identifier and set actor type to unknown; workspace cascade on workspace deletion | retain bounded resource-adoption facts without a creator identity; recorder checks the deletion tombstone under the subject lock |
| `oauth_revocations.client_id` | retain | OAuth application correlation and permanent machine revocations remain meaningful after identity cleanup; a client identifier is not a bearer secret |
| `oauth_revocations.subject` | replace with deleted marker and retain | retain fail-closed revocation history without an active subject |
| `device_push_subscriptions`, `webpush_subscriptions`, `push_notifications`, `push_deliveries`, `membership_role_reconciliations` | membership FK cascade | member-scoped state |
| `tenant_invites.invited_by` | anonymize | retain inviter provenance |
| `tenant_invites.email` | delete pending invites addressed to the account; anonymize accepted history, which no read answers: a used invite is refused before its address | same-email registration must not inherit an old invitation or retained PII |
| `sandbox_lifecycle_events.user_email`, `.actor_subject`, `.api_key_id` | anonymize matching account email at intent time, then clear all three on every event the subject made, an address from before an email change included | a sandbox's created event names its creator by email; afterwards it names nobody (`store.LiveEmail`, w3-routine/384) |
| `registry_credentials.created_by`, `webhook_endpoints.created_by` | anonymize for surviving workspace; cascade otherwise | workspace resources continue without exposing subject |
| `audit_events.caller` and email-valued `target_name` | anonymize | retain security history with identity and address severed |
| `audit_events.caller_method`, `.oauth_client_id` | retain with the row | method is a category; OAuth application provenance does not restore the anonymized human caller |
| `audit_events.source_ip`, `.user_agent` | retain for the audit retention window; the 90-day sweep clears them, and the row stays without them | where an action came from is security history (w9-routine/m450), kept as `ssh_sessions.remote_address` is; with the caller anonymized the row names no account, and the address and agent are gone when `BEX_AUDIT_RETENTION_DAYS` passes (see the 2026-12-30 amendment) |
| `billing_export_issues.actor` | retain on account deletion; workspace cascade on workspace deletion | internal control-plane callers supply an operator label for financial repair provenance; it is not an authenticated customer identity binding |
| `egress_attack_windows.actor`, `.withdrawn_by`, `egress_attack_window_changes.actor` | retain on account deletion; workspace cascade on workspace deletion | the bex operator who declared, extended or withdrew a DDoS attack window over the internal control-plane API ([ADR023](ADR023-usage-metering.md#bandwidth-served-to-a-ddos-attack-is-not-billed-w4m709)); an operator label on a billing record, not a customer identity binding |
| Hydra API-key clients marked `bex.co/created-by` | unbind from workspace/OpenFGA, then delete | remove subject-owned machine credentials safely |
| Hydra grants, access/refresh tokens, consent/login sessions | revoke/delete through Hydra admin | delegated access must stop independently of Kratos |
| Kratos sessions | delete immediately before identity | invalidate every browser session |
| Kratos identity | delete last; `204` and `404` converge | final irreversible record |
| Stripe customer/subscription/invoice/usage history | retain under legal policy; sever active bex access links | financial records are not identity credentials |

_Amended 2026-10-30 by [ADR091](ADR091-agent-model-pricing.md) D10:_ before deletion proceeds, all unbilled usage for the workspace is flushed past the seal horizon, invoiced and charged. A failed charge refuses the deletion with `BILLING_BALANCE_DUE` and a payment link, and the identity is kept until the balance is settled. Shipped 2026-11-05; see § Settle before delete.

The dropped `mcp_workspace_selections` table has no live disposition. Future subject/provenance columns must extend this table and cleanup before shipping.

### Schema coverage contract

This ADR is authoritative for **policy**. The real-PostgreSQL censuses enforce **coverage**; an inventory entry may never promise less cleanup than its ADR row. Update the policy, implementation, and inventory together. The tests inspect the migrated schema, so an FK added after a table's original migration counts, while removing that FK exposes the gap.

- `TestAccountDeletionInventoryPG` in `lego/backend/internal/store/accounts_pg_test.go` enumerates base-table columns by shape: `subject`, `email`, `identity_id`, `user_id`, and `client_id` with optional prefixes; every `*_by`; and `actor*`/`caller*`. Each has a `delete`, `anonymize`, `cascade`, or `retain` disposition with a reason. Broad matches such as `actor_type` and `caller_method` still require an explicit declaration.
- The tenant census in `lego/backend/internal/store/tenant_scope_census_pg_test.go` enumerates `tenant_id`, `workspace_id`, and `owner_id`. Each column must have a validated `ON DELETE CASCADE` path for that exact key to `tenants.id`, a declared registered workspace purger, or explicit retention. A cascade on another column is insufficient; transitive membership/notification cascades are valid. Composite `MATCH SIMPLE` foreign keys must have non-null sibling columns so nulls cannot bypass the constraint; `MATCH FULL` also preserves that invariant.
- Both guards share schema enumeration and inventory validation. Transactional mutation tests add undeclared tables/columns to the real schema and require readable rejection, then roll back. Stale declarations also fail, so removed columns cannot leave misleading policy entries.

Workspace teardown cascades pure workspace state, including one-off `jobs`, `datastore_event_facts`, `datastore_observed_checkpoints`, and `service_event_index`. The migration removes existing orphan rows before validating the new constraints. An audit arriving after workspace deletion remains audit history without recreating a workspace event projection. External resources still use the existing registered purgers before the tenant row is deleted; the SQL census does not replace that lifecycle.

The following SQL tables deliberately survive tenant deletion:

| table | retention and reason |
| --- | --- |
| `audit_events` | security history; the startup and daily audit sweeps delete a deleted workspace's or organization's rows after `BEX_AUDIT_RETENTION_DAYS` (90 days by default), and a living one's after `BEX_AUDIT_EVENT_RETENTION_DAYS` (365 days by default); account deletion anonymizes identity fields in every kept row |
| `ssh_sessions` | operational history under the same sweep, after `BEX_AUDIT_RETENTION_DAYS`; account deletion anonymizes subject |
| `cli_telemetry_events` | diagnostics under the same retention sweep; account deletion deletes the subject's rows, including linkable installation identifiers |
| `workspace_creation_attempts` | provisional workspace IDs precede tenant existence, so no tenant FK is possible; retain provider correlations for financial compensation and retry, anonymize account fields, and sweep terminal rows after 30 days (batches of 100). The 15-minute cleaner runs when workspace billing is configured; disabling it pauses reclamation |
| `billing_agent_model_writeoffs` | agent-model bad debt (ADR091 D10): one row per written-off invoice, holding the Stripe customer id, workspace id, usage month and amounts. It is kept as a debt record after the workspace is deleted, deleted when the invoice is later paid, and purged 7 years after the write-off by the billing worker's daily retention pass. See the amendment below |
| `agent_session_dispatches` | durable recovery intent must survive session deletion to catch late sandbox creation and egress-policy writes. Normal binding or completed predecessor cleanup removes the corresponding intent; generic abandoned tombstones have **no age-based GC** and retry indefinitely. After tenant deletion the workspace sandbox key is gone, so those retries cannot recover through that key; workspace sandbox/namespace purgers own teardown. This is explicit safety retention, not a claim that the worker bounds table size |

_Amended 2026-11-05 by [ADR091](ADR091-agent-model-pricing.md) D10 (w10/m14 t014):_ an invoice written off as uncollectible records its agent-model share in `billing_agent_model_writeoffs` (Stripe customer id, workspace id, usage month, amounts; no email, name or card data). The row is not deleted with the workspace or account: it is the record of a debt, and a future D10.6 check may use it to refuse a new workspace for the same payer. It is deleted when the invoice is paid and purged 7 years after the write-off (`store.AgentModelWriteOffRetention`, run by the billing worker's daily retention pass, which runs while Stripe dunning is enabled).

_Amended 2026-11-05 (w10/m14 t015, ADR091 D10.6):_ the write-off row also keeps the Stripe fingerprint of the card whose charge of the written-off invoice failed, else the Customer's default card (`card_fingerprint`, nullable; never logged). While the row exists, binding a card with that fingerprint in any workspace is refused, including after the debtor's workspace or account is deleted. A fingerprint identifies a card number only within bex's Stripe account; it is not card data and carries no name, email or number.

_Amended 2026-12-30 (w6/498):_ an audit log keeps its rows for 365 days (`BEX_AUDIT_EVENT_RETENTION_DAYS`), as Render still lists rows older than 90. What this ADR promised for 90 days keeps its 90 days (`BEX_AUDIT_RETENTION_DAYS`):

- An older row stays without its client address and user agent, which the daily sweep clears. The privacy policy on bex.co (read 2026-12-30, effective 2026-12-26) names IP addresses in server logs and gives no time limit, so the limit is this ADR's own.
- A row no log lists is deleted: a deleted workspace's or organization's, an agent session's, and a refusal's that named no workspace.

Account deletion has no age limit: it anonymizes the caller, the service event actor and an email-valued target name in every row still stored.

### Dashboard behavior

Account Settings ends with a localized fifth section and navigation item named **Danger zone**. It names workspaces to delete or leave, lists blockers and recovery choices, and requires the exact confirmation phrase. Its pending skeleton preserves the fifth navigation item, section bounds, heading/action placement, and responsive layout.

After acceptance, the dashboard signs out locally and shows a non-retrying completion state. It never calls Kratos admin. Old-session requests fail closed with `ACCOUNT_DELETION_PENDING`; the worker owns convergence.

## Recovery and verification

Operators inspect `account_deletions`, repair the dependency, and let the worker retry or restart the API. They must not remove a pending tombstone to restore login because that can resurrect a personal workspace. A `done` row is permanent absent separately reviewed subject-id collision recovery.

Release proof uses an isolated real stack with a sole-member workspace and running resource, a shared workspace with another admin, a blocked last-admin workspace, API and SSH keys, a connected OAuth agent, and a second browser. It injects failures at each external seam and proves restart resumption, repeat processing, credential/session invalidation, external cleanup, shared-workspace survival, and same-email registration producing a new subject and clean personal workspace.

## Consequences

- Account deletion is asynchronous after one durable authorized request.
- The tombstone is retained and suppresses onboarding for the old subject.
- Shared workspace resources survive and retained creator labels are anonymized.
- A last-admin blocker must be resolved before deletion begins.
- General ownership transfer and personal-data export remain out of scope.
