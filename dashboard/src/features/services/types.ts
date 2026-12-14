// bex-native projection of a Service row, mapped from bex-api's Render-shaped
// GraphQL `Service` (backend/internal/api/graphql.go). The wire type carries a
// string `suspended` enum ("suspended"/"not_suspended") and a capitalized
// `phase` (Running/Hibernated/Failed/…); this view normalizes both so the UI
// never re-derives Render's encoding.

import type { DataCenterRef } from "@/common/lib/data-center";

export interface ServiceView {
  /** App name — Render's opaque service id; also the metrics deep-link param. */
  id: string;
  /** Human-facing label: displayName when set, otherwise the immutable App name. */
  name: string;
  /** Workspace-unique Blueprint resource name; selected by the detail query. */
  immutableName?: string | null;
  /**
   * The globally-unique platform-host segment (Render's "slug" field;
   * `spec.subdomain`, minted w4/m19) — distinct from `immutableName`, which is only
   * workspace-unique. Null when not selected (only the detail `server` query
   * fetches it).
   */
  slug: string | null;
  /** Raw mutable label from spec.displayName; null/empty means fall back to id. */
  displayName?: string | null;
  /**
   * Render serviceType — web_service | private_service | background_worker |
   * cron_job. Empty spec.type reads back as web_service from bex-api.
   */
  type: string;
  /** Derived from Render's string `suspended` enum, not a raw boolean field. */
  suspended: boolean;
  /**
   * The platform suspended the service after it failed to start and become
   * healthy for 24 hours (Render's `stuck_crashlooping` suspender, w2/m253).
   */
  crashLoopSuspended?: boolean;
  /**
   * Its owner suspended it (Render's `user` suspender), which the header's
   * suspension notice titles "Manually suspended" (w3/m555, w3/107).
   */
  manuallySuspended?: boolean;
  /**
   * The platform suspended it for spent Free instance hours, for included
   * bandwidth used with no payment method, or for a Free web service's high
   * service-initiated traffic (the `billing` suspender, w8/m139, w6/m319,
   * w5/m777).
   */
  billingSuspended?: boolean;
  /**
   * What a billing suspension is for, in Render's dashboard words:
   * "free_tier_usage_exceeded" (Free instance hours), "monthly_quota_exceeded"
   * (bandwidth) or "free_tier_high_egress" (high egress), whose notices are
   * Render's "Free usage limit reached", its bandwidth banner (w3/125) and
   * "Service suspended" (w5/m777); null otherwise.
   */
  billingSuspension?: string | null;
  /** Operator phase, verbatim (Pending/Building/Deploying/Running/Hibernated/Failed). */
  phase: string;
  /** Live URL, or null when the App has none yet. */
  url: string | null;
  /**
   * Why an exposed service has NO public address (w7/m79): the platform
   * subdomain is unavailable on this installation and no custom domain is
   * attached. Null when the service is routed, or is not the kind that carries
   * a public URL (a worker, a cron job, or an owner who switched their own
   * platform subdomain off) — so the header can render it unconditionally.
   *
   * The text is the operator's own diagnosis, passed through like a deploy's
   * failureReason rather than reconstructed here: only the operator knows the
   * base domain actually in effect.
   */
  publicRoutingNotice?: string | null;
  /**
   * Saved settings have not been applied to the running release, including after
   * cancellation, rollback or restart. A standard deploy applies them.
   * Operator-owned, passed through. Only the detail `server` query selects it,
   * so a list row reads undefined.
   */
  undeployedChanges?: boolean;
  /** A rolling deploy already carries those saved changes (w4/m184). */
  undeployedChangesApplying?: boolean;
  /** Why undeployedChanges is set: saved | image_override | historical_release (w4/414). */
  undeployedChangesReason?: string;
  /** The per-deploy override image the serving release runs, when it differs from the saved image (w4/414). */
  servingImage?: string | null;
  /**
   * The service's authoritative Environment scope (w4/220). Three readings,
   * never collapsed: `undefined` = not selected / not yet resolved (list rows,
   * older fixtures), `null` = known workspace-scoped (no Environment), a string
   * = that Environment's id. Only the detail `server` query selects it.
   */
  environmentId?: string | null;
  /** The service's project, read the same three ways (w3-routine/234). */
  projectId?: string | null;
  /**
   * Private-network address sibling services connect to — "<slug>:<port>",
   * scheme-less (Render's Connect → Internal string; ADR041 D4, w9/m58).
   * Web and private services only; null otherwise or when not selected
   * (only the detail `server` query fetches it). A private service's header
   * shows it as its Service Address instead of a public-URL link.
   */
  internalAddress: string | null;
  createdAt: string | null;
  /** Authoritative last resource mutation time; absent on legacy list fixtures. */
  updatedAt?: string | null;
  /**
   * The Render region the service reads back (ADR128): compatibility
   * metadata, which the External URL warning still compares (w1/m699).
   */
  region?: string | null;
  /**
   * Where it runs (GraphQL `dataCenter`, ADR128), shown in place of Render's
   * region (w10/m1021); null when the API answers none.
   */
  dataCenter?: DataCenterRef | null;
  /** Copy-ready Render-compatible raw OpenSSH target, or null when unavailable. */
  sshAddress: string | null;
  replicas: number | null;
  /**
   * Live ready instance count for Deployment-backed services (includes
   * autoscaled pods; 0 when suspended/sleeping/unserved; null for static_site
   * and cron_job or when unselected on list rows). Distinct from manual
   * `replicas` (`spec.replicas`, w10/m802).
   */
  runningInstances?: number | null;
  revision: string | null;
  /** Render's plan spelling (e.g. "pro_plus"), or null for an untiered App. */
  plan: string | null;
  /**
   * Render's plan spelling for the tier the service's instances currently run
   * (App.RunningTier), distinct from saved `plan` during a save-only compute
   * plan change awaiting the next deploy (w2/m770).
   */
  runningPlan?: string | null;
  /**
   * Free-tier auto-sleep window in seconds (bex extension, `spec.idleTTLSeconds`);
   * 0 means the controller default. null when the wire result didn't select it
   * (the list query omits it — only the detail `server` query fetches it for the
   * Settings tab).
   */
  idleTTLSeconds: number | null;
  /**
   * Cron schedule (5-field crontab), only set for a `cron_job`; null otherwise.
   * Only the detail `server` query selects it.
   */
  schedule: string | null;
  /**
   * Overrides a `cron_job`'s default entrypoint (Render's cron "Command" field);
   * null for other types, or when the image's own command runs unmodified. Only
   * the detail `server` query selects it.
   */
  command: string | null;
  /**
   * When a `cron_job` last completed successfully (RFC3339, Render's
   * `cronJobDetails.lastSuccessfulRunAt`); null when it has never succeeded or
   * for other types. Only the detail `server` query selects it.
   */
  lastSuccessfulRunAt?: string | null;
  /**
   * A `cron_job`'s next scheduled fire time (RFC3339 UTC, a bex extension
   * computed from the schedule); null for a suspended/non-cron service or an
   * unparseable schedule. Only the detail `server` query selects it.
   */
  nextRunAt?: string | null;
  /**
   * A `cron_job`'s recent run history (newest first), only selected by the detail
   * `server` query. Empty for other types / when not selected.
   */
  runs: CronRunView[];
  /**
   * Build-from-git source (`spec.repo`/`spec.branch`); null for an image-backed
   * App. Only the detail `server` query selects these (w1/m18, w5/m13).
   */
  repo: string | null;
  branch: string | null;
  /**
   * Configured prebuilt image (`spec.image`), empty/null for a repo-backed App.
   * Optional so fixtures that predate the Source card (w5/m76) still satisfy the
   * type; the `server` detail query and `status.ts` always populate it.
   */
  imagePath?: string | null;
  /**
   * The build source this service builds from (w2/m254), null when it has its
   * own repo or image. Optional for fixtures, like imagePath.
   */
  buildSourceId?: string | null;
  /**
   * Subdirectory of `repo` this App builds from (`spec.rootDir`, Render's Root
   * Directory setting, w1/m18); null when unset (builds from the repo root).
   * Only the detail `server` query selects it.
   */
  rootDir: string | null;
  /** Render runtime selected for this service (docker or a native language). */
  runtime: string | null;
  /** Internal build strategy, used to recognize legacy Dockerfile-built Apps. */
  builder: string | null;
  /**
   * Render's Build Command (`spec.buildCommand`, w7/m41): the shell command that
   * produces build artifacts (e.g., npm run build). null/empty means the runtime
   * default. Only selected by the detail `server` query.
   */
  buildCommand: string | null;
  /** Native Start Command or Docker Command override. */
  startCommand: string | null;
  /** Dockerfile path relative to rootDir; empty means Dockerfile. */
  dockerfilePath: string | null;
  /**
   * Render's Docker Build Context Directory, relative to rootDir (w8/m128):
   * "." when unset on a Dockerfile build, empty for other builds. Only selected
   * by the detail `server` query.
   */
  dockerContext: string | null;
  /**
   * Stored private-registry credential bound to a prebuilt image or repository
   * Docker build. Empty/null means no explicit credential. Only selected by the
   * detail `server` query.
   */
  registryCredentialId: string | null;
  /**
   * Render's Build Filters (`spec.buildFilter`, w1/m34): repository-root-relative
   * glob patterns gating git-push auto-deploys. null when unset (every matching
   * push deploys) or not selected. Only the detail `server` query selects it.
   */
  buildFilter: BuildFilterView | null;
  /**
   * Whether a signed git push redeploys this App (`spec.autoDeploy`, w2/m9);
   * null when not selected (list query) or for an image-backed App.
   */
  autoDeploy: boolean | null;
  /**
   * Render's Auto-Deploy enum — off | commit | checksPass (w1/m181); null when
   * not selected (list query).
   */
  autoDeployTrigger: string | null;
  /**
   * Why a dashboard rollback ("rollback") or specific-commit deploy
   * ("manual_deploy") turned auto-deploy off, while that switch-off stands
   * (Render's `autoDeployDisabledReason`, w4/m992); null otherwise or when not
   * selected (list query).
   */
  autoDeployDisabledReason?: string | null;
  /**
   * The linked environment groups in PRECEDENCE order (w2/m94/t003): the order
   * the links were added, which is `spec.envFromSecrets` order. The operator
   * emits those Secrets as `envFrom` sources in this order and Kubernetes lets
   * the LAST source win a key collision, so the LAST id here is the group whose
   * value the service actually runs. Secret files follow the same rule.
   *
   * The workspace group list records links as an unordered set, so this is the
   * only thing that can order the Linked Environment Groups panel or say which
   * of two colliding groups wins. null on the list query, which does not
   * select it, and on an older API — both mean "unknown", never "none".
   */
  linkedEnvGroupIds?: string[] | null;
  /**
   * How a push to the tracked branch can actually REACH bex for this specific
   * repo (w6/m99): "github_app" | "manual_webhook" | "unavailable" | "none" | "unknown" —
   * what the autoDeploy on/off setting above cannot express. null on the list
   * query, which does not select it, and on an older API.
   */
  pushDeliveryMethod?: string | null;
  /**
   * bex's GitHub app connected this service's repository and can no longer
   * read it: the repository moved to an account the app is not installed on,
   * or its grant was revoked, so no push reaches bex (w10/m490). Settings →
   * Source warns on it. null on the list query and on an older API.
   */
  repoAccessLost?: boolean | null;
  /**
   * Deploy-failure notification override (`spec.notifyOnFail`, w4/m21, Render's
   * exact field name/enum — docs/render-artifacts/notify-on-fail.md):
   * "default" | "notify" | "ignore". null when not selected (list query);
   * bex-api reports empty as "default", never a bare empty string.
   */
  notifyOnFail: string | null;
  /** Render's service notification override: default | none | failure | all. */
  notificationsToSend: string | null;
  /**
   * HTTP path the health probes (readiness + liveness, w7/m81) GET
   * (`spec.healthCheckPath`, w1/m23/t001); null/empty selects the TCP default
   * — the platform checks only that the process is listening (w7/m80). Only
   * applies to web_service and private_service; null when not selected (list query).
   */
  healthCheckPath: string | null;
  /**
   * The container port bex routes to and injects as `$PORT` (`spec.port`,
   * w4/m121). Only web_service and private_service bind one — the backend
   * reports 0/absent for background_worker, cron_job and static_site, and
   * refuses a write to them — so this is null for those types and null when
   * not selected (list query). Optional like `updatedAt`: the projection
   * always sets it, but older list fixtures predate the field.
   */
  port?: number | null;
  /**
   * The port the Settings row shows (w4/433): an image-port service's
   * configured primary, which `port` publishes only once promoted. Null when
   * not selected.
   */
  configuredPort?: number | null;
  /**
   * Every TCP port the service's stable hostname serves (Render's
   * `serviceDetails.openPorts`, w6/m148). null for the types without a network
   * address (and when not selected); `[port]` for a configured-port service;
   * the image's declared TCP ports for an image-port private service, where
   * `port` is the primary — and Render's default `[10000]` (or the service's
   * own port) until its image is read (w9/104).
   * Optional like `port`: fixtures that predate the field read as unknown.
   */
  openPorts?: ServerPortView[] | null;
  /**
   * The service's ports come from its image (an image-port private service, or
   * a web service created without a port, w4/m243 t010). Optional: the list
   * query does not select it.
   */
  imagePorts?: boolean;
  /**
   * An image-port service whose port is set (bex-api's configured modes), so
   * Settings can clear it (w4/m323). Optional: not every query selects it.
   */
  portConfigured?: boolean;
  /**
   * `configuredPort` is the listener bex detected, not a saved port: the
   * service names no port and sets no PORT, which stays 10000 (w8/338).
   * Optional: not every query selects it.
   */
  portDetected?: boolean;
  /**
   * Seconds Kubernetes waits after SIGTERM before SIGKILL (1-300; default 30).
   * Only web/private/background-worker services expose this setting.
   */
  maxShutdownDelaySeconds: number | null;
  /**
   * The service has a persistent disk, so it keeps the 30-second shutdown
   * delay (w6/m548). Optional: only the by-id read selects the disk.
   */
  hasDisk?: boolean;
  /**
   * The persistent disk's size in GB, which the Metrics page's Disk Usage
   * chart reads beside its title (w6/m870); null without a disk. Optional:
   * only the by-id read selects the disk.
   */
  diskSizeGB?: number | null;
  /**
   * Render's Pre-Deploy Command (`spec.preDeployCommand`, w1/m33): a command run
   * to completion against the new image before it serves traffic (typically a DB
   * migration). null/empty means no pre-deploy step; null when not selected (list
   * query). Read/written by the Settings → Build & Deploy section.
   */
  preDeployCommand: string | null;
  /**
   * Render's renderSubdomainPolicy (`spec.subdomainPolicy`, w7/m31):
   * "enabled" (default, platform subdomain active) | "disabled" (platform host
   * dropped; only custom domains serve). null when not selected (list query).
   */
  renderSubdomainPolicy: string | null;
  /**
   * Built output directory a `static_site` serves (`spec.publishPath`, Render's
   * Publish Directory); null for other types / when not selected. Only the detail
   * `server` query selects it.
   */
  publishPath: string | null;
  /**
   * A `static_site`'s ordered redirect/rewrite rules (`spec.routes`, Render's
   * /routes); empty for other types / when not selected.
   */
  routes: StaticRouteView[];
  /**
   * A `static_site`'s custom response-header rules (`spec.headers`, Render's
   * /headers); empty for other types / when not selected.
   */
  headers: StaticHeaderView[];
  /**
   * Render's inbound CIDR allowlist for `web_service` and `static_site`
   * (`spec.ipAllowList`, w7/m32). Empty means every public request is refused; an
   * unrestricted service reads the allow-all rule (w8/m157).
   * null when not selected (list query omits it); only the detail `server`
   * query fetches it for the Networking section.
   */
  ipAllowList: Array<string | null> | null;
  /** Description-preserving form used by the Settings Networking editor. */
  ipAllowListEntries: Array<{
    cidrBlock: string;
    description: string | null;
  } | null> | null;
  /**
   * Cloudflare-proxied custom domains on which the allowlist sees
   * Cloudflare's address instead of the client's (w1/m171, bex extension).
   * null when not selected or not computed (only the detail `server` query
   * and the allowlist save return it).
   */
  ipAllowListProxiedDomains?: string[] | null;
  /**
   * Shared egress IPs (`Service.outboundIps`, w8/010). null when not selected
   * (list query); detail `server` query returns `{type, ips}` (always shared).
   */
  outboundIps: { type: string; ips: string[] } | null;
  /**
   * Render's maintenanceMode object (`spec.maintenanceMode`, w1/m37): takes a
   * web_service offline behind an interstitial page without suspending it.
   * null when not selected (list query); the detail `server` query always
   * selects a concrete object (bex-api reports the zero value
   * `{enabled: false, uri: ""}` even when never configured).
   */
  maintenanceMode: MaintenanceModeView | null;
  /**
   * The Blueprint that manages this service (`spec` / `app.bex.co/blueprint`
   * label, w3/m721), or null when unmanaged.
   */
  blueprintId?: string | null;
  /**
   * Render's edge cache profile (`serviceDetails.cache.profile`): "no-cache",
   * "origin-controlled" or "origin-controlled-all" on a web_service (judged on
   * the running plan), null on any other type or when not selected (only the
   * detail `server` query selects it).
   */
  cacheProfile?: string | null;
  /**
   * Saved edge cache profile judged on the saved plan (`spec.tier`), so
   * Settings keeps a saved profile visible while a Free-running service awaits
   * a paid-plan deploy (w2/m770).
   */
  savedCacheProfile?: string | null;
}

