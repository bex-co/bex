# Fixture ledger

A fixture shaped like `docs/render-artifacts/dashboard-operations.md`.

| Flag | Called from | Disposition | Pointer |
| --- | --- | --- | --- |
| `oauth_proxy` | `Settings` | flagged | A frontend flag: the per-service Authentication setting (`w1/148`) |
| `okta-app-available` | `Settings` | flagged | SSO is a non-goal (ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—)) |
| `postgres-parameter-overrides` | `index` | flagged | Reopen `w2/066` D2=A: the overrides card |
| `sandbox_shell` | `index` | flagged | A frontend flag on a route loader: compare `w1/152` |
| `share-postgres` | `index` | flagged | Legacy sharing; nothing to reopen (ADR018 § Identity, workspaces & account: Workspace members & roles) |
| `skip-banner` | `index` | flagged | Compare bex's banner (ADR018 § Billing & invoicing: Unpaid invoice, suspension and recovery) |

## Fragments and enums bex mirrors

| Fragment | Selection | Pointer |
| --- | --- | --- |
| `allSandboxEvents` | `{ ...sandboxEventFields ...sandboxLifecycleEventFields }` | The Events tab (`w1/m658`) |
| `sandboxEventFields` | `{ id timestamp outcome label __typename }` | The Events tab (`w1/m658`) |
| `sandboxLifecycleEventFields` | `{ lifecycleType trigger source user { id email avatarDownload { url } } }` | Trigger and source (`w8-routine/m992`) |

| Enum | Values | Pointer |
| --- | --- | --- |
| `sandboxEventFields.outcome` | `ERROR IN_PROGRESS SUCCESS` | The Events tab (`w1/m658`) |
| `sandboxLifecycleEventFields.lifecycleType` | `CREATED ERRORED READY RESUMING SUSPENDED SUSPENDING TERMINATED` | The fold (`w8-routine/m994`) |
| `sandboxLifecycleEventFields.source` | `API CLI DASHBOARD SDK SSH` | Trigger and source (`w8-routine/m992`) |
| `sandboxLifecycleEventFields.trigger` | `CONNECTION GROUP_SUSPENDED IDLE_TIMEOUT MANUAL SYSTEM WORKSPACE_SUSPENDED` | Trigger and source (`w8-routine/m992`) |

## Operations

### Services

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `server` | query | matched | ADR018 § Services & lifecycle: Get service |
| `serviceEvents` | subscription | matched | ADR018 § Services & lifecycle: Service events / activity feed |
| `statusQuery` | query | matched | ADR018 § Services & lifecycle: Get service |
| `updateServer` | mutation | matched | ADR018 § Services & lifecycle: Get service |

### Deploys and billing

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `addPromotion` | mutation | non-goal | DO_NOT_DO: ADR071 tenant billing credits |
| `allFrontendFlags` | query | n/a | Render's frontend-flag plumbing |
| `ownerFeatureFlags` | query | n/a | Render's feature-flag plumbing |
| `rollbackComparison` | query | gap | `w1/m646` |
