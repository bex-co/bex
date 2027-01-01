# Render dashboard operations

Every GraphQL operation and every feature-flag gate in [Render's dashboard](https://dashboard.render.com/) bundle, with what bex does about each (w1/m645). The API pins see only Render's public contracts, and [render-changelog.md](render-changelog.md) sees only what Render announces. A feature Render ships in its dashboard alone, or keeps behind a per-workspace experiment flag, moves neither. The dashboard's JavaScript is public and readable without signing in, and every operation it can send is a literal in it, so this file gives each one an owner. The first pass found three features no other ledger had seen: the rollback comparison (`w1/m646`), the 2FA reminders (`w1/m647`) and avatars (`w1/m648`). It also found that Render's Postgres parameter overrides editor is a flagged experiment, which a brainstorm had nearly taken as a reason to reverse `w2/066`.

`scripts/render-dashboard-ops.sh` starts at the dashboard page's module script (`assets/index-*.js`) and follows every static import, dynamic import and preload reference, recursively. It lists each operation (`query`, `mutation` or `subscription` and its name) and each flag gate: a call, with a flag name, to a hook one of Render's two flag chunks exports ([Flag gates](#flag-gates)). The `render-dashboard-ops` job in [`render-schema-drift.yml`](../../.github/workflows/render-schema-drift.yml) runs it every Monday. It fails when an operation or flag has no row, when a row's operation or flag has left the bundle, when a fragment or enum bex mirrors has changed ([Fragments and enums bex mirrors](#fragments-and-enums-bex-mirrors)), or when a row breaks the rules below. It never writes this file: a person reads the new operation in the bundle and adds its row. `scripts/render-dashboard-ops.sh list` prints the inventory as JSON, with each operation's root fields, each fragment's selection, each enum's values and the chunk families that hold them. `scripts/render-dashboard-ops.test.sh` checks the script against a small synthetic bundle, and `scripts/render-dashboard-ops.ledgers.test.sh` this file's rows on every push that changes them. The same run checks every URL the bundle builds or routes against [dashboard-routes.md § Render's URL inventory](dashboard-routes.md#renders-url-inventory) (w3-routine/m704).

Chunk file names carry content hashes that change with each Render deploy (the entry was `index-BPMVVQol.js` on the morning of 2026-11-25 and `index-D5V4ZgbE.js` by evening), so rows name operations and flags, never chunk files.

Read 2026-12-07 (`w1/257`): 501 chunks, 726 operations (403 queries, 297 mutations, 26 subscriptions) and 34 flags: 7 feature flags and 27 frontend flags. Eight of those operations and the flag `sandbox_brokered_credentials` appeared after 2026-12-06. The credential page and its flag are owned by [w6/m865](../../.pm/w6/done/m865/README.md). [w1/276](../../.pm/w1/done/276.md) maps the eight operations. Five flag gates have left the bundle since the 2026-11-26 read, each for a feature Render now shows every workspace: `expose-auto-deploy-trigger` (the Auto-Deploy trigger selector is now Render's only control, and the Yes/No toggle's `updateServerAutoDeploy` and `updateCronJobAutoDeploy` left with it; ADR018 § Services & lifecycle: CI-gated dispatch, `w1/m181`); `project_default_views` (a project's Observability group now always lists its saved views alone and sends a bare pane URL to that type's first view; ADR018 § Deployment sources & IaC: Projects & environments, `w3-routine/m505`); `project_logs` (a project's Application Logs and Request Logs, which bex has; ADR018 § Deployment sources & IaC: Projects & environments, `w3-routine/m505`); `project_metrics` (the Service Metrics view, which bex built from Render's docs and which differs from Render's page: `w2/m852`–`w2/m854`, from `w1/275`, [project-observability.md](project-observability.md#service-metrics-once-the-gate-left-2026-12-07-w1257)); and `project_workflow_runs` (a project's Workflow Runs view and its New View type; Workflows are a non-goal, DO_NOT_DO: Workflows & tasks). `w1/148` read the frontend flags on 2026-11-26. On 2026-12-10 (entry `index-srwP8GAU.js`, `w22/067`) the frontend flag `signup_survey_oct_2026` left too. Every new user Render's server marks now gets the "Welcome to Render" overlay's marketing question, which bex does not ask, and the older page that asked where the project was migrating from and had the user name a first workspace is gone ([`userWithSignupSurvey`](#render-internal), [`/signup-survey`](dashboard-routes.md#renders-url-inventory)). The frontend flag `scoped_access_tokens` left by 2026-12-09 (`w6/255`, read again on `index-srwP8GAU.js`). Account settings → API Keys now creates, for every user, only a key for one workspace with chosen permissions (name, then workspace, then permissions), lists an older key as "Classic" ("full read/write access to all workspaces you belong to"), and shows "API keys now support scoped permissions!" to a user who has no scoped key. Every organization's Settings → Audit Logs shows Audit Log API Keys. Render's changelog had announced fine-grained keys as generally available on 2026-11-18, and bex already shows both to every workspace and organization (ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); `w9-routine/m496`; ADR115 D11, `w1/m657`), so nothing reopened. The frontend flag `repo_detection_ui` arrived in the same deploy ([Frontend flags](#frontend-flags)).

## Dispositions

Each row has one disposition, and its pointer says why:

- `matched`: bex has the capability the operation serves. The pointer is the ADR018 row, ADR or artifact that shows it. Render's dashboard and bex's often name the same operation differently; the ADR018 row has bex's names.
- `partial`: bex has part of it. The pointer names the board item that owns the rest, the ADR018 row that records the divergence, or the `DO_NOT_DO.md` line or `#AUTH-…` anchor that declines it.
- `gap`: bex lacks it. The pointer names the open or parked board item that owns it (`wN/mN` or `wN/NNN`); a gap with no owner is filed with `/pm add` before its row lands.
- `non-goal`: bex declines it. The pointer cites the [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) line or the [ADR018](../ADR018-render-parity.md) `—` row.
- `n/a`: there is nothing for bex to match: Render's own staff tools, support vendors, legal paperwork or growth experiments, or a feature Render retired whose code is still in the bundle but which no customer can start any more. The pointer gives the reason.
- `flagged`: the operation serves a feature behind a flag gate. The pointer names the flag from a table below.

Every push checks each `gap` and `partial` row against the board with `scripts/render-ledger-owners.py` ([`references.yml`](../../.github/workflows/references.yml)). A gap's owner must be open or parked. A partial needs such an owner, the `ADR018 § <section>: <row>` whose ◐ or ✖ cell records the divergence, or a `DO_NOT_DO.md` or `#AUTH-…` anchor. A change that closes a row's last owner fails, naming the row to re-judge.

A disposition is about the capability an operation serves, as in the changelog ledger. Many operations are one feature's reads and writes, so they share one pointer. The `resourceTypeBy…Id` queries serve no resource's page. Only Render's `/resource/<id>` redirector reads them, to learn what kind of resource an id is and open its page, so their rows point at that redirector and not at the resources' CRUD rows (w3-routine/m704). bex serves it since w3-routine/m705 without them: its ids carry their kind in the prefix, so `/resource/<id>` reads the prefix.

## Flag gates

Render gates dashboard features in two ways, and the job reads both. What each flag gates was read from the code that calls it.

- **Feature flags**, read through the `featureflags-*.js` chunk's hooks. A gate shows a feature only to the workspaces or users whose `featureFlags` hold the flag (or `owner-all`, `all`). Most are experiments: the hook records "Experiment Exposed" with `experiment_group` `treatment` or `control`. On 2026-11-26 an ordinary Render Pro workspace showed no overrides card on its Postgres Info page, and its Workspace Settings Early Access list ("Opt in to new features before General Availability (GA)") was empty, so no workspace can turn a flag on itself.
- **Frontend flags**, read through the `frontendFlag-*.js` chunk's hooks. The dashboard sends `allFrontendFlags(input)`, with the signed-in user's, workspace's and organization's ids and emails as `input`, and Render's server answers which flags are on. A flag the answer leaves out reads as off. A route can also name a flag in its loader, which sends the browser away when the flag is off. Render's server decides which workspaces have a frontend flag on, so the bundle cannot show whether a feature has reached every workspace. A frontend flag can also be a staged rollout of a feature Render has announced: Build Sources, announced on 2026-11-10, is still behind `artifact_reuse`. Before treating a frontend-flagged feature as GA or as unreleased, check render.com/docs and the changelog too. w1/m645's first read did not see this mechanism, so `w1/148` took the per-service Authentication setting for a GA feature. `w1/148` taught the parser the mechanism on 2026-11-26.

A flag row is always `flagged`. Its pointer names the board item or ADR018 row to reopen or compare when the gate goes: a flag that leaves the bundle means Render made the feature GA or dropped it, and the job's failure quotes the pointer. "Called from" lists the chunk families that call the flag. When they change, the job prints a notice and does not fail, because Rollup moves call sites between chunks from one deploy to the next and most of them sit in the entry chunk.

### Feature flags

| Flag | Called from | Disposition | Pointer |
| --- | --- | --- | --- |
| `experiment-post-deploy-upgrade` | `index` | flagged | A growth experiment: when a Hobby workspace's first deploy goes live, the celebration dialog offers a workspace upgrade. If it goes GA, compare bex's first-deploy screen (ADR018 § Identity, workspaces & account: Workspace lifecycle) |
| `experiment-zero-state` | `index` | flagged | A growth experiment on the new-service form. If it goes GA, compare bex's create pages (ADR018 § Services & lifecycle: Create service (web / private)) |
| `grandfather-owners-into-sharing` | `index`, `ServiceSharing` | flagged | Render's deprecated per-resource sharing ("Legacy — This sharing method is deprecated"), kept for grandfathered owners. bex shares through workspace members (ADR018 § Identity, workspaces & account: Workspace members & roles), so there is nothing to reopen |
| `okta-app-available` | `Settings` | flagged | An Okta tab beside Generic SAML in an organization's SSO setup. SSO is a non-goal (ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—)) |
| `postgres-parameter-overrides` | `index` | flagged | Reopen `w2/066` D2=A: the PostgreSQL Configuration Overrides card on a database's Info page, for Basic instances and higher (ADR018 § Managed Postgres: Postgres observability, `parameterOverrides` retired) |
| `share-postgres` | `index` | flagged | With `grandfather-owners-into-sharing`, a Sharing page on a database for grandfathered owners. Nothing to reopen (ADR018 § Identity, workspaces & account: Workspace members & roles) |
| `skip-check-suspendable-when-showing-payment-failed-banner` | `index` | flagged | Which workspaces see the payment-failed banner. If it goes GA, compare bex's banner (ADR018 § Billing & invoicing: Unpaid invoice, suspension and recovery) |

### Frontend flags

| Flag | Called from | Disposition | Pointer |
| --- | --- | --- | --- |
| `account_settings_modal` | `index` | flagged | Account settings as a dialog over the current page. With the flag, the avatar menu's Account settings item adds `?settings=account.profile` to the page's URL and opens Render's Account settings popup there (Profile: name, email and avatar; Appearance: Dashboard theme, Log explorer theme and High contrast; Delete account) in place of the `/u/<userId>/settings` page. render.com/docs and the changelog had nothing on it on 2026-12-22 (w22/113). bex's avatar menu opens its Account settings page. If it goes GA, compare ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `artifact_reuse` | `index`, `useArtifactReuseFeature` | flagged | Render's Build Sources: the sidebar entry, the list, detail and new pages (their route loaders send the browser away when the flag is off), the New menu item, and a service's link to its Build Source in its header, settings and deploy menu. Render's changelog announced Build Sources on 2026-11-10, so this flag is a staged rollout, not an unreleased feature. bex already shows Build Sources to every workspace (ADR018 § Services & lifecycle: Build Sources (shared build for several services), `w2/m254`), so there is nothing to reopen |
| `autoscaling_concurrent_requests_enabled` | `index` | flagged | A third autoscaling target on a web service's Scaling page, "Target Concurrent Requests" (1 to 1000, default 10), saved through `updateAutoscalingConfig`. With the flag off, the dashboard sends `concurrentRequestsEnabled: false`, and Render's public API has only CPU and memory criteria. bex scales on CPU and memory only. If it goes GA, add the target (ADR018 § Services & lifecycle: Autoscaling config (min/max + CPU/mem target)) |
| `autoscaling_reason` | `events-loaded-tracking`, `FailureReasonFragment` | flagged | A reason line on Autoscaling Started and Autoscaling Ended events, in the timeline and the event's detail panel: "CPU above target", "Memory above target", "Concurrent requests above target" or "All metrics below target". bex's `autoscaling_started` and `autoscaling_ended` carry only `fromInstances` and `toInstances`. If it goes GA, add the reason (ADR018 § Services & lifecycle: Service events / activity feed) |
| `cursor_origin` | `index`, `providers` | flagged | Cursor Origin as a Git provider: only with the flag do Render's Git provider lists (Account Settings' Git Deployment Credentials and its Add credential menu, and the new service's connect-repo panel, which also lists suspended installations from `cursorOriginInstallations`) offer Cursor Origin. Unlike `oauth_proxy`, the feature is documented: on 2026-11-26 render.com/docs/git-provider listed "Cursor Origin (beta)" beside GitHub, GitLab and Bitbucket, so the flag is a staged rollout of a beta, as `artifact_reuse` is. Its six `cursorOrigin*` operations therefore stay `gap` on `w1/149`, which is parked on the user's decision (build it, or sign it off beside GitLab and Bitbucket) and does not wait for the gate |
| `custom_domain_txt_verification` | `index` | flagged | Claiming a custom domain that another workspace already added. With the flag, adding such a domain (`DomainNameConflict`) asks "Claim this domain?" ("… is already added to another workspace. If you own this domain, you can claim it by adding a DNS TXT record that proves ownership."), creates a claim whose TXT record to add the Claim Custom Domain dialog shows (`createCustomDomainClaim`), lists the service's unverified claims beside its domains as Pending, Verifying, TXT Verification Failed, Expired or Verified (`customDomainClaims`), and verifies or deletes one (`verifyCustomDomainClaim`, `deleteCustomDomainClaim`). render.com/docs/custom-domains and the changelog had nothing on it on 2026-12-22 (w22/113). bex refuses such a domain as Render does with the flag off, `409 CUSTOM_DOMAIN_IN_USE` "this domain already exists on another site" (`lego/backend/internal/apps/domains.go`). If it goes GA, build the claim (ADR018 § Custom domains: Custom domains (list · add · get · delete)) |
| `dashboard_repaint` | `index` | flagged | Render's dashboard restyle: the Neue Montreal and Neue Montreal Mono typefaces, a `data-dashboard-repaint` attribute on the page that turns on some 460 `repaint:` style variants, and a second set of theme colour tokens. Since 2026-12-21 the dashboard reads the flag from the map of loaded frontend flags (`…get('dashboard_repaint')`), keeping the last answer in local storage until the flags load, so the gate stands (w22/113). If it goes GA, compare bex's typography and theme tokens (ADR018 § Identity, workspaces & account: Account Appearance: Dashboard Theme, Log Explorer Theme, High Contrast Mode) |
| `enable_starter_price` | `useStarterPriceExperiment` | flagged | A Starter price experiment. The dashboard only records which group saw it: on the new service form, on a Blueprint using plan `plan-srv-006` or `plan-srv-015`, and on a service's plan change page. Any difference is therefore in the `serverPlans` prices Render's server returns. If it goes GA, compare Render's new Starter price with bex's, which is Render's × 0.70 (ADR030 § 2; ADR018 § Services & lifecycle: Change instance plan / type) |
| `github_incident_deploy_banner` | `index` | flagged | A switch Render turns on during a GitHub incident: a dismissible global warning banner, "GitHub Outage" / "Deploys from GitHub repositories may be affected", with a "View status" link to githubstatus.com. While it is on, the dashboard re-reads its flags every minute. It is an incident notice, not a feature, so there is nothing to reopen (ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app)) |
| `instance_overview` | `LiveDuration` | flagged | An in-progress deploy's or build's Status names its current stage and step (Building, Predeploy or Deploying; Cloning repo, Downloading cache, Running build command, Uploading build …). This shows on the deploy, build and cron job deploy pages and on the service's in-progress deploy card, which poll `deployTraces`, `buildTraces` and `cronJobDeployTraces` every second. With the flag off, those queries never run. Reopen `w1/155`, which owns the steps and took them for ungated |
| `manual_card_address` | `AddUpdateCardModal` | flagged | Render's own address fields in place of Stripe's address element. The Add/Update Card modal asks for "Name on card", "Card information" and a "Billing address", then offers "Also use this address for sales tax and on my invoices" or a separate "Bill-to address" (`updateCard`'s `billToSameAsCard`). Before saving, it checks both addresses (`validateAddress`) and offers Render's suggested correction beside the address as entered. Edit Billing Info takes the same structured address. bex adds a card on Stripe's hosted Checkout and keeps the invoice address in Billing info. If it goes GA, compare ADR018 § Billing & invoicing: Billing page: plan, payment method, accrued charges, included usage, and Billing info on invoices: company name, address, VAT or tax ID |
| `more_postgres_metrics` | `DatabaseMetrics` | flagged | Render gates Table Scans, Transaction Exhaustion, Database Size, Replication Slot Lag and Replication Slot Retained WAL. The slot choices also require a lag series. bex provides the four charts backed by its metrics API and GraphQL in every workspace and shows the slot empty states. The documented metrics follow ADR008’s all-workspace rollout rule. Reopen `w7/m908` (the charts' milestone) for Table Scans when the bundle drops the flag or a public contract appears. [Chart contract](metrics-page.md#postgres-dashboard-metrics-charts-w7m908-2026-12-10) |
| `oauth_connections` | `OAuthConsentGate`, `UserSettings` | flagged | OAuth connections for AI clients. With the flag, the consent page offers Allow ("Access to your workspaces", "Permissions equal to your account") and Account settings gains Connections (`oauthConnections`, `revokeOAuthConnection`). Without it, the page says "OAuth connections aren't available for your account yet" and points to the manual MCP setup guide. bex already has the consent screen and Connected agents (`w4/m9`, `w4/m16`, [ADR025](../ADR025-connect-an-agent.md)), so there is nothing to reopen |
| `oauth_proxy` | `index` | flagged | The Authentication section ("Enforce authentication for requests to this service.") in a paid web service's Settings and in the new web service form. Visitors must sign in through an app the customer registers with their identity provider (Client ID, Client Secret), except on public routes, which bypass it (`UpdateServerAuthConfig`). render.com/docs and the changelog had nothing on it on 2026-11-26. When the gate goes, read Render's docs and file the build from `w1/148`'s findings, or sign a divergence off in ADR018 |
| `org_default_payment_method` | `index` | flagged | A Billing entry in an organization's sidebar, for Owners who can manage the org. It holds a "Default Payment Method" and a "Billing email" for "workspaces that use the organization's default payment method" (`orgDefaultPaymentMethodAvailability`, `updateOrgDefaultPaymentMethod`, `useOrgDefaultPaymentMethod`, `updateOrgDefaultBillingEmail`). bex bills each org workspace on its own payment method ([ADR115](../ADR115-organizations.md) D2). If it goes GA, reopen that choice against ADR018 § Billing & invoicing: Who sees and manages billing |
| `postgres_password_authentication` | `index` | flagged | A Password Authentication row on a database's Info page: SCRAM-SHA-256 or MD5, and on an MD5 database an "Upgrade to SCRAM-SHA-256" button whose dialog sends `updateDatabase(patch: {passwordEncryption: "scram-sha-256"})`. A read replica inherits the primary's setting, and a suspended database is resumed first. Render's public API has had `passwordEncryption` since 2026-12-10, and bex serves it on REST, GraphQL (`updateDatabasePasswordEncryption`) and MCP (`update_postgres`) since w2/106, but its Info page has no such row; render.com/docs and the changelog had nothing on the row on 2026-12-22 (w22/113). If it goes GA, add the row (ADR018 § Managed Postgres: Postgres CRUD + connection-info) |
| `pricing_fy2027` | `usePricingFY2027OptIn`, `useTierMetadata` | flagged | Render's FY2027 plans. With the flag, the plan picker and plan names move from per-seat Professional and Organization to Hobby, Pro ($25/month) and Scale ($499/month) with "No seat fees". Workspace Settings shows the "New plans with zero seat fees." opt-in (`enablePricingFY2027`), and audit logs move from Scale to Pro. bex already sells that lineup at ADR030 § 2's discount, so there is nothing to reopen. When the gate goes, check the plan cards against ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `repo_detection_ui` | `DeployContainer` | flagged | Resources detected in a service's repository, first read 2026-12-09 (`w6/255`). With the flag, a Git-backed service's deploy page shows a toast, "N additional resources detected in your repository", with Review and Dismiss. It lists the services and datastores Render's analysis of the repository proposes beside the service itself, each with its type icon, name and the file it was found in (`RecommendedServices`, kept current by `RecommendedServicesUpdated`). A recommendation carries its type, confidence tier, root directory, the environment keys the code reads, the provider it replaces ("Replaces …"), evidence lines (file, line, text) and a proposed name, build and start command, schedule and publish path. Review opens `/<type>/<id>/recommended-services/resources`, a full-page review in two steps. "Review detected resources" has Add and Undo on each card, a Paid badge, the proposed settings with a warning on a command the analysis is unsure of, an estimated monthly cost, and a Repository analysis dialog with the repository's Languages (`RepoLanguages`) and Sources. "Environment variables" then asks for each picked service's keys. Its Save & deploy only answers "Creating resources isn’t available yet." The page checks no flag itself, but the flagged toast is its only link. render.com/docs and the changelog have nothing on it (read 2026-12-10), and Render's own page creates nothing yet, so, as for `oauth_proxy`, bex builds nothing, and a Render link to the page opens the service's own page ([its URLs](dashboard-routes.md#renders-url-inventory)). bex's create page infers the one service being created from its repository ([runtime-inference.md](runtime-inference.md), `w2/m87`). When the gate goes, read Render's docs and file the build against ADR018 § Services & lifecycle: Create service (web / private) |
| `sandbox_brokered_credentials` | `index` | flagged | A sandbox group's Credentials page and its sidebar entry, first under Manage: "Credential Brokering" with Add rule (disabled at 25) in its header and its Rules, the rule dialog's steps with the Render API, ChatGPT, Google, Anthropic, GitHub and Custom presets and wildcard paths, toasts for a save, a restore and a delete, version history and "Restore version N?" (since the bundle of 2026-12-22, `w6/m1161`) (`sandboxCredentialAccess`, `sandboxCredentials`, `sandboxCredentialVersions`, `createSandboxCredential`, `updateSandboxCredential`, `deleteSandboxCredential`, `restoreSandboxCredential`). With the flag off, `/sandbox-group/<id>/credentials` redirects to the group. As for `sandbox_builds`, the feature is documented: Render's public OpenAPI serves `/v1/sandbox-groups/{id}/credentials` with its versions and restore, so the flag is a staged rollout. bex serves the same credentials on REST, GraphQL and MCP ([ADR122](../ADR122-sandbox-credential-brokering.md)) and shows every workspace the page, with no flag (`w6/m865`, [sandbox-groups.md § Credentials](sandbox-groups.md#credentials-bundle-read-2026-12-23-w6m1161)); see [the credential operations](#sandboxes) |
| `sandbox_shell` | `index` | flagged | The Shell tab in a sandbox's details drawer ("Start a new shell", "The shell disconnected.", "Shell access is limited"; `CreateSandboxShellSession`, `sandboxGroupShellPermission`). Render's bundle of 2026-12-24 (entry `index-D8BgFBVb.js`) still draws the tab only with the flag on, between Logs and Details, and never for an ended sandbox. Render's [changelog of 2026-12-23](https://render.com/changelog/ssh-access-larger-instances-and-new-sdk-tools-for-render-sandboxes) documents it anyway: "You can also open a web shell directly from the Render Dashboard." bex follows the changelog and draws the tab for every workspace, [w8-routine/m991](../../.pm/w8-routine/done/m991/README.md) ([ADR104 § SSH into a sandbox](../ADR104-sandbox-render-parity.md#ssh-into-a-sandbox-w8-routinem991)), walked on production on 2026-12-25. bex's drawer has Render's tab order (Events, Logs, Shell, Details, no Snapshots) since [w8-routine/503](../../.pm/w8-routine/done/503.md), and it closes a shell after `idleTimeoutSeconds` without input or output, as Render's does, since [w8-routine/504](../../.pm/w8-routine/done/504.md) |
| `sandboxes` | `index`, `useHasSandboxes` | flagged | Render's whole dashboard Sandboxes surface: "Sandbox Group" (Beta) in the New menu, the `/sandbox-group/new` page (`createSandboxGroup`), a group's Sandboxes, Snapshots and Settings pages, sandbox groups in global search, and the "Introducing Sandboxes" banner. render.com/docs/sandboxes-creating documents the dashboard's "+ New > Sandbox Group" in the Sandboxes public beta (read 2026-11-26), and creating a group lands on its Sandboxes list, so the flag is a staged rollout. bex shows sandbox groups to every workspace (ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅)); and, with no flag, a group's Sandboxes (its index), Snapshots, Images and Settings pages ([sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard), w1/m658) |
| `shared_filesystems` | `index` | flagged | Shared filesystems, labeled Alpha: a "Shared Filesystem" entry in the New menu of a workspace with Sandboxes, its `/shared-filesystem/new` page, and a sandbox group's "Give your sandboxes a shared filesystem" banner and starter code. The dashboard creates nothing ("Render Dashboard support for shared filesystems is limited during the alpha"): it shows CLI and SDK commands. render.com/docs/shared-filesystems read "private alpha" on 2026-12-07 and the changelog had no entry, so nothing is built. bex serves the API calls since w6/m888, the delete and read-only mounts since w8-routine/m986 (2026-12-22); Render's dashboard offered no delete when it was read (2026-12-07); no Render account was available to read it again on 2026-12-22. On 2026-12-26 (w6/m888/t010) the bundle still gates all of it on `shared_filesystems`, so a workspace sees it only with the flag, and bex's dashboard adds none: its GraphQL and MCP take and answer no shared filesystems either, as Render's MCP server has no sandbox tool. When the gate goes, reopen ADR018 § Render operation omissions: Render shared filesystems ([ADR104 § Out of scope](../ADR104-sandbox-render-parity.md#out-of-scope)) |
| `shell_local_echo` | `ServiceShellStarter` | flagged | On a service's Shell page, the terminal draws each typed character at the cursor before the instance echoes it back. Lines that look like a password, passphrase, secret, token or PIN prompt are skipped. bex's Shell waits for the instance's echo. If it goes GA, compare (ADR018 § Services & lifecycle: SSH into a running instance (the dashboard Shell)) |
| `workflows_execution_viewer_redesign` | `index` | flagged | A redesign of a workflow run's viewer (a "Name" header and timeline axis over the run tree's "Run progress" column, plus a progress track), and the watcher that follows a new workflow through its first deploy ("New workflows found", "Your workflow is live", "View first run"). Nothing to reopen while Workflows stay a non-goal (DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—)) |
| `workflows_flows` | `index` | flagged | Flows in Render Workflows (`startFlow`, `workflowFlow`, `workflowFlowRun`, `workflowFlowRunSteps`, `cancelFlowRun`): a workflow's Definitions page in place of Tasks, "Flow runs", the run inspector's Overview and Details tabs, and "Open flow" in search. Nothing to reopen while Workflows stay a non-goal (DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—)) |
| `workflows_ga_onboarding` | `NewServiceSourceCode` | flagged | The new-workflow page's GA guide ("Pick a use case", TypeScript or Python, "Run the init command", "Commit and push your workflow code to Git", "Deploy your workflow", "Deploy a Workflow with the render-workflows skill"). With the flag off, the page shows the older two-step "Configure repo" / "Configure service" guide. Nothing to reopen while Workflows stay a non-goal (DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—)) |
| `workflows_sleep` | `index` | flagged | Sleep steps in flow runs: a "Sleep" row with its duration, a sleep segment on the run progress bar, sleeping runs in the runs list's filters, and the run error banner with "Open in logs". Nothing to reopen while Workflows stay a non-goal (DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—)) |

## Fragments and enums bex mirrors

Read 2026-12-25 (`w8-routine/m995`): entry `index-D8BgFBVb.js`, 517 chunks, 156 named fragments and 165 string enums with 146 distinct value sets. The job passed with the rows below.

bex copies some of Render's GraphQL shapes field by field and value by value. A field or value Render adds to one of them reaches bex's users as a blank label or a missing card, while the operation that carries it keeps its name and its row. Between 2026-11-26 and 2026-12-24 `sandboxLifecycleEventFields` gained `source` and `trigger` took new values, `sandboxEvents` kept its name, and bex answered the old shape for about a month ([w8-routine/495](../../.pm/w8-routine/done/495.md)). So the job also compares the shapes listed here:

- **A Fragment row** holds a named fragment's selection on one line, as `scripts/render-dashboard-ops.sh list` prints it. The job reads the row and the bundle's fragment as field paths (`user.avatarDownload.url`, a spread as `...name`) and fails when the fragment gains or loses one, or leaves the bundle. Field order, whitespace, aliases and arguments are no change.
- **An Enum row** holds the values of an enum that a listed fragment's field reads, keyed `<fragment>.<field>`. Minification drops an enum's type name, so the job finds it by its values: the row holds only when some enum in the bundle has exactly its values. When none does, the failure names the enum that shares the most values as a hint, never as a match. The 2026-11-26 `trigger` enum shares four values with today's `source` enum and two with today's `trigger` enum.
- Each failure quotes the row's line, what was gained and lost, and its pointer: the bex item that mirrors the shape, to reopen.

The job never compares a fragment or an enum this file does not list, so Render adding, changing or dropping one that bex does not mirror fails nothing. A row has no disposition, because bex mirrors every shape listed here. When an item starts mirroring a shape, it adds the fragment's row with the selection `list` prints, a row for each enum it copies, and a pointer to itself.

### Fragments

| Fragment | Selection | Pointer |
| --- | --- | --- |
| `allSandboxEvents` | `{ ...sandboxEventFields ...sandboxLifecycleEventFields ...sandboxExecutionEventFields ...sandboxSnapshotEventFields }` | [w1/m658](../../.pm/w1/done/m658/README.md): bex-api's `sandboxEvents` answers these four kinds of event, and the drawer's Events tab draws each ([sandbox-groups.md § Render's group pages](sandbox-groups.md#renders-group-pages-bundle-read-2026-11-26-w1m658)) |
| `sandboxEventFields` | `{ id timestamp outcome label __typename }` | [w1/m658](../../.pm/w1/done/m658/README.md): every event's id, time, outcome badge and label |
| `sandboxExecutionEventFields` | `{ summary executionId executionType operation fullCommand exitCode startedAt completedAt }` | [w1/m658](../../.pm/w1/done/m658/README.md): a command's card; its View in logs since [w1/m757](../../.pm/w1/done/m757/README.md) |
| `sandboxLifecycleEventFields` | `{ lifecycleType trigger source user { id email avatarDownload { url } } }` | [w8-routine/m992](../../.pm/w8-routine/done/m992/README.md): `trigger`, `source` and the By row ([sandbox-groups.md § Lifecycle events: trigger and source](sandbox-groups.md#lifecycle-events-trigger-and-source-bundle-read-2026-12-24-w8-routinem992)); the drawer's fold reads `lifecycleType` since `w8-routine/m994` |
| `sandboxSnapshotEventFields` | `{ snapshot { id kind status failureCode requestedAt capturedAt sizeBytes } }` | [w1/m658](../../.pm/w1/done/m658/README.md): a snapshot's card (View snapshot) |

### Enums

| Enum | Values | Pointer |
| --- | --- | --- |
| `sandboxEventFields.outcome` | `ERROR IN_PROGRESS SUCCESS` | [w1/m658](../../.pm/w1/done/m658/README.md): `Outcome*` in `lego/backend/internal/sandbox/events.go` and the drawer's badges; the fold reads them since `w8-routine/m994` |
| `sandboxLifecycleEventFields.lifecycleType` | `CREATED ERRORED READY RESUMING SUSPENDED SUSPENDING TERMINATED` | [w1/m658](../../.pm/w1/done/m658/README.md): `Lifecycle*` in `lego/backend/internal/sandbox/events.go`; the drawer's fold (`w8-routine/m994`) |
| `sandboxLifecycleEventFields.source` | `API CLI DASHBOARD SDK SSH` | [w8-routine/m992](../../.pm/w8-routine/done/m992/README.md): `Source*` in `lego/backend/internal/sandbox/events.go` and the drawer's labels; `SSH` since [w8-routine/505](../../.pm/w8-routine/done/505.md) |
| `sandboxLifecycleEventFields.trigger` | `CONNECTION GROUP_SUSPENDED IDLE_TIMEOUT MANUAL SYSTEM WORKSPACE_SUSPENDED` | [w8-routine/m992](../../.pm/w8-routine/done/m992/README.md): `Trigger*` in `lego/backend/internal/sandbox/events.go`, the drawer's labels and the suspend line ([sandbox-groups.md § Lifecycle events: trigger and source](sandbox-groups.md#lifecycle-events-trigger-and-source-bundle-read-2026-12-24-w8-routinem992)) |

## Operations

Grouped by product area, then sorted by name.

### Services

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `addDisk` | mutation | matched | ADR018 § Other datastores & storage: Persistent disks |
| `allEnvs` | query | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |
| `allResourcesForOwner` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `batchedStatuses` | query | matched | ADR018 § Services & lifecycle: Get service (status badge and live state); replaces `globalSearchStatuses` by micro-batching `status(id)` for visible rows in global search and resource lists |
| `createServer` | mutation | matched | ADR018 § Services & lifecycle: Create service (web / private); Background worker; Static site |
| `deleteDisk` | mutation | matched | ADR018 § Other datastores & storage: Persistent disks |
| `deleteServer` | mutation | matched | ADR018 § Gap backlog: Delete service (done on every surface, `w2/m4`, `w5/m14`) |
| `DiskSnapshotRestores` | query | matched | ADR018 § Other datastores & storage: Persistent disks |
| `diskSnapshots` | query | matched | ADR018 § Other datastores & storage: Persistent disks |
| `glob` | query | matched | ADR018 § Services & lifecycle: Build Filters (path-scoped auto-deploy); bex validates each pattern on save (`normalizeBuildFilter`) |
| `headersForService` | query | matched | ADR018 § Deployment sources & IaC: Header rules · redirects / rewrites |
| `isDeployableImage` | query | matched | ADR018 § Services & lifecycle: Create service (the image check before create, `w1/m673`) |
| `isServiceNameAvailable` | query | matched | ADR018 § Services & lifecycle: Create service (name availability); service display-name validation (`w8-routine/034`) |
| `jobs` | query | matched | ADR018 § Services & lifecycle: One-off jobs (run a command); the One-Off Jobs page, [one-off-jobs-page.md](one-off-jobs-page.md) (w6/m999, walked on production 2026-12-12) |
| `minimalResourcesForOwner` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `minimalServer` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `minimalServerMetadata` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `minimalServerSideNav` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `ownerLimits` | query | matched | ADR018 § Identity, workspaces & account: Workspace resource-cap visibility |
| `performMaintenance` | mutation | non-goal | ADR018 § Platform events & integrations: Maintenance runs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `performServerMaintenance` | mutation | non-goal | ADR018 § Platform events & integrations: Maintenance runs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `purgeServerCache` | mutation | matched | ADR018 § Services & lifecycle: Edge caching (`serviceDetails.cache.profile`); Cache purge |
| `queryServerNameUrl` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `queryServerRepoCommit` | query | matched | ADR018 § Deploys: Trigger a deploy (commit picker, w2/m861): GraphQL `Service.repoCommit(ref)` |
| `queryServerRepoCommits` | query | matched | ADR018 § Deploys: Trigger a deploy (commit picker, w2/m861): GraphQL `Service.repoCommits(branch, num)` |
| `RecommendedServices` | query | flagged | `repo_detection_ui`: the services and datastores Render proposes from a service's repository (`gitRepo.recommendedServices`), read by the deploy page's toast and the review page; Render's page creates none of them yet |
| `RecommendedServicesUpdated` | subscription | flagged | `repo_detection_ui`: a service's new recommendations, pushed to the deploy page's toast (`recommendedServicesUpdated(serviceId)`) |
| `redirectRules` | query | matched | ADR018 § Deployment sources & IaC: Header rules · redirects / rewrites |
| `regenerateDeployKey` | mutation | matched | ADR018 § Deploys: Secret deploy hook (`regenerateDeployHook`) |
| `RepoLanguages` | query | flagged | `repo_detection_ui`: the repository's languages (`gitRepo.languages`) in the review page's Repository analysis dialog |
| `rescheduleMaintenance` | mutation | non-goal | ADR018 § Platform events & integrations: Maintenance runs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `resourceTypeByServiceId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `restartServer` | mutation | matched | ADR018 § Services & lifecycle: Restart |
| `restoreDiskSnapshot` | mutation | matched | ADR018 § Other datastores & storage: Persistent disks |
| `resumeService` | mutation | matched | ADR018 § Services & lifecycle: Suspend / Resume |
| `rootDirSuggestion` | query | matched | [runtime-inference.md](runtime-inference.md) (`w2/m87`): repo selection and Root Directory suggest the runtime and commands |
| `saveHeaders` | mutation | matched | ADR018 § Deployment sources & IaC: Header rules · redirects / rewrites |
| `saveRedirectRules` | mutation | matched | ADR018 § Deployment sources & IaC: Header rules · redirects / rewrites |
| `server` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `serverCacheEvents` | query | matched | ADR018 § Services & lifecycle: Edge caching (`serviceDetails.cache.profile`); Cache purge |
| `serverCacheProfileQuery` | query | matched | ADR018 § Services & lifecycle: Edge caching (`serviceDetails.cache.profile`); Cache purge |
| `ServerDeployEndedEvents` | query | matched | ADR018 § Services & lifecycle: Service events / activity feed |
| `serverInstances` | query | matched | ADR018 § Services & lifecycle: List live service instances; its `status` and `deployID` are GraphQL `serviceInstances`' `status` and `deployId`, which the deploy page's Scaling fact counts ([deploy-detail-page.md § Scaling](deploy-detail-page.md#scaling), `w1/m661`) |
| `serverIpAllowList` | query | matched | ADR018 § Custom domains: Inbound IP allowlist (`ipAllowList`) for web services + static sites |
| `serverOwnerLimits` | query | matched | ADR018 § Identity, workspaces & account: Workspace resource-cap visibility |
| `serverPlans` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `serviceDeployStartedEvent` | subscription | matched | ADR018 § Services & lifecycle: Service events / activity feed |
| `serviceEvents` | query | matched | ADR018 § Services & lifecycle: Service events / activity feed. See [Deploy trigger in Events](../ADR018/deploys.md) for property, commit, rollback target and attribution fields. |
| `serviceEventsSubscription` | subscription | matched | ADR018 § Services & lifecycle: Service events / activity feed |
| `serviceIdsForOwner` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `serviceInstancesUpdated` | subscription | matched | ADR018 § Services & lifecycle: List live service instances |
| `servicesForBillingUpdatePlan` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `servicesForCardRemoval` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `servicesForOwner` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `servicesForOwnerOverrides` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `servicesForOwnerOverview` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `servicesLiteForOwner` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `servicesNamesTypesForOwner` | query | matched | ADR018 § Services & lifecycle: Get service; List services |
| `serviceSuspension` | subscription | matched | ADR018 § Services & lifecycle: Get service; List services |
| `serviceTimelineEvents` | query | matched | ADR018 § Services & lifecycle: Service events / activity feed |
| `serviceUpdated` | subscription | matched | ADR018 § Services & lifecycle: Get service; List services |
| `serviceWithShellURL` | query | matched | ADR018 § Services & lifecycle: SSH into a running instance (the dashboard Shell, [shell-page.md](shell-page.md)) |
| `startShell` | mutation | matched | ADR018 § Services & lifecycle: SSH into a running instance (the dashboard Shell, [shell-page.md](shell-page.md)) |
| `statusQuery` | query | matched | ADR018 § Services & lifecycle: Get service (status badge and live state) |
| `statusStateQuery` | query | matched | ADR018 § Services & lifecycle: Get service (status badge and live state) |
| `statusSubscription` | subscription | matched | ADR018 § Services & lifecycle: Get service (status badge and live state) |
| `suspendService` | mutation | matched | ADR018 § Services & lifecycle: Suspend / Resume |
| `updateAutoscalingConfig` | mutation | matched | ADR018 § Services & lifecycle: Autoscaling config (min/max + CPU/mem target) |
| `updateBuildFilter` | mutation | matched | ADR018 § Services & lifecycle: Build Filters (path-scoped auto-deploy); bex validates each pattern on save (`normalizeBuildFilter`) |
| `updateDisk` | mutation | matched | ADR018 § Other datastores & storage: Persistent disks |
| `updateServer` | mutation | matched | ADR018 § Services & lifecycle: Get service; service display-name validation (`w8-routine/034`) |
| `UpdateServerAuthConfig` | mutation | flagged | `oauth_proxy`: Render's per-service Authentication setting, behind a frontend flag and undocumented; when the gate goes, file the build from `w1/148`'s findings |
| `updateServerAutoDeployTrigger` | mutation | matched | ADR018 § Deployment sources & IaC: Git connections (Auto-Deploy toggle); ADR018 § Services & lifecycle: CI-gated dispatch (`w1/m181`) |
| `updateServerBaseDir` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |
| `updateServerBranch` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |
| `updateServerBuildCommand` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |
| `updateServerCacheProfile` | mutation | matched | ADR018 § Services & lifecycle: Edge caching (`serviceDetails.cache.profile`); Cache purge |
| `updateServerDockerCommand` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |
| `updateServerDockerfilePath` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |
| `updateServerHealthCheckPath` | mutation | matched | ADR018 § Services & lifecycle: Health checks (path → readiness gating) |
| `updateServerInstanceCount` | mutation | matched | ADR018 § Services & lifecycle: Manual scale (instance count) |
| `updateServerIpAllowList` | mutation | matched | ADR018 § Custom domains: Inbound IP allowlist (`ipAllowList`) for web services + static sites |
| `updateServerName` | mutation | matched | ADR018 § Services & lifecycle: Get service; service display-name validation (`w8-routine/034`) |
| `updateServerPlan` | mutation | matched | ADR018 § Services & lifecycle: Change instance plan / type |
| `updateServerStartCommand` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory (start command) |
| `updateServerStaticPublishPath` | mutation | matched | ADR018 § Services & lifecycle: Runtime, build strategy + Root Directory |

### Deploys and builds

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `build` | query | matched | ADR018 § Deployment sources & IaC: Build Sources and builds ([ADR097](../ADR097-build-sources.md)); ADR018 § Deploys: List / get deploy objects |
| `buildPlans` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails (pipeline minutes); ADR018 § Identity, workspaces & account: pipeline spend limit (`pipelineSettings`, `setPipelineSpendLimit`) |
| `buildPlansWithFreeMinutes` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails (pipeline minutes); ADR018 § Identity, workspaces & account: pipeline spend limit (`pipelineSettings`, `setPipelineSpendLimit`) |
| `buildTraces` | query | flagged | `instance_overview`: a deploy's step timeline (clone, cache, build, upload, pre-deploy, deploy) runs only behind the flag, undocumented on render.com; reopen the parked `w1/155` when the gate goes |
| `cancelDeploy` | mutation | matched | ADR018 § Deploys: Cancel deploy |
| `cronJobDeployTraces` | query | flagged | `instance_overview`: a deploy's step timeline (clone, cache, build, upload, pre-deploy, deploy) runs only behind the flag, undocumented on render.com; reopen the parked `w1/155` when the gate goes |
| `deploy` | query | matched | ADR018 § Deploys: List / get deploy objects |
| `deployCreated` | subscription | matched | ADR018 § Deploys: List / get deploy objects |
| `deployCreatedMinimal` | subscription | matched | ADR018 § Deploys: List / get deploy objects |
| `deploys` | query | matched | ADR018 § Deploys: List / get deploy objects |
| `deployServer` | mutation | matched | ADR018 § Deploys: Trigger a deploy |
| `deploysMinimal` | query | matched | ADR018 § Deploys: List / get deploy objects |
| `deployTraces` | query | flagged | `instance_overview`: a deploy's step timeline (clone, cache, build, upload, pre-deploy, deploy) runs only behind the flag, undocumented on render.com; reopen the parked `w1/155` when the gate goes |
| `deployUpdated` | subscription | matched | ADR018 § Deploys: List / get deploy objects |
| `deployUpdatedMinimal` | subscription | matched | ADR018 § Deploys: List / get deploy objects |
| `deployWithTrigger` | query | matched | ADR018 § Deploys: List / get deploy objects |
| `deployWithTriggerUpdated` | subscription | matched | ADR018 § Deploys: List / get deploy objects |
| `maxBuildSpendCents` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails (pipeline minutes); ADR018 § Identity, workspaces & account: pipeline spend limit (`pipelineSettings`, `setPipelineSpendLimit`) |
| `minimalPreviewServers` | query | non-goal | DO_NOT_DO: PR preview environments |
| `previewServerCreatedOrDeleted` | subscription | non-goal | DO_NOT_DO: PR preview environments |
| `previewServers` | query | non-goal | DO_NOT_DO: PR preview environments |
| `rollbackComparison` | query | matched | ADR018 § Deploys: Rollback (the Confirm Rollback page, w1/m646, and a static site's comparison, w1/m660) |
| `rollbackToDeploy` | mutation | matched | ADR018 § Deploys: Rollback |
| `serverCapableOfPreviews` | query | non-goal | DO_NOT_DO: PR preview environments |
| `ServerHeaderDeploys` | query | matched | ADR018 § Deploys: List / get deploy objects |
| `teamWithDefaultBuildPlan` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails (pipeline minutes); ADR018 § Identity, workspaces & account: pipeline spend limit (`pipelineSettings`, `setPipelineSpendLimit`) |
| `updateDeployHandling` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace Overlapping Deploy Policy (Wait · Override) |
| `updateLogStreamPreviewSetting` | mutation | non-goal | DO_NOT_DO: PR preview environments |
| `updateOwnerMaxBuildSpendCents` | mutation | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails (pipeline minutes); ADR018 § Identity, workspaces & account: pipeline spend limit (`pipelineSettings`, `setPipelineSpendLimit`) |
| `updateUserNotifyOnPrUpdate` | mutation | non-goal | DO_NOT_DO: PR preview environments |
| `usageOwnerPipelineMinutes` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails (pipeline minutes); ADR018 § Identity, workspaces & account: pipeline spend limit (`pipelineSettings`, `setPipelineSpendLimit`) |

### Cron jobs

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `buildCronJob` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `buildForCronJobWithTrigger` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `buildsForCronJob` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `buildsForCronJobMinimal` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `cancelCronJobRun` | mutation | matched | ADR018 § Services & lifecycle: Cron job (run history); [cron-runs.md](cron-runs.md) |
| `createCronJob` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `cronJob` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `CronJobDeployDetails` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `CronJobDeploys` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `cronJobHeader` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `CronJobHeaderLiveDeploy` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `cronJobPlans` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `cronJobRuns` | query | matched | ADR018 § Services & lifecycle: Cron job (run history); [cron-runs.md](cron-runs.md) |
| `deleteCronJob` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `minimalCronJob` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `minimalCronJobSideNav` | query | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `runCronJob` | mutation | matched | ADR018 § Services & lifecycle: Cron job (run history); [cron-runs.md](cron-runs.md) |
| `updateCronJob` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobAutoDeployTrigger` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobBaseDir` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobBranch` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobBuildCommand` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobCommand` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobDockerCommand` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobDockerfilePath` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobName` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobPlan` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |
| `updateCronJobSchedule` | mutation | matched | ADR018 § Services & lifecycle: Cron job (schedule + command + run history); [cron-dashboard.md](cron-dashboard.md) |

### Build Sources

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `addEnvGroupToArtifactSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactBuildEnvVarValues` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactDeploys` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services), `w2/091`: GraphQL `build(…).deploys` and a build's Linked Services section; [ADR097](../ADR097-build-sources.md) Scoped keys need Services and Deploys read grants for the linked rows (w7/m875). |
| `artifactDetails` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSource` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceDeployableBuilds` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceEnvFileKeys` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceEnvFiles` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceEnvVarKeys` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceEnvVars` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceEventLink` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `ArtifactSourceName` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourcePreview` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourcePreviewLiveDeploy` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourceRepoCommit` | query | matched | [ADR097 § Build a specific commit](../ADR097-build-sources.md#build-a-specific-commit-2026-12-08-w2m862) (`w2/m862`): GraphQL `BuildSource.repoCommit(ref)`, the picker's lookup of a SHA, commit URL or ref the list does not hold |
| `artifactSourceRepoCommits` | query | matched | [ADR097 § Build a specific commit](../ADR097-build-sources.md#build-a-specific-commit-2026-12-08-w2m862) (`w2/m862`): GraphQL `BuildSource.repoCommits(branch, num)`, the picker's 10 latest commits and a build's Commits (25, with each commit's time) |
| `artifactSourceServices` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourcesForOwner` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `artifactSourcesForOwnerSearch` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md): Render's global search lists the workspace's Build Sources by name and project (bundle read 2026-12-12); bex's global search dialog lists them from `useBuildSourcesList` (`dashboard/src/common/components/dashboard-layout/use-search-resources.tsx`) |
| `artifactSourcesNamesForOwner` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `resourceTypeByArtifactSourceId` | query | matched | Render's `/resource/<id>` redirector reads the `bds-` prefix and opens the Build Source; bex's `resourceRedirectTarget` reads it through `BuildSource` and opens `/build-sources/<id>` with the sub-path, drawing "Build source not found" or Access denied (w6/282) |
| `BuildAndDeployLinkedServices` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md): a failed build's deploy page offers "Rebuild and deploy" over the Build Source's linked services ([deploy-detail-page.md § Notices](deploy-detail-page.md#notices), `w3-routine/177`), and the Build Source's Manual Build the same step after Build a specific commit and Clear build cache & build ([ADR097 § Build a specific commit](../ADR097-build-sources.md#build-a-specific-commit-2026-12-08-w2m862), `w2/m862`) |
| `buildArtifactSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md): Manual Build → Build latest commit (`w2/m862`) |
| `createArtifactSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `deleteArtifactSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `LinkableServices` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md): `LinkableServices` (`dashboard/src/features/build-sources/api/build-sources.graphql`) + `LinkServicesModal` (`w36/m838`) provide Render's searchable multi-select table (`Service`, `Environment`, `Auto-deploy`), per-reason eligibility classification (omitting PR previews as a signed-off non-goal), Protected Environment warning banner, 150-linked-services cap, and auto-deploy-on-link preview |
| `LinkedServices` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md): a failed build's deploy page offers "Rebuild and deploy" over the Build Source's linked services ([deploy-detail-page.md § Notices](deploy-detail-page.md#notices), `w3-routine/177`), and the Build Source's Manual Build the same step after Build a specific commit and Clear build cache & build ([ADR097 § Build a specific commit](../ADR097-build-sources.md#build-a-specific-commit-2026-12-08-w2m862), `w2/m862`) |
| `LinkServicesToBuildSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md): Render's Link services modal now sends this one mutation (`linkServicesToArtifactSource(artifactSourceId, serviceIds)`, answering each service's `status`, `deploySkippedReason` and `error`), where it sent one `LinkServerToBuildSource` or `LinkCronJobToBuildSource` per service until the bundle read of 2026-12-12. bex's `LinkServicesModal` has sent one `linkServicesToBuildSource` for the whole selection since `w2/m914`, so the two now agree on the call; the outcome is Render's: each service links on its own, the auto-deploy ones share one build, and the 150-linked-services cap holds |
| `newServiceArtifactSource` | query | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `removeEnvGroupFromArtifactSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceBaseDir` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceBranch` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceBuildCommand` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceBuildFilter` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceDockerfilePath` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceDockerRootDir` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceEnvVars` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceExternalImage` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceGitSource` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceName` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceRegistryCredential` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |
| `updateArtifactSourceRootDir` | mutation | matched | ADR018 § Services & lifecycle: Build Sources (shared build for several services); [ADR097](../ADR097-build-sources.md) |

### Environment variables, secret files and environment groups

Render's External URL warning in the same editor ("This variable references an External URL", with Use Internal URL and Review fix) sends no GraphQL operation, so no row carries it. bex has it since [w1/m699](../../.pm/w1/done/m699/README.md): [service-environment-page.md § External URL warning](service-environment-page.md#external-url-warning-read-2026-12-03-w1m699).

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `addEnvGroupToService` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `createEnvGroup` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `deleteEnvGroup` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroup` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupFileKeys` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupFiles` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupNameExists` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupOptionsForOwner` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink): the create form's Linked Environment Groups pickers, the workspace's groups first and then the chosen environment's ([new-service-wizard.md](new-service-wizard.md) § The Advanced section, `w4/731`; `dashboard/src/features/services/components/create-env-group-fields.tsx`) |
| `envGroupsForOwner` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupsForOwnerSearch` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupsForService` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupVarKeys` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `envGroupVars` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `minimalEnvGroup` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `minimalEnvGroupsForOwner` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `removeEnvGroupFromService` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `resourceTypeByEnvGroupId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `serviceEnvFileKeys` | query | matched | ADR018 § Environment & config: Secret files (mounted at `/etc/secrets`) |
| `serviceEnvFiles` | query | matched | ADR018 § Environment & config: Secret files (mounted at `/etc/secrets`) |
| `serviceEnvVarKeys` | query | matched | ADR018 § Environment & config: Env vars (list · get · replace · set · delete) |
| `serviceEnvVars` | query | matched | ADR018 § Environment & config: Env vars (list · get · replace · set · delete) |
| `servicesForEnvGroup` | query | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `servicesForOwnerToLinkSearch` | query | matched | `w4/m1190` (the Datastore URL item in a service's Add variable menu, behind no flag: it adds a Postgres or Key Value URL as `DATABASE_URL` or `REDIS_URL`, internal in the same region and external otherwise. The user lifted DO_NOT_DO's Link-database line on 2026-12-14, from `w1/154`. Built 2026-12-14 from bex's `databases`, `keyValues`, `projects` and `workspaceEnvironments` lists, grouped by data center (ADR018 § Environment & config: Env vars: Add variable › Datastore URL); walked on production at pin `0d34442c686a` on 2026-12-21) |
| `updateEnvGroup` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `updateEnvGroupName` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `updateEnvGroupVars` | mutation | matched | ADR018 § Environment & config: Environment groups (+ link / unlink) |
| `updateServiceEnvVars` | mutation | matched | ADR018 § Environment & config: Env vars (list · get · replace · set · delete) |

### Custom domains and networking

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `arnPrincipal` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `certificate` | query | matched | ADR018 § Custom domains: Certificates from Let's Encrypt and Google Trust Services |
| `createCustomDomainClaimMutation` | mutation | flagged | `custom_domain_txt_verification`: Render's claim of a domain already added to another workspace, by a DNS TXT record; bex refuses such a domain as Render does with the flag off |
| `createCustomDomainsMutation` | mutation | matched | ADR018 § Custom domains: Custom domains (list · add · get · delete) |
| `createDedicatedStaticIP` | mutation | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `createPrivateLink` | mutation | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `customDomainClaims` | query | flagged | `custom_domain_txt_verification`: Render's claim of a domain already added to another workspace, by a DNS TXT record; bex refuses such a domain as Render does with the flag off |
| `customDomainCountsByService` | query | matched | ADR018 § Custom domains: Custom Domains section: plan allowance, Additional Charges and add eligibility (w4/m967) |
| `customDomainCreateEligibility` | query | matched | ADR018 § Custom domains: Custom Domains section: plan allowance, Additional Charges and add eligibility (w4/m967) |
| `customDomains` | query | matched | ADR018 § Custom domains: Custom domains (list · add · get · delete) |
| `customDomainsForOwner` | query | matched | ADR018 § Custom domains: Custom domains (list · add · get · delete) |
| `dedicatedStaticIP` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `dedicatedStaticIPCreateEligibility` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `dedicatedStaticIPsForEnvironment` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `dedicatedStaticIPsForOwner` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `deleteCustomDomainClaimMutation` | mutation | flagged | `custom_domain_txt_verification`: Render's claim of a domain already added to another workspace, by a DNS TXT record; bex refuses such a domain as Render does with the flag off |
| `deleteCustomDomainMutation` | mutation | matched | ADR018 § Custom domains: Custom domains (list · add · get · delete) |
| `deleteDedicatedStaticIP` | mutation | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `deletePrivateLink` | mutation | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `minimalDedicatedStaticIP` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `minimalDedicatedStaticIPsForOwner` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `minimalPrivateLink` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `minimalPrivateLinks` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `privateLink` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `privateLinks` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `privateLinkSelfServeMax` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `privateLinkStatus` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `refreshCustomDomainStatusMutation` | mutation | matched | ADR018 § Custom domains: Verify / DNS instructions |
| `regionFromEndpointServiceName` | query | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `serviceDedicatedStaticIPAssignmentsForOwner` | query | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `updateDedicatedStaticIP` | mutation | non-goal | ADR018 § Platform events & integrations: Dedicated outbound IPs (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `updatePrivateLink` | mutation | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `verifyCustomDomainClaimMutation` | mutation | flagged | `custom_domain_txt_verification`: Render's claim of a domain already added to another workspace, by a DNS TXT record; bex refuses such a domain as Render does with the flag off |

### Managed Postgres

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `acknowledgeDatabaseUpgrade` | mutation | matched | ADR018 § Managed Postgres: Postgres major-version upgrade; GraphQL `acknowledgeDatabaseUpgrade(id, runId)` and `Database.lastUpgradeRun` (w3-routine/m676); [postgres-version-upgrade.md](postgres-version-upgrade.md#the-guided-page) |
| `createDatabase` | mutation | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `createDatabaseBackup` | mutation | matched | ADR018 § Managed Postgres: Backups · PITR / recovery; [postgres-exports.md](postgres-exports.md) |
| `createDatabaseCredential` | mutation | matched | ADR018 § Managed Postgres: Access control (IP allowlist) · users · pooler |
| `createDatabaseReplica` | mutation | matched | ADR018 § Managed Postgres: HA · failover · read replicas |
| `createDatabaseV2` | mutation | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `database` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `databaseBackupsQuery` | query | matched | ADR018 § Managed Postgres: Backups · PITR / recovery; [postgres-exports.md](postgres-exports.md) |
| `databaseCredentialList` | query | matched | ADR018 § Managed Postgres: Access control (IP allowlist) · users · pooler |
| `databaseEvents` | query | matched | ADR018 § Managed Postgres: Dashboard pages (sidebar · Info · Logs · Metrics · Plan · Apps · Recovery); [postgres-dashboard.md](postgres-dashboard.md) |
| `databaseExtensions` | query | partial | ADR018 § Managed Postgres: Postgres extensions (`CREATE EXTENSION`); the contrib modules and `vector` work as on Render since `w21/m585` and `w21/m586` (accepted on production 2026-11-24), and what still fails or breaks is `w8-routine/m112` (`timescaledb`), `w8-routine/m109` (`pg_duckdb`), `w3-routine/187` and `w3-routine/199` (`pg_duckdb` and `pg_similarity` on 19), each parked. GraphQL `databaseExtensions(id) { name blocksUpgradeDatabase }` serves the version-upgrade page (w3-routine/m676) |
| `databaseIdsForOwner` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `databaseIpAllowList` | query | matched | ADR018 § Managed Postgres: Access control (IP allowlist) · users · pooler |
| `databaseMemoryMetrics` | query | matched | ADR018 § Metrics: Extended metrics (datastore CPU and memory, `w1/m180`) |
| `databaseParameterOverrides` | query | flagged | `postgres-parameter-overrides`: the PostgreSQL Configuration Overrides card; bex retired overrides (`w2/066` D2=A) |
| `databasePassword` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `DatabasePasswordAuthentication` | query | flagged | `postgres_password_authentication`: the Password Authentication row on a database's Info page; bex serves `passwordEncryption` on REST, GraphQL and MCP (w2/106) |
| `databasePlans` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info (plans); [pricing.md](pricing.md) |
| `databaseProcesses` | query | matched | ADR018 § Managed Postgres: Postgres observability (live queries · top-queries · sizes · table-scans) |
| `databaseRecoveryInfo` | query | matched | ADR018 § Managed Postgres: Backups · PITR / recovery; [postgres-recovery-window.md](postgres-recovery-window.md) |
| `databasesForOwner` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `databasesForOwnerBilling` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `databaseSizes` | query | matched | ADR018 § Managed Postgres: Postgres observability (live queries · top-queries · sizes · table-scans) |
| `databasesMajorVersionsForNewInstance` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `databaseStatusQuery` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `databaseTopQueries` | query | matched | ADR018 § Managed Postgres: Postgres observability (live queries · top-queries · sizes · table-scans) |
| `deleteDatabase` | mutation | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `deleteDatabaseCredential` | mutation | matched | ADR018 § Managed Postgres: Access control (IP allowlist) · users · pooler |
| `minimalDatabase` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `minimalDatabaseSideNav` | query | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `postgresConfigParameters` | query | flagged | `postgres-parameter-overrides`: the PostgreSQL Configuration Overrides card; bex retired overrides (`w2/066` D2=A) |
| `resourceTypeByDatabaseId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `restartDatabase` | mutation | matched | ADR018 § Managed Postgres: Lifecycle (suspend / resume / restart) |
| `restoreNewDatabase` | mutation | matched | ADR018 § Managed Postgres: Backups · PITR / recovery; [postgres-recovery-window.md](postgres-recovery-window.md) |
| `resumeDatabase` | mutation | matched | ADR018 § Managed Postgres: Lifecycle (suspend / resume / restart) |
| `suspendDatabase` | mutation | matched | ADR018 § Managed Postgres: Lifecycle (suspend / resume / restart) |
| `switchoverDatabaseClusterLeader` | mutation | matched | ADR018 § Managed Postgres: HA · failover · read replicas |
| `UpdateDatabasePasswordAuthentication` | mutation | flagged | `postgres_password_authentication`: the Password Authentication row on a database's Info page; bex serves `passwordEncryption` on REST, GraphQL and MCP (w2/106) |
| `updateDatabaseDatadogAPIKey` | mutation | matched | `postgres/graphql.go` (w6/m1097, [ADR009 § Datadog monitoring](../ADR009-postgresql-management.md#datadog-monitoring-w6m1097)); the Info page's Datadog card sends it (w2/130) |
| `updateDatabaseDisplayName` | mutation | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info |
| `updateDatabaseIpAllowList` | mutation | matched | ADR018 § Managed Postgres: Access control (IP allowlist) · users · pooler |
| `updateDatabaseParameterOverrides` | mutation | flagged | `postgres-parameter-overrides`: the PostgreSQL Configuration Overrides card; bex retired overrides (`w2/066` D2=A) |
| `updateDatabasePlan` | mutation | matched | ADR018 § Managed Postgres: Postgres CRUD + connection-info (plans); [pricing.md](pricing.md) |
| `upgradeDatabaseVersion` | mutation | matched | ADR018 § Managed Postgres: Postgres major-version upgrade; GraphQL `upgradeDatabase(id, newVersion)` beside bex's `updateDatabaseVersion` (w3-routine/m676); [postgres-version-upgrade.md](postgres-version-upgrade.md#the-guided-page) |

### Key Value

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `createRedis` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `deleteRedis` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `enableRedisInternalAuth` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Enable Internal Authentication, `w5/m268`) |
| `minimalRedis` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `minimalRedisSideNav` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `redis` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `redisConnection` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `redisesForOwner` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `redisIdsForOwner` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `redisIpAllowList` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `redisPlans` | query | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `resourceTypeByRedisId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `resumeRedis` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `suspendRedis` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `updateRedisIpAllowList` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `updateRedisMaxmemoryPolicy` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `updateRedisName` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `updateRedisPersistenceMode` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |
| `updateRedisPlan` | mutation | matched | ADR018 § Other datastores & storage: Key Value (Valkey / Redis) |

### Projects and environments

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `changeEnvironmentForResources` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `createEnvironment` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `createProject` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `deleteEnvironment` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `deleteProject` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `environmentIpAllowList` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (environment inbound IP rules); [protected-environments.md](protected-environments.md) |
| `environmentResourceBlueprints` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `environmentResources` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `firstServiceCreationCompleted` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping); [project-environments.md](project-environments.md) § For w1/m686. It was `n/a` (w1/m645), read as a growth experiment. No flag gates it, and the create forms use it to decide where a new workspace's first resource goes (w1/m686) |
| `minimalEnvironment` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `minimalEnvironmentEnvGroups` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `minimalEnvironmentResources` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `minimalProject` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `minimalProjectResources` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `minimalProjects` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `minimalProjectWithEnvironments` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `project` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectAndEnvironment` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectResources` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectResourcesExistence` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projects` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectsForOwner` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectsForOwnerSearch` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectsMinimal` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `projectsWithEnvironmentsAndResources` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `updateEnvironment` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |
| `updateEnvironmentIpAllowList` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (environment inbound IP rules); [protected-environments.md](protected-environments.md) |
| `updateProject` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (grouping) |

### Blueprints

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `approveIACSync` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `blueprintContents` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `blueprintExport` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC (Generate Blueprint, GraphQL `generateBlueprint`) |
| `blueprintNameExists` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `blueprintsForOwnerSearch` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `deleteIACExecutionSource` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `executionSourceResources` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `iacExecutionForSync` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `iacExecutions` | subscription | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `iacExecutionSource` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `iacExecutionSources` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `iacExecutionSubscription` | subscription | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `iacExecutionSubscriptionForSync` | subscription | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `minimalIacExecutionSources` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `minimalSource` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `planNewSource` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `planSync` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `resourcesForBlueprintExport` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC (Generate Blueprint, GraphQL `generateBlueprint`) |
| `resourceTypeByBlueprintId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `setIACAutoSync` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `source` | query | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `updateIacSourceBranch` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `updateIacSourceNameMutation` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |
| `updateIacSourcePath` | mutation | matched | ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC |

### Git and registry credentials

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `bitbucketConnectCredentialMutation` | mutation | non-goal | DO_NOT_DO: Bitbucket git-provider integration |
| `claimArtifactSourceBuildConfigUser` | mutation | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `claimBuildConfigUser` | mutation | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `claimExecutionSourceOwnershipMutation` | mutation | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `claimServiceOwnership` | mutation | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `communalServicesForUser` | query | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `createRegistryCredential` | mutation | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |
| `cursorOriginConfirm` | mutation | gap | `w1/149` (Cursor Origin as a Git provider: build it, or sign it off beside GitLab and Bitbucket) |
| `cursorOriginConfirmUrl` | query | gap | `w1/149` (Cursor Origin as a Git provider: build it, or sign it off beside GitLab and Bitbucket) |
| `cursorOriginConnect` | mutation | gap | `w1/149` (Cursor Origin as a Git provider: build it, or sign it off beside GitLab and Bitbucket) |
| `cursorOriginDisconnect` | mutation | gap | `w1/149` (Cursor Origin as a Git provider: build it, or sign it off beside GitLab and Bitbucket) |
| `cursorOriginInstallations` | query | gap | `w1/149` (Cursor Origin as a Git provider: build it, or sign it off beside GitLab and Bitbucket) |
| `cursorOriginInstallUrl` | query | gap | `w1/149` (Cursor Origin as a Git provider: build it, or sign it off beside GitLab and Bitbucket) |
| `deleteRegistryCredential` | mutation | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |
| `gitCredentialsForUser` | query | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `githubAppInstallationAccessForUser` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `githubAppInstallationStatusesForUser` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `githubConnectCredentialMutation` | mutation | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `gitlabConnectCredentialMutation` | mutation | non-goal | DO_NOT_DO: GitLab git-provider integration |
| `gitRepo` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `gitRepoBranch` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `gitRepoBranchesNamed` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app). bex's GraphQL `repoBranchesNamed(repo, names)` answers it, and every Branch field looks a typed branch up before it saves (`w2/m863`) |
| `gitRepoBranchSearch` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `gitRepoDirectory` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `gitRepoRefBranches` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app). bex reads a pasted or linked `…/tree/<ref>` the same way through `repoBranchesNamed`, taking the longest prefix that is a branch (`w2/m863`) |
| `registryCredential` | query | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |
| `registryCredentials` | query | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |
| `removeUserCredential` | mutation | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `servicesForDeployCredential` | query | non-goal | DO_NOT_DO #GIT-WORKSPACE-OWNED: Git access stays workspace-owned (ADR078); no per-member Git credentials |
| `servicesForRegistryCredential` | query | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |
| `updateRegistryCredentialOnServices` | mutation | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |
| `userRecentRepos` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `userRepoList` | query | matched | ADR018 § Deployment sources & IaC: Git connections (GitHub / GitLab app) |
| `validateRegistryCredentialUpdate` | query | matched | ADR018 § Deployment sources & IaC: Registry credentials (private images) |

### Logs and metrics

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `createOtelIntegration` | mutation | matched | ADR018 § Metrics: Metric streams (external): bex\'s GraphQL serves the operation under this name with its own arguments (w6/m1003, ADR129); the dashboard's Integrations › Observability page reads and writes through it (w6/m1004, walked on production 2026-12-12, [observability-page.md](observability-page.md)) |
| `createSavedSearch` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (Observability views: saved searches, `w3-routine/m505`) |
| `deleteLogStreamSetting` | mutation | matched | ADR018 § Logs: Log streams (external drains): bex's GraphQL serves the operation under this name with its own flat arguments (w6/m1002, ADR129); the dashboard's page (w6/m1004, walked on production 2026-12-12, [observability-page.md](observability-page.md)) reads and writes through them, not through Render's input objects |
| `deleteOtelIntegration` | mutation | matched | ADR018 § Metrics: Metric streams (external): bex's GraphQL serves the operation under this name with its own arguments (w6/m1003, ADR129); the dashboard's argument shapes are read when w6/m1004 builds its form |
| `deleteSavedSearch` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (Observability views: saved searches, `w3-routine/m505`) |
| `logAdded` | subscription | matched | ADR018 § Logs: Application logs (query + live tail); Request / HTTP logs + structured filters; a sandbox group's logs, the sandbox drawer's Logs tab ([ADR104 § Sandbox logs](../ADR104-sandbox-render-parity.md#sandbox-logs-w1m757), w1/m757) |
| `logs` | query | matched | ADR018 § Logs: Application logs (query + live tail); Request / HTTP logs + structured filters; a sandbox group's logs, the sandbox drawer's Logs tab ([ADR104 § Sandbox logs](../ADR104-sandbox-render-parity.md#sandbox-logs-w1m757), w1/m757); Download logs, read `FORWARD` a page at a time to 200,000 lines on a deploy's and a build's page ([ADR018 Log explorer row](../ADR018/logs.md), w4/m885) |
| `logStreamSettings` | query | matched | ADR018 § Logs: Log streams (external drains): bex's GraphQL serves the operation under this name with its own flat arguments (w6/m1002, ADR129); the dashboard's page (w6/m1004, walked on production 2026-12-12, [observability-page.md](observability-page.md)) reads and writes through them, not through Render's input objects |
| `logValues` | query | matched | ADR018 § Logs: Application logs (query + live tail); Request / HTTP logs + structured filters; a sandbox group's logs, the sandbox drawer's Logs tab ([ADR104 § Sandbox logs](../ADR104-sandbox-render-parity.md#sandbox-logs-w1m757), w1/m757) |
| `metrics` | query | matched | ADR018 § Metrics: Core metrics (CPU · memory · instance-count · HTTP requests · latency …) |
| `metricsFilters` | query | matched | ADR018 § Metrics: Core metrics (CPU · memory · instance-count · HTTP requests · latency …) |
| `metricsSearch` | query | matched | ADR018 § Metrics: Core metrics (CPU · memory · instance-count · HTTP requests · latency …) |
| `monthToDateBandwidth` | query | matched | ADR018 § Metrics: Extended metrics (bandwidth); ADR018 § Billing & invoicing: included usage (outbound bandwidth) |
| `mostRecentLog` | query | matched | ADR018 § Logs: Log explorer display and shortcuts (w4/m884): an empty explorer's newest line, read through bex's `logs` as the dashboard's `MostRecentLog` (`dashboard/src/features/logs/api/logs.graphql`), on a service's, a Postgres's and a Key Value's Logs and a project's log views |
| `otelIntegrationForOwner` | query | matched | ADR018 § Metrics: Metric streams (external): bex's GraphQL serves the operation under this name with its own arguments (w6/m1003, ADR129); the dashboard's argument shapes are read when w6/m1004 builds its form |
| `ownerLogStreamEligability` | query | matched | ADR018 § Logs: Log streams (external drains): bex's GraphQL serves the operation under this name with its own flat arguments (w6/m1002, ADR129); the dashboard's page (w6/m1004, walked on production 2026-12-12, [observability-page.md](observability-page.md)) reads and writes through them, not through Render's input objects |
| `savedSearch` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (Observability views: saved searches, `w3-routine/m505`) |
| `savedSearches` | query | matched | ADR018 § Deployment sources & IaC: Projects & environments (Observability views: saved searches, `w3-routine/m505`) |
| `ServerVerifiedDomains` | query | matched | ADR018 § Logs: Request / HTTP logs + structured filters (GraphQL `Service.verifiedDomains`, the service's platform subdomain and verified custom domains, feeds the Log Explorer's Request host hint and the search box's `host:` example in Render's `formatLabelValue` form; `w3-routine/201`, [w4/817](../../.pm/w4/done/817.md)) |
| `updateLogStream` | mutation | matched | ADR018 § Logs: Log streams (external drains): bex's GraphQL serves the operation under this name with its own flat arguments (w6/m1002, ADR129); the dashboard's page (w6/m1004, walked on production 2026-12-12, [observability-page.md](observability-page.md)) reads and writes through them, not through Render's input objects |
| `updateOtelIntegration` | mutation | matched | ADR018 § Metrics: Metric streams (external): bex's GraphQL serves the operation under this name with its own arguments (w6/m1003, ADR129); the dashboard's argument shapes are read when w6/m1004 builds its form |
| `updateSavedSearch` | mutation | matched | ADR018 § Deployment sources & IaC: Projects & environments (Observability views: saved searches, `w3-routine/m505`) |
| `usageOwnerBuildBandwidth` | query | matched | ADR018 § Metrics: Extended metrics (bandwidth); ADR018 § Billing & invoicing: included usage (outbound bandwidth) |

### Webhooks and notifications

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `createWebhook` | mutation | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `deleteWebhook` | mutation | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `isWebhookNameAvailable` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `minimalWebhook` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `minimalWebhooksForOwner` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `notificationOverride` | query | matched | ADR018 § Platform events & integrations: Notifications (deploy/failure alerts); [notify-on-fail.md](notify-on-fail.md) |
| `notificationSettings` | query | matched | ADR018 § Platform events & integrations: Notifications (deploy/failure alerts); [notify-on-fail.md](notify-on-fail.md) |
| `removeSlackAuth` | mutation | non-goal | DO_NOT_DO: Slack deploy-notification delivery |
| `rerunWebhook` | mutation | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `resourceTypeByWebhookId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `slackAuth` | mutation | non-goal | DO_NOT_DO: Slack deploy-notification delivery |
| `updateNotificationOverride` | mutation | matched | ADR018 § Platform events & integrations: Notifications (deploy/failure alerts); [notify-on-fail.md](notify-on-fail.md) |
| `updateNotificationSettings` | mutation | matched | ADR018 § Platform events & integrations: Notifications (deploy/failure alerts); [notify-on-fail.md](notify-on-fail.md) |
| `updateWebhook` | mutation | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `webhookEventFilters` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `webhookEvents` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `webhookForOwner` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `webhooksForOwner` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |
| `webhooksForOwnerSearch` | query | matched | ADR018 § Identity, workspaces & account: Dashboard search (⌘K); [search-shortcuts.md](search-shortcuts.md): Render's global search lists the workspace's webhooks; bex's lists them from `useWebhooks` since w39/m9 (`dashboard/src/common/components/dashboard-layout/use-search-resources.tsx`) |
| `webhookUsageForOwner` | query | matched | ADR018 § Platform events & integrations: Outbound event webhooks; [webhooks-ui.md](webhooks-ui.md) |

### Sandboxes

The credential operations are enabled by Render’s `sandbox_brokered_credentials` flag. The corresponding bex page and role checks are recorded under [Sandbox group credentials](sandbox-groups.md#credentials-bundle-read-2026-12-23-w6m1161) and [ADR122](../ADR122-sandbox-credential-brokering.md).

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `createSandboxCredential` | mutation | flagged | `sandbox_brokered_credentials`: Add rule calls bex’s `createSandboxGroupCredential`. An empty secret value is allowed, as on Render ([w6/253](../../.pm/w6/done/253.md)). |
| `createSandboxGroup` | mutation | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `CreateSandboxShellSession` | mutation | flagged | `sandbox_shell`: the Shell tab in a sandbox's details drawer, still behind the flag on 2026-12-24 and documented by Render's changelog of 2026-12-23. `createSandboxShellSession(sandboxId) { url expiresAt }`; bex runs the gate `sandboxes exec` runs, resumes a suspended sandbox, and answers a web shell ticket beside them ([w8-routine/m991](../../.pm/w8-routine/done/m991/README.md), walked on production on 2026-12-25) |
| `deleteSandboxCredential` | mutation | flagged | `sandbox_brokered_credentials`: Delete credential calls bex's `deleteSandboxGroupCredential` after confirming the credential ID. |
| `deleteSandboxGroup` | mutation | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `DeleteSandboxSnapshot` | mutation | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `minimalSandboxGroup` | query | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `minimalSandboxGroupsForOwner` | query | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `resourceTypeBySandboxGroupId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `resourceTypeBySandboxId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `resourceTypeBySandboxSnapshotId` | query | matched | Render's `/resource/<id>` redirector (`ResourceRedirector`): bex reads the kind from the id's prefix instead, [dashboard-routes.md](dashboard-routes.md#renders-url-inventory) `/resource/:param` (w3-routine/m705) |
| `restoreSandboxCredential` | mutation | flagged | `sandbox_brokered_credentials`: version history calls bex’s `restoreSandboxGroupCredential` to restore a previous version. |
| `SandboxBuild` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w22/066): one image version by id, read 2026-12-10. bex's drawer opens a version at `?image=<name>&version=<sbb-id>` (Render's `builds/<name>?version=<id>` redirects there) and reads one off its first page of versions with GraphQL `sandboxImage(sandboxGroupId, id)`; both Create sandbox actions open the CLI and SDK starter-code dialog |
| `SandboxBuilds` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `SandboxBuildsForGroupUpdated` | subscription | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) (bex polls: no GraphQL subscriptions) |
| `SandboxBuildSources` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `sandboxCredentialAccess` | query | flagged | `sandbox_brokered_credentials`: Render reads `sandboxGroup.credentialPermissions`. bex’s page uses `ViewerCapabilities` to show controls for viewing rules, editing configuration, and managing secrets. The credential API enforces the [ADR122 role split](../ADR122-sandbox-credential-brokering.md). |
| `sandboxCredentials` | query | flagged | `sandbox_brokered_credentials`: Rules use bex’s `sandboxGroupCredentials` read for settings and metadata. |
| `sandboxCredentialVersions` | query | flagged | `sandbox_brokered_credentials`: Version history uses bex’s `sandboxGroupCredentialVersions` read. |
| `sandboxDetails` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `sandboxesForGroup` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `sandboxesForGroupUpdated` | subscription | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) (bex polls: no GraphQL subscriptions) |
| `sandboxEvents` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658); an execution's View in logs since w1/m757 |
| `sandboxEventsSubscription` | subscription | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) (bex polls: no GraphQL subscriptions) |
| `sandboxGroup` | query | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `SandboxGroupDeletionSummary` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard): `SandboxGroup.deletionSummary` returns the five counts and the Settings delete confirmation reads them as Render's rows do (w6/281) |
| `SandboxGroupRunningCount` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `sandboxGroupsForOwner` | query | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `sandboxGroupShellPermission` | query | flagged | `sandbox_shell`: the Shell tab in a sandbox's details drawer, still behind the flag on 2026-12-24 and documented by Render's changelog of 2026-12-23. `sandboxGroup(id) { id permissions { accessShell { permissionLevel message } } }`; bex answers `ALLOWED` or `DENY_INSUFFICIENT_ROLE` with Render's message ([w8-routine/m991](../../.pm/w8-routine/done/m991/README.md)) |
| `sandboxGroupUpdated` | subscription | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `SandboxSnapshot` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `SandboxSnapshots` | query | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `SandboxSnapshotsForGroupUpdated` | subscription | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) (bex polls: no GraphQL subscriptions) |
| `SandboxSuspensionPermission` | query | matched | [sandbox-groups.md § Suspend from the dashboard](sandbox-groups.md#suspend-from-the-dashboard-bundle-read-2026-12-02-w3-routinem749) (w3-routine/m749: bex shows Suspend to a caller with the workspace's `can_operate` grant, the relation its `suspendSandbox` requires, and has no per-group permission read) |
| `sandboxUpdated` | subscription | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) (bex polls: no GraphQL subscriptions) |
| `setDefaultSandboxGroup` | mutation | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [ADR104](../ADR104-sandbox-render-parity.md) |
| `SuspendSandbox` | mutation | matched | [sandbox-groups.md § Suspend from the dashboard](sandbox-groups.md#suspend-from-the-dashboard-bundle-read-2026-12-02-w3-routinem749) (w3-routine/m749: the selection bar, a row's menu and the drawer; the confirmation's second sentence says what bex keeps, ADR018 § Render operation omissions: Suspend from the dashboard) |
| `terminateSandbox` | mutation | matched | [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m658) |
| `updateSandboxCredential` | mutation | flagged | `sandbox_brokered_credentials`: Edit credential calls bex’s `updateSandboxGroupCredential` with only the fields that changed, as Render's does since 2026-12-22 (`w6/m1161`), a secret replacement only for an authorized caller. |
| `updateSandboxGroupName` | mutation | matched | ADR018 § Render operation omissions: Render sandbox groups and snapshots (✅); [sandbox-groups.md § The dashboard](sandbox-groups.md#the-dashboard) (w1/m760: GraphQL `updateSandboxGroup(id, patch: { name })`, the Settings page's Name row, a taken name refused with create's `SANDBOX_GROUP_NAME_TAKEN`) |

### Workflows

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `cancelFlowRun` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `cancelTaskRun` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `createWorkflowService` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `deployWorkflowService` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `getTaskRun` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `minimalWorkflowService` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `minimalWorkflowTask` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `minimalWorkflowTasks` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `newWorkflowServicesForOwner` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `projectGroupedWorkflowRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `projectWorkflowRunFilterOptions` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `projectWorkflowRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `projectWorkflowRunSummary` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `projectWorkflowRunTimeSeries` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `resourceTypeByFlowRunId` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `resourceTypeByWorkflowId` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `startFlow` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `startTask` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `taskPlans` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `taskResourceRedirect` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `taskRunFilters` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `taskRunResourceRedirect` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflow` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowAutoDeployTrigger` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowBaseDir` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowBranch` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowBuildCommand` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowDockerfilePath` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowEnvVars` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowRootDir` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowService` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `updateWorkflowStartCommand` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowDefaultVersion` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowDefinitions` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowDefinitionsForSearch` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowDelete` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowEnvFiles` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowEnvVarKeys` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowEnvVars` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowEvents` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowEventsSubscription` | subscription | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFileKeys` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlow` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlowRun` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlowRunDetailsUpdates` | subscription | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlowRunStatus` | query | non-goal | Reads the ID and status of a Render Workflow flow run. [Workflows & tasks exclusion](../../.pm/DO_NOT_DO.md), [Render Workflows](https://render.com/docs/workflows). |
| `workflowFlowRunStep` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlowRunStepAttempt` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlowRunSteps` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowFlowSummary` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowGroupedRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowGroupTaskRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowListRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowListTaskRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowListTaskRunsForViewer` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowService` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceDefinitions` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceDefinitionTypes` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceDescription` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceFilterTasks` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceName` | mutation | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceRepoCommit` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServiceRepoCommits` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServicesForOwner` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServicesForOwnerSearch` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowServicesNamesForOwner` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTask` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskDetailsUpdates` | subscription | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskRun` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskRunOwnership` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskRuns` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskRunStatus` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskRunUpdates` | subscription | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTasksSummary` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowTaskSummary` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowVersion` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowVersionCard` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowVersionsForNewWorkflow` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |
| `workflowVersionsForStatus` | query | non-goal | DO_NOT_DO: Workflows & tasks; ADR018 § Platform events & integrations: Workflows & tasks (Beta) (—) |

### Account and sign-in

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `agenticTokenSignIn` | mutation | gap | `w1/150` (Render as a Stripe Projects provider: Stripe links an existing Render account and signs its user in, to provision Render resources from the Stripe CLI. Building it needs Stripe to accept bex as a provider, so it is the user's decision) |
| `ApiKeyWorkspace` | query | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `apiTokens` | query | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `avatarPresignedUpload` | query | matched | ADR018 § Identity, workspaces & account: Avatars: an account's and a workspace's (upload image · change monogram · reset to default) (`w1/m648`) |
| `avatarsForWorkspaceMembers` | query | matched | ADR018 § Identity, workspaces & account: Avatars: an account's and a workspace's (upload image · change monogram · reset to default) (`w1/m648`, `avatarDownload` on `organizationMembers` and the organization's workspaces) |
| `bitbucketAuthMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `bitbucketSignUpMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `canChangeEmail` | query | matched | ADR018 § Identity, workspaces & account: Email recovery / verification |
| `confirmAgenticAccountLink` | mutation | gap | `w1/150` (Render as a Stripe Projects provider: Stripe links an existing Render account and signs its user in, to provision Render resources from the Stripe CLI. Building it needs Stripe to accept bex as a provider, so it is the user's decision) |
| `createPassword` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings (password set and change in `/settings`) |
| `createSSHPublicKey` | mutation | matched | ADR018 § Identity, workspaces & account: SSH public keys |
| `deleteAvatar` | mutation | matched | ADR018 § Identity, workspaces & account: Avatars: an account's and a workspace's (upload image · change monogram · reset to default) (`w1/m648`) |
| `deleteSSHPublicKey` | mutation | matched | ADR018 § Identity, workspaces & account: SSH public keys |
| `deleteUserAccount` | mutation | matched | [ADR018 § Account deletion](../ADR018-render-parity.md#account-deletion-w2m84-adr086) ([ADR086](../ADR086-account-deletion.md)) |
| `disable2FA` | mutation | matched | ADR018 § Identity, workspaces & account: MFA (TOTP / passkeys) |
| `githubSignInMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `githubSignUpMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `gitlabAuthMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `googleSignInMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `googleSignUpMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Sign-in providers: Google, GitHub, GitLab, Bitbucket |
| `markTOSAccepted` | mutation | n/a | Render's own terms-of-service re-acceptance banner; bex's legal terms are its own |
| `memberAvatarsForOrganization` | query | matched | ADR018 § Identity, workspaces & account: Avatars: an account's and a workspace's (upload image · change monogram · reset to default) (`w1/m648`, `avatarDownload` on `organizationMembers`) |
| `new2FABackupCodes` | mutation | matched | ADR018 § Identity, workspaces & account: MFA (TOTP / passkeys) |
| `newOTPRequest` | mutation | matched | ADR018 § Identity, workspaces & account: MFA (TOTP / passkeys) |
| `oauthConnections` | query | matched | [ADR025](../ADR025-connect-an-agent.md): Account Settings → Connected agents lists and revokes OAuth clients |
| `organizationsForUserWithAvatars` | query | matched | ADR018 § Identity, workspaces & account: Avatars: an account's and a workspace's (upload image · change monogram · reset to default) (`w1/m648`, `avatarDownload` on the organization's workspaces) |
| `provisionAPIToken` | mutation | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `ProvisionScopedApiToken` | mutation | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `requestEmailReset` | mutation | gap | An account cannot change its email for now (user decision 2026-12-23): `w7/111` (parked on the Kratos release that confirms a new address first) |
| `resendEmailVerification` | mutation | matched | ADR018 § Identity, workspaces & account: Email recovery / verification |
| `resetEmail` | mutation | gap | An account cannot change its email for now (user decision 2026-12-23): `w7/111` (parked on the Kratos release that confirms a new address first) |
| `resetPassword` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings (password set and change in `/settings`) |
| `resetPasswordConfirm` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings (password set and change in `/settings`) |
| `revokeAPIToken` | mutation | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `revokeOAuthConnection` | mutation | matched | [ADR025](../ADR025-connect-an-agent.md): Account Settings → Connected agents lists and revokes OAuth clients |
| `ScopedApiTokenPermissions` | query | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `session` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings; Workspace-enforced Google login. `hasGoogleLogin` is served: the admin's own check before turning the requirement on (`w1/m755`). `loginMethods` is not, and the capability needs none: Render's dashboard reads it to decide who meets its "Sign in with … to access this team" dialog, and bex shows that dialog to the same members (`w1/219`), decided by bex-api's refusal, which names the methods; a Render-written `session { loginMethods }` is refused by the schema (ADR012 §9b) |
| `sessionCheck` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings. Render sends it, at most once a minute, when its subscriptions socket is refused, so a browser whose session ended is sent to sign-in by the 401 it gets back. bex has no such socket: every signed-in page polls the workspace list every 25 s while its tab is visible (`dashboard/src/features/workspaces/hooks/use-workspaces.ts`), and a 401 on any request re-checks the session and sends the browser to sign-in with the page as `next` (`dashboard/src/common/apollo/auth-error-link.ts`, `dashboard/src/common/apollo/auth-redirect.ts`, `w3-routine/m80`) |
| `signIn` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `signOut` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `signUp` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `sshPublicKeys` | query | matched | ADR018 § Identity, workspaces & account: SSH public keys |
| `twoFactorBackupCodes` | query | matched | ADR018 § Identity, workspaces & account: MFA (TOTP / passkeys) |
| `updatePassword` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings (password set and change in `/settings`) |
| `UpdateScopedApiTokenScopes` | mutation | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `updateUserLogThemeSetting` | mutation | matched | ADR018 § Identity, workspaces & account: Account Appearance: Dashboard Theme, Log Explorer Theme, High Contrast Mode |
| `updateUserProfile` | mutation | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `updateUserThemeSetting` | mutation | matched | ADR018 § Identity, workspaces & account: Account Appearance: Dashboard Theme, Log Explorer Theme, High Contrast Mode |
| `user` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings. `otpEnabled` is served: Workspace-enforced 2FA (`w1/m755`, the admin's own check before turning the requirement on) |
| `validateResetToken` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings (password set and change in `/settings`) |
| `verifyEmail` | mutation | matched | ADR018 § Identity, workspaces & account: Email recovery / verification |
| `verifyOneTimePassword` | mutation | matched | ADR018 § Identity, workspaces & account: MFA (TOTP / passkeys) |
| `verifyOTPRequest` | mutation | matched | ADR018 § Identity, workspaces & account: MFA (TOTP / passkeys) |
| `whoami` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `WorkspaceApiTokenScopes` | query | matched | ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata); fine-grained keys (`w9-routine/m496`) |
| `workspaceAvatarsForOrganization` | query | matched | ADR018 § Identity, workspaces & account: Avatars: an account's and a workspace's (upload image · change monogram · reset to default) (`w1/m648`, `avatarDownload` on the organization's workspaces) |
| `workspacesForUser` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |
| `workspacesForUserMinimal` | query | matched | ADR018 § Identity, workspaces & account: Login · sessions · account settings |

### Workspaces, members and organizations

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `acceptOrgInvite` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `acceptTeamInvite` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `authenticatedWithSSOForOrg` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `cancelOrgInvite` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `cancelTeamInvite` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `createOrgDomain` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `createSSOConnection` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `createTeam` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `currentWorkspaceForNav` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `deleteOrgDomain` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `deleteSSOConnection` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `deleteTeam` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `enforcedLoginCheck` | query | matched | ADR018 § Identity, workspaces & account: Organization-enforced 2FA and login methods |
| `grantPermissionsOrInvite` | mutation | flagged | `grandfather-owners-into-sharing` (and `share-postgres` for databases): Render's deprecated per-resource sharing, shown only to grandfathered owners; bex shares through workspace members |
| `handlePersonalWorkspaces` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `inviteUser` | mutation | n/a | Render's referral page (`/invites`, Invite a friend), its only caller: growth marketing, as [dashboard-routes.md](dashboard-routes.md) records `/invites`. Workspace invites are `inviteUsersToTeam`. Its `already_invited` refusal has no bex counterpart (`w2/095`) |
| `inviteUsersToOrg` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles; bex `inviteOrganizationMembers` answers per address (w10/m1105) |
| `inviteUsersToTeam` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove); bex `inviteWorkspaceMembers` answers per address (w10/m1105) |
| `joinHintLookup` | query | matched | [ADR115](../ADR115-organizations.md): organizations; [organizations.md](organizations.md) |
| `joinTeam` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `organizationAPITokens` | query | matched | ADR115 D11 (organization audit-log API keys, `w1/m657`); ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata) |
| `organizationAuthenticationStatus` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `organizationById` | query | matched | [ADR115](../ADR115-organizations.md): organizations; [organizations.md](organizations.md) |
| `organizationSCIMTokens` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `organizationsForUser` | query | matched | [ADR115](../ADR115-organizations.md): organizations; [organizations.md](organizations.md) |
| `orgInvite` | query | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `orgUserAuthStatus` | query | matched | ADR115 D12 (an org member's login status, `w1/m657`); ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `orgUserDomainCaptured` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `ownerForNav` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `ownerIpAllowList` | query | matched | ADR018 § Identity, workspaces & account: Workspace inbound IP rules |
| `ownerPermissions` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `ownerSettings` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle; [workspace-lifecycle.md](workspace-lifecycle.md) |
| `ownerTier` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `permissionsGrantedForPostgres` | query | flagged | `grandfather-owners-into-sharing` (and `share-postgres` for databases): Render's deprecated per-resource sharing, shown only to grandfathered owners; bex shares through workspace members |
| `permissionsGrantedForService` | query | flagged | `grandfather-owners-into-sharing` (and `share-postgres` for databases): Render's deprecated per-resource sharing, shown only to grandfathered owners; bex shares through workspace members |
| `personalWorkspacesForOrgUser` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `provisionOrganizationAuditLogToken` | mutation | matched | ADR115 D11 (organization audit-log API keys, `w1/m657`); ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata) |
| `provisionOrganizationSCIMToken` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `removeOrgMember` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `removeUserFromTeam` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `revokeAllPermissions` | mutation | flagged | `grandfather-owners-into-sharing` (and `share-postgres` for databases): Render's deprecated per-resource sharing, shown only to grandfathered owners; bex shares through workspace members |
| `revokeOrganizationAPIToken` | mutation | matched | ADR115 D11 (organization audit-log API keys, `w1/m657`); ADR018 § Identity, workspaces & account: API-key management (create · list · revoke · metadata) |
| `revokeOrganizationSCIMToken` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `samlLoginURL` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `samlSSORequired` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `sendReminder2FAEnforcementNotificationMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace-enforced 2FA (`w1/m647`, GraphQL `sendWorkspaceTwoFactorReminders`) |
| `ssoConnectionsForOrganization` | query | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `team` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `teamInvite` | query | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `TeamSessionSecurity` | query | matched | ADR018 § Identity, workspaces & account: Workspace-enforced 2FA; Workspace-enforced Google login |
| `teamsForUser` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `teamsForUserWithRequirements` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `teamWithOrganization` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `updateAllowedLoginMethods` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace-enforced 2FA; Workspace-enforced Google login |
| `updateIs2FARequiredForOrg` | mutation | matched | ADR018 § Identity, workspaces & account: Organization-enforced 2FA and login methods |
| `updateIs2FARequiredTeamMutation` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace-enforced 2FA; Workspace-enforced Google login |
| `updateOrgAllowedLoginMethods` | mutation | matched | ADR018 § Identity, workspaces & account: Organization-enforced 2FA and login methods |
| `updateOrganizationName` | mutation | matched | [ADR115](../ADR115-organizations.md): organizations; [organizations.md](organizations.md) |
| `updateOrgUserRole` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `updateOwnerIpAllowList` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace inbound IP rules |
| `updateSSOConnection` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `updateTeamMemberRole` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `updateTeamOrgPrivacy` | mutation | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `updateTeamProfile` | mutation | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `usersAndPendingForTeam` | query | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `userWithOrgInvites` | query | matched | [ADR115](../ADR115-organizations.md) D2–D3: org members, invites and workspace privacy; ADR018 § Identity, workspaces & account: Workspace members & roles |
| `userWithTeamInvites` | query | matched | ADR018 § Identity, workspaces & account: Workspace members & roles (list · invite · change role · remove) |
| `verifyOrgDomain` | mutation | non-goal | ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `workspacesForOrganization` | query | matched | [ADR115](../ADR115-organizations.md): organizations; [organizations.md](organizations.md) |
| `workspacesForUserForBillingUpdate` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |
| `workspacesForUserWithPricing` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (create · rename · delete · change plan) |

### Billing and usage

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `addPromotion` | mutation | non-goal | DO_NOT_DO: billing-credit issuance system (Stripe admin issues credits by hand) |
| `chargeAndRemoveCard` | mutation | matched | ADR018 § Billing & invoicing: Billing page: plan, payment method, accrued charges, included usage |
| `connectStripeAccountMutation` | mutation | n/a | Render's SQL Insights Stripe App, which synced a Stripe account's data into a Render Postgres database. Render retired it: render.com/docs/stripe redirects to the docs index (by 2026-01-28), its Stripe App Marketplace page sends visitors to the Marketplace home, and Render's listing there is now its Stripe Projects app, which has no access to Stripe data. The connect page only completes a connection that app started, so a new customer cannot reach it (`w1/150`) |
| `customerInfo` | query | matched | ADR018 § Billing & invoicing: Billing page: plan, payment method, accrued charges, included usage |
| `disconnectStripeAccountMutation` | mutation | n/a | Render's SQL Insights Stripe App, which synced a Stripe account's data into a Render Postgres database. Render retired it: render.com/docs/stripe redirects to the docs index (by 2026-01-28), its Stripe App Marketplace page sends visitors to the Marketplace home, and Render's listing there is now its Stripe Projects app, which has no access to Stripe data. The connect page only completes a connection that app started, so a new customer cannot reach it (`w1/150`) |
| `EnableHIPAA` | mutation | non-goal | ADR018 § Identity, workspaces & account: HIPAA-enabled workspaces (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `enablePricingFY2027` | mutation | n/a | Render's own FY2027 price-list migration opt-in; bex prices are ADR030's |
| `GetBAALink` | mutation | non-goal | ADR018 § Identity, workspaces & account: HIPAA-enabled workspaces (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `hasStripeConnection` | query | n/a | Render's SQL Insights Stripe App, which synced a Stripe account's data into a Render Postgres database. Render retired it: render.com/docs/stripe redirects to the docs index (by 2026-01-28), its Stripe App Marketplace page sends visitors to the Marketplace home, and Render's listing there is now its Stripe Projects app, which has no access to Stripe data. The connect page only completes a connection that app started, so a new customer cannot reach it (`w1/150`) |
| `HIPAAStartBAAFlow` | mutation | non-goal | ADR018 § Identity, workspaces & account: HIPAA-enabled workspaces (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `includedUsageOwner` | query | matched | ADR018 § Billing & invoicing: Billing page: plan, payment method, accrued charges, included usage |
| `invoice` | query | matched | ADR018 § Billing & invoicing: Invoices for past months: list, PDF, Pay Now |
| `invoicesForOwner` | query | matched | ADR018 § Billing & invoicing: Invoices for past months: list, PDF, Pay Now |
| `orgDefaultPaymentMethodAvailability` | query | matched | [ADR115](../ADR115-organizations.md): one org plan and payment method; ADR018 § Billing & invoicing: Who sees and manages billing |
| `ownerBilling` | query | matched | ADR018 § Billing & invoicing: Billing page: plan, payment method, accrued charges, included usage |
| `ownerSuspensionInfo` | query | matched | ADR018 § Billing & invoicing: Unpaid invoice, suspension and recovery |
| `tierUpdateWarnings` | query | matched | ADR018 § Identity, workspaces & account: Workspace lifecycle (change plan); [workspace-plan-change.md](workspace-plan-change.md) |
| `unbilledInvoiceForOwner` | query | matched | ADR018 § Billing & invoicing: Invoices for past months: list, PDF, Pay Now |
| `unbilledTotalsForOwner` | query | n/a | Render's "Payment needed" notice: a Pro or higher workspace with no payment method, whose unbilled charges exceed its promotions and balance, is told to add a card ("Update payment") or to ask its administrator. bex has no such workspace: one binds a card before it can create anything ([ADR075](../ADR075-user-onboarding.md) D7; `PaymentMethodOnboardingRequired`, `lego/backend/internal/billing/service.go`), a card is replaced and never removed, and the cardless workspaces bex keeps are excluded from billing or comped ([ADR040](../ADR040-billing-metronome.md)). An invoice bex could not collect raises the lifecycle alert with Pay Now and Update payment (`dashboard/src/features/usage/components/billing-lifecycle-alert.tsx`; ADR018 § Billing & invoicing: Unpaid invoice, suspension and recovery) |
| `updateBillingInfo` | mutation | matched | ADR018 § Billing & invoicing: Billing info on invoices: company name, address, VAT or tax ID |
| `updateCard` | mutation | matched | ADR018 § Billing & invoicing: Billing page: plan, payment method, accrued charges, included usage |
| `updateOrgDefaultBillingEmail` | mutation | matched | [ADR115](../ADR115-organizations.md): one org plan and payment method; ADR018 § Billing & invoicing: Who sees and manages billing |
| `updateOrgDefaultPaymentMethod` | mutation | matched | [ADR115](../ADR115-organizations.md): one org plan and payment method; ADR018 § Billing & invoicing: Who sees and manages billing |
| `usageOwner` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails; [ADR030](../ADR030-pricing.md) |
| `usageOwnerProjects` | query | matched | ADR018 § Billing & invoicing: Included usage and approaching-limit emails; [ADR030](../ADR030-pricing.md) |
| `useOrgDefaultPaymentMethod` | mutation | matched | [ADR115](../ADR115-organizations.md): one org plan and payment method; ADR018 § Billing & invoicing: Who sees and manages billing |
| `validateAddress` | query | flagged | `manual_card_address`, read 2026-12-10 (`w22/m958`): before saving, the Add/Update Card modal checks the card's address and a separate Bill-to address with `validateAddress(ownerId, address)`; when Render answers `SUGGESTION` with a different address, the modal asks the user to pick "Suggested" or "As entered" for each ("Card address", "Billing address"). It runs only with Render's own address fields, the flag's |

### Search and regions

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `activeRegions` | query | matched | ADR018 § Services & lifecycle: Create service (region picker); bex serves one region (`fsn1`) |
| `regionCountForOwner` | query | matched | ADR018 § Services & lifecycle: Create service (region picker); bex serves one region (`fsn1`) |
| `servicesForOwnerSearch` | query | partial | w39/m8 (a result is a link that shows its place, last change and status) and w39/m9 (environments, webhooks, sandbox groups and the filter strip) shipped 2026-12-26 and were walked on production 2026-12-27; w39/003 added recent searches; the Sandboxes docs shortcut is left (w39/006); [search-shortcuts.md](search-shortcuts.md): matching, headings, order and limits are Render's since w39/m7 |

### Render-internal

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `addFeatureFlagToOwner` | mutation | n/a | Render's Early Access opt-in list; it was empty on 2026-11-26 (no section renders). A feature that appears there gets its own rows |
| `adminLoginAs` | mutation | n/a | Render staff tooling (sign in as a user, flag overlays), not a customer surface |
| `allFrontendFlags` | query | n/a | Render's frontend-flag plumbing: Render's server answers which frontend flags are on for the signed-in user and workspace. The flags themselves are rows in the Frontend flags table |
| `cannyToken` | query | n/a | Render's own support and feedback vendors (Intercom, Canny, surveys) |
| `documentDownloadURL` | mutation | gap | Render's Compliance and Documents page: the SOC 3 report and the GDPR DPA for every workspace, and under NDA the SOC 2 Type 2 report, ISO 27001 certificate and security policy for Pro and higher. `w4/m1211` builds the page with the GDPR DPA; that bex has no audit report is a signed-off divergence (ADR018 § Identity, workspaces & account: Compliance and Documents page) |
| `documents` | query | gap | Render's Compliance and Documents page: the SOC 3 report and the GDPR DPA for every workspace, and under NDA the SOC 2 Type 2 report, ISO 27001 certificate and security policy for Pro and higher. `w4/m1211` builds the page with the GDPR DPA; that bex has no audit report is a signed-off divergence (ADR018 § Identity, workspaces & account: Compliance and Documents page) |
| `ownerFeatureFlags` | query | n/a | Render's feature-flag plumbing; the flags themselves are rows in the Flag table |
| `ownerForIntercom` | query | n/a | Render's own support and feedback vendors (Intercom, Canny, surveys) |
| `ownerSettingsJSON` | query | n/a | Render's dashboard UI state kept server-side (dismissed banners, collapsed panels); no contract beyond the page itself |
| `removeFeatureFlagFromOwner` | mutation | n/a | Render's Early Access opt-in list; it was empty on 2026-11-26 (no section renders). A feature that appears there gets its own rows |
| `saveOwnerSettingsJSON` | mutation | n/a | Render's dashboard UI state kept server-side (dismissed banners, collapsed panels); no contract beyond the page itself |
| `saveUserSettingsJSON` | mutation | n/a | Render's dashboard UI state kept server-side (dismissed banners, collapsed panels); no contract beyond the page itself |
| `sessionFlagOverlayFlags` | query | n/a | Render staff tooling (sign in as a user, flag overlays), not a customer surface |
| `setSessionFlagOverrides` | mutation | n/a | Render staff tooling: overrides flags for one session, and the bundle's own code refuses everyone but a Render employee signed in to their own account or driving a login-as session |
| `signedNDAActive` | query | gap | Render's Compliance and Documents page: the SOC 3 report and the GDPR DPA for every workspace, and under NDA the SOC 2 Type 2 report, ISO 27001 certificate and security policy for Pro and higher. `w4/m1211` builds the page with the GDPR DPA; that bex has no audit report is a signed-off divergence (ADR018 § Identity, workspaces & account: Compliance and Documents page) |
| `signNDA` | mutation | gap | Render's Compliance and Documents page: the SOC 3 report and the GDPR DPA for every workspace, and under NDA the SOC 2 Type 2 report, ISO 27001 certificate and security policy for Pro and higher. `w4/m1211` builds the page with the GDPR DPA; that bex has no audit report is a signed-off divergence (ADR018 § Identity, workspaces & account: Compliance and Documents page) |
| `submitSurveyResponse` | mutation | n/a | Render's own support and feedback vendors (Intercom, Canny, surveys) |
| `unbilledChargesForOwnerForIntercom` | query | n/a | Render's own support and feedback vendors (Intercom, Canny, surveys) |
| `userFeatureFlags` | query | n/a | Render's feature-flag plumbing; the flags themselves are rows in the Flag table |
| `userSettingsJSON` | query | n/a | Render's dashboard UI state kept server-side (dismissed banners, collapsed panels); no contract beyond the page itself |
| `userWithSignupSurvey` | query | n/a | Render's own marketing survey: whether to show this user the sign-up survey (`shouldShowSignupSurvey`). Since 2026-12-10 no flag gates it: the dashboard root opens the "Welcome to Render" overlay, which asks "Where did you hear about Render?" (search, LinkedIn, YouTube, ChatGPT, Claude Code, a conference, …; `submitSurveyResponse`), for every user Render's server marks, and `/signup-survey` sends each new user there ([dashboard-routes.md](dashboard-routes.md#renders-url-inventory), w22/067). bex asks no marketing question |