/** Render's `serverPort`: one open port and its protocol (always "TCP" today). */
export interface ServerPortView {
  port: number;
  protocol: string;
}

/**
 * Render's maintenanceMode object (`spec.maintenanceMode`, w1/m37):
 * `enabled` takes the service offline behind an interstitial page; `uri` is
 * an optional absolute http(s) URL to a custom page (empty uses bex's
 * default page).
 */
export interface MaintenanceModeView {
  enabled: boolean;
  uri: string;
}

export interface MaintenanceModeView {
  enabled: boolean;
  /** Empty selects the platform's default 503 maintenance page. */
  uri: string;
}

/**
 * Render's Build Filters object (`spec.buildFilter`): the glob patterns gating
 * git-push auto-deploys. `paths` are include globs (empty = every path);
 * `ignoredPaths` are exclude globs (ignored wins over included).
 */
export interface BuildFilterView {
  paths: string[];
  ignoredPaths: string[];
}

/** One redirect/rewrite rule for a static_site (Render's route shape). */
export interface StaticRouteView {
  /** Server-minted canonical rule id (`rte-…`), absent on unsaved draft rows. */
  id?: string;
  /** 0-based top-down evaluation priority from the server, absent on unsaved draft rows. */
  priority?: number;
  /** "redirect" (301 to destination) or "rewrite" (serve destination, 200). */
  type: string;
  /** Request path pattern to match, e.g. "/old" or "/app/*". */
  source: string;
  /** Target path, e.g. "/new" or "/index.html". */
  destination: string;
}

