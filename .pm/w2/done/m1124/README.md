# w2 · m1124 — Every "contact support" in the dashboard opens `support@bex.co`, as Render's does

**Worker:** worker2 **Goal:** every dashboard line that tells the reader to contact support renders "contact support" as a link to bex's support contact, `support@bex.co`, as Render's dashboard links its own on each of those lines; and the logical-replication note's link carries Render's four request inputs, so a workspace can make the request `w34-routine/m541`'s operator verb answers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on | status |
| --- | --- | --- | --- | --- |
| [t001](done/t001.md) | One support contact for the dashboard: `SUPPORT_CONTACT_URL` and a shared `SupportLink` | 30m | — | done |
| [t002](done/t002.md) | Service pages link support: crash-loop suspension, custom-domain billing, disk size cap, five snapshot lines | 1h | t001 | done |
| [t003](done/t003.md) | Every other "contact support" links it: databases, deploys, env groups, Blueprints, usage, sandboxes, agent sessions | 1h | t001 | done |
| [t004](done/t004.md) | A locale guard refuses a "contact support" line without the link | 30m | t002, t003 | done |
| [t005](done/t005.md) | A workspace asks for logical replication at `support@bex.co`, with Render's four inputs prefilled (`w34-routine/002`) | 45m | t003 | done |
| [t006](done/t006.md) | Render parity | 30m | t004, t005 | done |
| [t007](done/t007.md) | Simplify | 20m | t006 | done |
| [t008](done/t008.md) | Test coverage | 40m | t006 | done |
| [t009](done/t009.md) | Closeout | 10m | t007, t008 | done |

Total: **9 tasks, ~5h25m**.

## Definition of done

1. Every dashboard message, in all eight locales, that tells the reader to contact support draws "contact support" through one `SupportLink` whose `href` is `mailto:support@bex.co`. `CUSTOM_DOMAINS_SUPPORT_URL` is gone, the custom-domain lines (`w4/848`) use the same link, and the plan picker's Enterprise "Get in touch" still opens `mailto:hello@bex.co` (a sales contact, not support).
2. A test over every `dashboard/src/**/locales/*.ts` fails on a message that asks the reader to contact support without the link placeholder (t004). Component tests assert the link's `href` on at least the deploy platform error (`deploys.reason.platform_error`), a disk snapshot line and the database storage alert's `support` ending.
3. The logical-replication note's link opens a mail to `support@bex.co` whose subject names the database's `dpg-` id and whose body asks for Render's four inputs. ADR009 § Logical replication names the channel, and `w34-routine/002` is closed in `done/` with the user's decision.
4. `yarn lint && yarn test` pass in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-14), item 1, with item 5 (`w34-routine/002`) folded in as t005 because it edits the same database note as t003. Filed by `/pm to w2`. **The user named `support@bex.co` as bex's support contact on 2026-12-14.**
- **Render:** the dashboard bundle (`index-C1TLYQNg.js`, read 2026-12-14) draws "contact support" as a link component that opens Render's Intercom messenger and falls back to `mailto:support@render.com`. Render uses it on the suspension banner, failed database exports, sandbox errors and its plan pages. Its Help menu's last entry is Contact support. Render's pricing table lists Email and Chat support on every plan (`lego/backend/internal/pricing/testdata/render-plan-table.tsv`, the Support rows).
- **Verified in code (2026-12-14, local `main` on `origin/main` `da7ce7230e`):** sixteen English messages say "contact support" as plain text. By key:
  - **services:** `suspendedNoticeCrashLoopBody`, `domainRefusedBillingAdmin`, `diskSizeAboveMax`, `diskSnapshotsFailedReadBody`, `diskSnapshotsFailedConfigBody`, `diskSnapshotsFailedOtherBody`, `diskSnapshotsOverdueBody`, `diskSnapshotsNotRunningBody`;
  - **databases:** `connLogicalReplicationBody`, `storageAlmostFullSupport`;
  - **others:** `deploys.reason.platform_error`, `envGroups.availabilityRepairRequired`, `blueprints.syncNotFullySyncedBody`, `usage.billingLifecycleUnknown`, `sandboxGroupPages.errorUnknown`, `agentSessions.spendReachedBody.capMax`.
- **Prior work:** only the custom-domain lines link support, through `CUSTOM_DOMAINS_SUPPORT_URL = "mailto:hello@bex.co"` (`dashboard/src/features/services/components/custom-domain-allowance.tsx`, `w4/848`). `services.diskSizeAboveMax`'s description still says "bex has no support address to link".
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Custom domains](../../../../docs/ADR018/custom-domains.md) (the support link `w4/848` shipped); [ADR009 § Logical replication](../../../../docs/ADR009-postgresql-management.md#logical-replication-w34-routinem541).
- **Expected outcome:** a user told "this is a platform error, contact support" writes to bex in one click from the page that told them, with the reference id beside the link. A workspace that wants logical replication sends the request bex's operators act on.
- **Why now:**
  - Sign-up has been open since 2026-11-21. Several of these lines report bex's own failures (a platform error on a release, a failed or overdue disk snapshot, a sandbox error) and leave the customer with nowhere to go.
  - `w4/848` linked one feature, so the dashboard now links support on some pages and not on others.
  - `w34-routine/002` has waited since 2026-11-21 for exactly this channel.
- **Assumption (the user's, not a worker's):** mail to `support@bex.co` reaches someone. `bex.co` has Cloudflare MX records, but DNS does not show whether Email Routing has a `support@` rule. A worker does not create mail routes; if a test mail cannot be confirmed, record that in t006 and ship the links anyway (the address is the user's decision).
- **Not here:**
  - the Help menu's entries: [w2/131](../../done/131.md);
  - ADR018's Help & support row and the pricing ledger's Email/Chat rows: [w2/132](../../132.md);
  - bex.co's own help pages in `bex-co/eden-cms-v2`, which are not filed because pushing there needs the user's permission (the gate of `w4/730`);
  - plain-text "contact support" in API error messages (`lego/backend/internal/sandbox/service.go`, `lego/backend/internal/apps/disks.go`, `lego/operator/internal/controller/build_failure.go`), which are API text, not dashboard links;
  - live chat, a staffed channel no worker can provide, recorded by w2/132.
- **Render parity task:** included (t006). The dashboard changes; REST, GraphQL and MCP do not.
