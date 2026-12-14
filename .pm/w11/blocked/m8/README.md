# w11 · m8 — Tier-2 mobile quick actions

**Worker:** worker11 **Goal:** add ADR048's narrow fast-follow conveniences—single env-var edit, cron controls, datastore companion views, usage glance, and invite acceptance—without importing desktop bulk/admin/configuration surfaces. **Status:** todo (t001–t007 and t009 done; t008 waits on m5/t007's signed-device gate)

## Gating

Start after `w11/m3/t009` and `w11/m4/t008`; independent of agent milestones.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Add one-at-a-time env-var quick view/edit — **DONE** | 60m | w11/m3/t009, w11/m4/t008 |
| t002 | Add cron history, run-now, and cancel controls — **DONE** | 60m | t001 |
| t003 | Add Postgres/Key Value status and read-only insights — **DONE** | 60m | t002 |
| t004 | Add honest usage and month-to-date glance — **DONE** | 90m | t003 |
| t009 | Add secure invite-link acceptance and verification plumbing — **DONE** | 90m | t004 |
| t005 | Audit Tier-2 scope exclusions and Render parity — **DONE** | 30m | t009 |
| t006 | Simplify — **DONE** | 20m | t005 |
| t007 | Test coverage — **DONE** | 60m | t005 |
| t008 | Closeout | 10m | t007, w11/m5/t007 |

## Definition of done

One env var can be deliberately viewed/edited with atomic conflict detection, cron history/run-now/cancel works without accepting impossible suspended runs, datastore status/freshness/read-only insights render, usage/month-to-date reports evidence coverage honestly, and OS-verified HTTPS invite links redeem safely with browser fallback. Bulk import, env groups, secret files, parameter/PITR/failover/allowlist/plan controls, billing administration, and destructive actions remain absent. Every reused verb preserves authorization, audit, error, and confirmation behavior across existing surfaces.

## Source + Goal linkage

- **Source:** ADR048 D3/M3 fast follows.
- **Goal linkage:** extends mobile convenience after the core supervision/safety loop is proven, without diluting ADR048's phone-not-configuration thesis.
- **Expected outcome:** common narrow follow-ups finish from a phone while consequential setup remains desktop-only.
- **Why now:** it is sequenced behind evidence and safe-operation patterns, reducing scope and safety risk; it does not wait on agent phase 2.
- **Render parity:** included for env, cron, datastore, usage, and invite contracts; deliberate mobile omissions are documented rather than treated as API drift.

## Note from w10/m1104 (2026-12-14)

Signing in no longer joins an invited workspace or organization, and an invite is accepted only by the account whose verified email it was sent to, as on Render ([ADR024 § Invites](../../../../docs/ADR024-members.md#invites-pending-row--joined-by-the-invitees-click-w10m1104)). For the mobile invite screen (t009's `MobileAcceptWorkspaceInvite`, `invite-controller.ts`):

- `acceptWorkspaceInvite` and `acceptOrganizationInvite` now take `token` or `inviteId`; the token document keeps working unchanged.
- Another account's accept is refused `INVITE_EMAIL_MISMATCH` (403) with Render's sentence "This invite was sent to a different email address. Please switch accounts to accept the invite." The controller should treat it as terminal for this account and offer switching accounts, not retry it.
- The person's own pending invites are `viewerWorkspaceInvites` and `viewerOrganizationInvites`, each accepted by its `id`.