/** One custom response-header rule for a static_site (Render's header shape). */
export interface StaticHeaderView {
  /** Server-minted canonical rule id (`hdr-…`), absent on unsaved draft rows. */
  id?: string;
  /** Request path pattern the header applies to, e.g. "/*". */
  path: string;
  name: string;
  value: string;
}

/** One execution of a `cron_job` — the Render cron-run shape bex-api projects. */
export interface CronRunView {
  /** Stable, opaque crr- id. */
  id: string;
  /** RFC3339 start time, or null if it hasn't started. */
  startedAt: string | null;
  /** RFC3339 completion/failure time, or null while running. */
  finishedAt: string | null;
  /** Render run outcome — pending | successful | unsuccessful | canceled. */
  status: string;
  /** Email of the user who triggered the run; null for a scheduled run (w4/631). */
  triggeredBy?: string | null;
  /** Email of the user who canceled the run; null unless one did. */
  canceledBy?: string | null;
}

/** The lifecycle verbs the row exposes, named after bex-api's Render mutations. */
export type LifecycleAction = "suspend" | "resume" | "restart";

/** A resolved service-type key (i18n label) + the badge variant it renders as. */
export type ServiceTypeKey =
  "web" | "private" | "worker" | "cron" | "static" | "unknown";

/**
 * One env-var key on a sensitive-config list. Values are fetched individually
 * only when the user asks to reveal them; the wire id equals the key.
 */
export interface EnvVarKey {
  id: string;
  key: string;
  /**
   * `MANAGED_BY_BLUEPRINT` for a variable the service's `render.yaml`
   * declares with a value (w4/m120): editable like any other, and the next
   * Blueprint sync writes the file's value back (w4/m741). Empty, null or
   * absent for an ordinary variable.
   */
  managedBy?: string | null;
}

/**
 * `core.ManagedByBlueprint` on the wire: the service's `render.yaml` declares
 * this variable with a value, which the next Blueprint sync writes back.
 */
export const MANAGED_BY_BLUEPRINT = "blueprint";

/** True for a variable the service's Blueprint declares with a value. */
export function isManifestManaged(
  managedBy: string | null | undefined,
): boolean {
  return managedBy === MANAGED_BY_BLUEPRINT;
}

/**
 * One secret-file name on a sensitive-config list. Contents are fetched
 * individually only when the user asks to reveal them; the wire id equals the
 * name.
 */
export interface SecretFileName {
  id: string;
  name: string;
}

/**
 * One custom domain on a service's Settings tab (Render dashboard shape). bex-api
 * uses the hostname as the opaque id (id === name), so this view carries just the
 * name. The booleans are derived from bex-api's string status fields
 * (verificationStatus / certificateStatus / serverStatus) so the UI never
 * re-encodes them:
 * - `dnsVerified` — the traffic DNS record points at the service (Render's
 *   "Verified" column).
 * - `certificateVerified` — the TLS certificate has been issued for the host
 *   (Render's "Certificate Issued").
 */
/** The DNS record the tenant creates to point a custom domain at the service. */
export interface DnsRecordView {
  /** "CNAME" (subdomain) or "ALIAS" (apex). */
  type: string;
  /** The record host to create: the subdomain label(s), or "@" for apex. */
  name: string;
  /** The target the record points to: the app's platform host <app>.<base-domain>. */
  value: string;
}

export interface CustomDomainView {
  /** The FQDN — also bex-api's opaque id for the domain. */
  name: string;
  /** "apex" or "subdomain" — drives the apex vs subdomain DNS guidance. */
  domainType: string;
  /** Traffic DNS points at this service (Render's verification); false means not routed yet. */
  dnsVerified: boolean;
  /**
   * Plain-language DNS conflict reason when traffic-DNS verification rejected
   * conflicting AAAA or extra A records (w22/m831). Null once verified or when
   * DNS is simply unpointed.
   */
  verificationReason: string | null;
  /** TLS certificate issued after DNS verification. */
  certificateVerified: boolean;
  /** Canonical host when this auto-paired sibling redirects; null when served directly. */
  redirectForName: string | null;
  /**
   * cert-manager's own explanation of why TLS issuance is stuck — e.g. an HTTP-01
   * challenge answering 404 behind a proxied apex. Null once the certificate is
   * issued, and null whenever the platform cannot read the ACME state.
   */
  certificateReason: string | null;
  /** The DNS record to create; null if the backend couldn't derive the target. */
  dnsRecord: DnsRecordView | null;
  /**
   * A wildcard domain's second record, the `_acme-challenge` CNAME its TLS
   * certificate is issued through (w4/m326); null for a concrete host.
   * Optional here; the hook always sets it.
   */
  challengeRecord?: DnsRecordView | null;
  /**
   * An apex domain's A-record fallback: the one committed edge address,
   * bex's load balancer IP, as Render's is 216.24.57.1 (ADR005, w4/740).
   * Empty for subdomains and when the installation commits no address; the
   * setup guidance then names only the ALIAS record. Optional here; the hook
   * always sets it.
   */
  edgeAddresses?: string[];
}

/**
 * Finds the other half of an active auto-pair redirect. The backend-projected
 * redirectForName is authoritative: two explicitly claimed www/apex hosts are
 * both served directly and therefore are not presented as an auto-pair.
 */
export function pairedSibling(
  domain: CustomDomainView,
  domains: CustomDomainView[],
): CustomDomainView | null {
  if (domain.redirectForName) {
    return domains.find((d) => d.name === domain.redirectForName) ?? null;
  }
  return domains.find((d) => d.redirectForName === domain.name) ?? null;
}

/** A resolved status key (i18n label) + the badge variant it renders as. */
export type ServiceStatusKey =
  | "running"
  | "suspended"
  // "sleeping" = auto-hibernated free-tier App (phase Hibernated && not
  // manually suspended). Distinct from "suspended" so the UI can explain
  // "wakes on the next request" — a deliberate bex divergence from Render,
  // which keeps spun-down free services showing as live.
  | "sleeping"
  | "pending"
  | "building"
  | "deploying"
  // "canceled" = the user stopped the release that was rolling and no earlier
  // one ever succeeded. Deliberately not folded into "failed" — see PHASE_STATUS
  // in lib/status.ts (w6/m52).
  | "canceled"
  // "deleting" = the service's deletion has been accepted and its finalizer is
  // tearing it down. By-id reads return not-found the instant deletion is
  // accepted (w3/m81), so the dashboard normally redirects rather than showing
  // this — it exists so a service ever observed mid-teardown reads honestly
  // (a muted "Deleting" badge, no dead URL) instead of the generic "Unknown".
  | "deleting"
  | "failed"
  | "unknown";

export type ServiceBadgeVariant =
  "default" | "secondary" | "outline" | "destructive";

export interface ServiceStatus {
  key: ServiceStatusKey;
  variant: ServiceBadgeVariant;
}

export interface ServiceStats {
  total: number;
  running: number;
  suspended: number;
}
