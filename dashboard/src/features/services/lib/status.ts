import { toDataCenterRef } from "@/common/lib/data-center";
import { autoSleepEligible } from "@/features/services/lib/auto-sleep";
import { runningPlanOf } from "@/features/services/lib/instance-type";
import type { ServicesQuery, ServerQuery } from "@/graphql/definitions";
import type {
  ServiceView,
  ServiceStatus,
  ServiceStats,
  CronRunView,
  StaticRouteView,
  StaticHeaderView,
  BuildFilterView,
  MaintenanceModeView,
  ServerPortView,
} from "@/features/services/types";

// Render's `suspended` is a string enum, NOT a boolean: "suspended" means the
// App is parked, "not_suspended" means it's live (backend/internal/api/render.go).
export const SUSPENDED = "suspended";

/**
 * A single service item as it comes off the `services` query (fields
 * nullable). The database admin apps' service read leaves out auto-deploy
 * settings, build source attribution, the last deploy time, the project, the
 * count of ready instances, and whether a deploy applies the saved changes.
 */
type ServiceNode = Omit<
  NonNullable<NonNullable<ServicesQuery["services"]>[number]>,
  | "autoDeploy"
  | "buildSourceId"
  | "imagePath"
  | "lastDeployedAt"
  | "projectId"
  | "runningInstances"
  | "runningPlan"
  | "undeployedChangesApplying"
> & {
  autoDeploy?: boolean | null;
  buildSourceId?: string | null;
  imagePath?: string | null;
  lastDeployedAt?: string | null;
  runningInstances?: number | null;
  runningPlan?: string | null;
  undeployedChangesApplying?: boolean | null;
};
/** The single-service node from the detail `server` query — carries schedule/runs. */
type ServerNode = NonNullable<ServerQuery["server"]>;

/** True when Render's string enum marks the App as suspended. */
export function isSuspended(suspended: string | null): boolean {
  return suspended === SUSPENDED;
}

type Suspenders = readonly (string | null)[] | null | undefined;

/** Billing is one of the holders of a service's or datastore's suspension. */
export function heldByBilling(suspenders: Suspenders): boolean {
  return (suspenders ?? []).includes("billing");
}

/** Who holds its suspension, from Render's `suspenders`: bex lists every
 *  holder of "billing", "user" and "stuck_crashlooping" (`core.SuspendersFor`,
 *  w5/m776), and for "billing" which allowance in `billingSuspension`
 *  (w3/125). */
function suspendedBy(
  suspenders: Suspenders,
  billingSuspension: string | null | undefined,
): Pick<
  ServiceView,
  | "manuallySuspended"
  | "billingSuspended"
  | "billingSuspension"
  | "crashLoopSuspended"
> {
  const by = suspenders ?? [];
  return {
    manuallySuspended: by.includes("user"),
    billingSuspended: heldByBilling(by),
    billingSuspension: billingSuspension ?? null,
    crashLoopSuspended: by.includes("stuck_crashlooping"),
  };
}

/**
 * Which of Render's banners a suspended service's header shows, by who
 * suspended it (w3/107, w3/125):
 *
 * - `bandwidth`: included bandwidth used without a payment method, Render's
 *   Monthly Quota Exceeded ("Service suspended by Render" and the Hobby
 *   bandwidth, no action);
 * - `freeUsage`: spent Free instance hours, its Free Tier Usage Exceeded
 *   ("Free usage limit reached" and Upgrade compute plan);
 * - `highEgress`: a Free web service's high service-initiated traffic, its
 *   Free Tier High Egress ("Service suspended" and Upgrade compute plan,
 *   w5/m777);
 * - `byPlatform`: a billing suspension whose allowance the answer does not
 *   name, its platform fallback "Suspended by Render";
 * - `crashLoop`: its Stuck Crashlooping (the logs message, View Service Logs
 *   and Resume);
 * - `byYou` / `manual`: its owner's, "Suspended by you" in a Hobby workspace
 *   (Render's `tier === TIER1`, w3/m643) and "Manually suspended" on every
 *   other plan;
 * - `unknown`: no suspender known, Render's "Suspended".
 *
 * The suspenders are checked in the order Render's `Lr` checks them.
 */
export type SuspendedNoticeKind =
  | "bandwidth"
  | "freeUsage"
  | "highEgress"
  | "byPlatform"
  | "crashLoop"
  | "byYou"
  | "manual"
  | "unknown";

export function suspendedNoticeKind(
  s: Pick<
    ServiceView,
    | "manuallySuspended"
    | "billingSuspended"
    | "billingSuspension"
    | "crashLoopSuspended"
  >,
  plan: string | null | undefined,
): SuspendedNoticeKind {
  if (s.billingSuspended) {
    if (s.billingSuspension === "monthly_quota_exceeded") return "bandwidth";
    if (s.billingSuspension === "free_tier_usage_exceeded") return "freeUsage";
    if (s.billingSuspension === "free_tier_high_egress") return "highEgress";
    return "byPlatform";
  }
  if (s.crashLoopSuspended) return "crashLoop";
  if (s.manuallySuspended) return plan === "hobby" ? "byYou" : "manual";
  return "unknown";
}

/** The notice's kind from a cached read's raw `suspenders` and
 *  `billingSuspension`. */
export function suspendedNoticeKindFor(
  suspenders: Suspenders,
  billingSuspension: string | null | undefined,
  plan: string | null | undefined,
): SuspendedNoticeKind {
  return suspendedNoticeKind(suspendedBy(suspenders, billingSuspension), plan);
}

type SuspensionHolders = Pick<
  ServiceView,
  "suspended" | "manuallySuspended" | "billingSuspended" | "crashLoopSuspended"
>;

/**
 * A user holds the service's suspension, so Resume may act on it: Render's
 * `suspenders` include `User` (or the legacy `Suspended`). bex lists `user`,
 * or names no holder for a legacy owner's suspension (w5/m776). A service
 * only the platform holds, for billing or a crash loop, is not one.
 */
export function userSuspended(s: SuspensionHolders): boolean {
  return (
    s.suspended &&
    (!!s.manuallySuspended || !(s.billingSuspended || s.crashLoopSuspended))
  );
}

/**
 * A platform hold Render will not act past: its row menu disables Suspend
 * and Resume, and Settings draws neither (w1/294), while a billing hold (Billing, Monthly
 * Quota Exceeded, Free Tier Usage Exceeded, Free Tier High Egress) holds the
 * service with no crash loop beside it, and offers them again once one is
 * (w5/206). A Postgres database's and a Key Value instance's Info draws
 * neither under the same hold (w1/305). A database suspended because its
 * storage was full (`admin`) is not locked: its owner resumes it to add
 * storage (ADR009).
 */
export function platformLocked(
  s: Pick<SuspensionHolders, "billingSuspended" | "crashLoopSuspended">,
): boolean {
  return !!s.billingSuspended && !s.crashLoopSuspended;
}

/**
 * Map a wire `Service` onto the normalized ServiceView the UI renders. Accepts
 * either the list node or the detail (`server`) node — only the latter selects
 * `schedule`/`runs`, so those are read defensively (list rows leave them empty).
 */
// eslint-disable-next-line complexity -- a flat field-by-field projection with no control flow: the score is its ?? defaults and ternaries, and a split would only extract single-use helpers
export function toServiceView(s: ServiceNode | ServerNode): ServiceView {
  const name = s.name ?? s.id ?? "";
  const displayName = s.displayName?.trim() || null;
  return {
    id: s.id ?? "",
    name: displayName ?? name,
    slug: "slug" in s ? (s.slug ?? null) : null,
    immutableName: "immutableName" in s ? (s.immutableName ?? null) : null,
    displayName,
    type: s.type ?? "web_service",
    suspended: isSuspended(s.suspended),
    ...suspendedBy(s.suspenders, s.billingSuspension),
    phase: s.phase ?? "",
    url: s.url ?? null,
    internalAddress: "internalAddress" in s ? s.internalAddress || null : null,
    undeployedChanges:
      "undeployedChanges" in s ? s.undeployedChanges === true : undefined,
    undeployedChangesApplying:
      "undeployedChangesApplying" in s
        ? s.undeployedChangesApplying === true
        : undefined,
    undeployedChangesReason:
      "undeployedChangesReason" in s
        ? (s.undeployedChangesReason ?? undefined)
        : undefined,
    servingImage: "servingImage" in s ? (s.servingImage ?? null) : null,
    // Absent selection stays undefined (unresolved), never null (workspace).
    environmentId: "environmentId" in s ? (s.environmentId ?? null) : undefined,
    projectId: "projectId" in s ? (s.projectId ?? null) : undefined,
    createdAt: s.createdAt ?? null,
    updatedAt: "updatedAt" in s ? (s.updatedAt ?? null) : null,
    lastDeployedAt: "lastDeployedAt" in s ? (s.lastDeployedAt ?? null) : null,
    region: "region" in s ? s.region || null : null,
    dataCenter: toDataCenterRef(s.dataCenter),
    sshAddress: "sshAddress" in s ? (s.sshAddress ?? null) : null,
    replicas: s.replicas ?? null,
    runningInstances:
      "runningInstances" in s ? (s.runningInstances ?? null) : null,
    revision: s.revision ?? null,
    plan: s.plan ?? null,
    runningPlan: "runningPlan" in s ? s.runningPlan || null : null,
    schedule: "schedule" in s ? (s.schedule ?? null) : null,
    command: "command" in s ? (s.command ?? null) : null,
    lastSuccessfulRunAt:
      "lastSuccessfulRunAt" in s ? (s.lastSuccessfulRunAt ?? null) : null,
    nextRunAt: "nextRunAt" in s ? (s.nextRunAt ?? null) : null,
    runs: "runs" in s ? toCronRuns(s.runs) : [],
    repo: "repo" in s ? (s.repo ?? null) : null,
    branch: "branch" in s ? (s.branch ?? null) : null,
    imagePath: "imagePath" in s ? (s.imagePath ?? null) : null,
    buildSourceId: "buildSourceId" in s ? (s.buildSourceId ?? null) : null,
    rootDir: "rootDir" in s ? (s.rootDir ?? null) : null,
    runtime: "runtime" in s ? (s.runtime ?? null) : null,
    builder: "builder" in s ? (s.builder ?? null) : null,
    buildCommand: "buildCommand" in s ? (s.buildCommand ?? null) : null,
    startCommand: "startCommand" in s ? (s.startCommand ?? null) : null,
    dockerfilePath: "dockerfilePath" in s ? (s.dockerfilePath ?? null) : null,
    dockerContext: "dockerContext" in s ? (s.dockerContext ?? null) : null,
    registryCredentialId:
      "registryCredentialId" in s ? (s.registryCredentialId ?? null) : null,
    blueprintId: "blueprintId" in s ? s.blueprintId || null : null,
    buildFilter: "buildFilter" in s ? toBuildFilter(s.buildFilter) : null,
    autoDeploy: "autoDeploy" in s ? (s.autoDeploy ?? null) : null,
    autoDeployTrigger:
      "autoDeployTrigger" in s ? (s.autoDeployTrigger ?? null) : null,
    autoDeployDisabledReason:
      "autoDeployDisabledReason" in s
        ? (s.autoDeployDisabledReason ?? null)
        : null,
    isGithubRepoEmpty: "isGithubRepoEmpty" in s && s.isGithubRepoEmpty === true,
    linkedEnvGroupIds:
      "linkedEnvGroupIds" in s
        ? ((s.linkedEnvGroupIds ?? []).filter(
            (id): id is string => typeof id === "string" && id !== "",
          ) satisfies string[])
        : null,
    pushDeliveryMethod:
      "pushDeliveryMethod" in s ? (s.pushDeliveryMethod ?? null) : null,
    repoAccessLost: "repoAccessLost" in s ? (s.repoAccessLost ?? null) : null,
    notifyOnFail: "notifyOnFail" in s ? (s.notifyOnFail ?? null) : null,
    notificationsToSend:
      "notificationsToSend" in s ? (s.notificationsToSend ?? null) : null,
    renderSubdomainPolicy:
      "renderSubdomainPolicy" in s ? (s.renderSubdomainPolicy ?? null) : null,
    healthCheckPath:
      "healthCheckPath" in s ? (s.healthCheckPath ?? null) : null,
    // 0 is the backend's "this type binds no port" reading, not a real port —
    // project it to null so no address ever shows a bogus 0.
    port: "port" in s ? s.port || null : null,
    openPorts: "openPorts" in s ? toOpenPorts(s.openPorts) : null,
    hasDisk: "disk" in s ? s.disk != null : undefined,
    diskSizeGB: "disk" in s ? (s.disk?.sizeGB ?? null) : undefined,
    preDeployCommand:
      "preDeployCommand" in s ? (s.preDeployCommand ?? null) : null,
    publishPath: "publishPath" in s ? (s.publishPath ?? null) : null,
    ipAllowList: "ipAllowList" in s ? (s.ipAllowList ?? null) : null,
    ipAllowListEntries:
      "ipAllowListEntries" in s ? (s.ipAllowListEntries ?? null) : null,
    ipAllowListProxiedDomains:
      "ipAllowListProxiedDomains" in s
        ? (s.ipAllowListProxiedDomains ?? null)
        : null,
    outboundIps: "outboundIps" in s ? toOutboundIps(s.outboundIps) : null,
    routes: "routes" in s ? toStaticRoutes(s.routes) : [],
    headers: "headers" in s ? toStaticHeaders(s.headers) : [],
    maintenanceMode:
      "maintenanceMode" in s ? toMaintenanceMode(s.maintenanceMode) : null,
    // bex-api reports "" for a type with no edge cache; keep that as null.
    cacheProfile: "cacheProfile" in s ? s.cacheProfile || null : null,
    savedCacheProfile:
      "savedCacheProfile" in s ? s.savedCacheProfile || null : null,
  };
}

/**
 * Project the detail query's `openPorts` onto ServerPortView[], keeping null
 * (no network address) distinct from a list. A hole or a 0 is dropped rather
 * than shown as a port nothing listens on.
 */
function toOpenPorts(
  ports: ServerNode["openPorts"] | undefined,
): ServerPortView[] | null {
  if (ports == null) return null;
  return ports.flatMap((p) =>
    p.port != null && p.port > 0
      ? [{ port: p.port, protocol: p.protocol || "TCP" }]
      : [],
  );
}

function toOutboundIps(
  o: ServerNode["outboundIps"] | null | undefined,
): { type: string; ips: string[] } | null {
  if (!o) return null;
  return {
    type: o.type ?? "shared",
    ips: (o.ips ?? []).filter((ip): ip is string => !!ip),
  };
}

/**
 * Project the detail query's `maintenanceMode` object onto MaintenanceModeView.
 * bex-api always reports a concrete object (never null); this stays nil-safe
 * so a still-nullable wire field (schema drift, a stale cached response) falls
 * back to disabled rather than throwing.
 */
function toMaintenanceMode(
  m: ServerNode["maintenanceMode"],
): MaintenanceModeView {
  return { enabled: m?.enabled ?? false, uri: m?.uri ?? "" };
}

/** Project the detail query's nullable `routes` array onto StaticRouteView[]. */
function toStaticRoutes(routes: ServerNode["routes"]): StaticRouteView[] {
  return (routes ?? [])
    .filter((r): r is NonNullable<typeof r> => r != null)
    .map((r) => ({
      ...(r.id ? { id: r.id } : {}),
      ...(typeof r.priority === "number" ? { priority: r.priority } : {}),
      type: r.type ?? "",
      source: r.source ?? "",
      destination: r.destination ?? "",
    }));
}

/** Project the detail query's nullable `headers` array onto StaticHeaderView[]. */
function toStaticHeaders(headers: ServerNode["headers"]): StaticHeaderView[] {
  return (headers ?? [])
    .filter((h): h is NonNullable<typeof h> => h != null)
    .map((h) => ({
      ...(h.id ? { id: h.id } : {}),
      path: h.path ?? "",
      name: h.name ?? "",
      value: h.value ?? "",
    }));
}

/**
 * Project the detail query's nullable `buildFilter` object onto BuildFilterView.
 * null (unset) stays null; a present object's arrays are read defensively so a
 * filter carrying only one list still yields a well-formed view.
 */
function toBuildFilter(
  buildFilter: ServerNode["buildFilter"],
): BuildFilterView | null {
  if (!buildFilter) return null;
  return {
    paths: (buildFilter.paths ?? []).filter((p): p is string => p != null),
    ignoredPaths: (buildFilter.ignoredPaths ?? []).filter(
      (p): p is string => p != null,
    ),
  };
}

/** Project the detail query's nullable `runs` array onto CronRunView[]. */
function toCronRuns(runs: ServerNode["runs"]): CronRunView[] {
  return (runs ?? [])
    .filter((r): r is NonNullable<typeof r> => r != null)
    .map((r) => ({
      id: r.id ?? r.name ?? "",
      startedAt: r.startedAt || null,
      finishedAt: r.finishedAt || null,
      status: r.status ?? "",
    }));
}

/**
 * Map the nullable `services` query result onto the normalized view list —
 * the list-level projection (drop null holes, map each node), sealed here next
 * to `toServiceView` so `useServices` stays thin (mirrors logs' `toLogLines`).
 */
export function toServiceViews(
  nodes: ServicesQuery["services"] | undefined,
): ServiceView[] {
  return (nodes ?? []).filter((s) => s != null).map(toServiceView);
}

const PENDING: ServiceStatus = { key: "pending", variant: "outline" };

// Each operator phase maps to a status key + badge variant. Keyed on the
// lower-cased phase so a change in the operator's casing can't silently fall
// through to "unknown".
const PHASE_STATUS: Record<string, ServiceStatus> = {
  // No phase yet: the operator has not finished its first reconcile of a
  // service just created. That is the start of its first deploy, as
  // CONVERGING_PHASES already counts it — never the alarming "Unknown"
  // (w4/530).
  "": PENDING,
  running: { key: "running", variant: "default" },
  deploying: { key: "deploying", variant: "outline" },
  building: { key: "building", variant: "outline" },
  pending: PENDING,
  // deriveStatus admits Hibernated here only for an eligible free web service
  // that no deploy is waking; it handles explicit suspension and ineligible
  // service types first.
  hibernated: { key: "sleeping", variant: "secondary" },
  // Phase Canceled means the user stopped the release that was rolling before
  // any release had ever succeeded — so there is nothing running, but nothing
  // failed either. Non-destructive on purpose (w6/m52): the red "Failed" badge
  // it used to share told the user their own Cancel had broken something.
  canceled: { key: "canceled", variant: "secondary" },
  // Phase Deleting means the delete was accepted and the finalizer is tearing
  // the service down. By-id reads 404 the moment deletion is accepted (w3/m81),
  // so the dashboard normally redirects on the not-found rather than reaching
  // this — it keeps a mid-teardown service reading honestly (muted "Deleting",
  // not the generic red-herring "Unknown") for any transient window it is seen.
  deleting: { key: "deleting", variant: "secondary" },
  failed: { key: "failed", variant: "destructive" },
};

/** What deriveStatus reads of a service. */
export type ServiceStatusSource = Pick<
  ServiceView,
  | "suspended"
  | "phase"
  | "type"
  | "plan"
  | "runningPlan"
  | "undeployedChangesApplying"
>;

/**
 * Resolve a service's display status. Suspension wins over phase — a suspended
 * App scales to 0 and reports phase Hibernated, but "suspended" is the state the
 * operator asked for and the one the user acts on, so it's what the badge shows.
 */
export function deriveStatus(s: ServiceStatusSource): ServiceStatus {
  if (s.suspended) return { key: "suspended", variant: "secondary" };
  const phase = s.phase.toLowerCase();
  // Only a free public web service can be an activator-backed sleeper: one
  // whose instances run Free (w5/m928). For all other services Hibernated is a
  // manual-resume transition or stale state, so promising "wakes on the next
  // request" would be false. So would it be while a deploy carries saved
  // changes: that deploy starts the instances itself, and the phase only waits
  // for the operator to begin it (w3-routine/283).
  if (
    phase === "hibernated" &&
    (s.undeployedChangesApplying ||
      !autoSleepEligible(s.type, runningPlanOf(s)))
  )
    return PENDING;
  const status = PHASE_STATUS[phase];
  if (status) return status;
  return { key: "unknown", variant: "outline" };
}

/**
 * True while the service is mid-transition — the operator is building a release
 * or rolling one out, so its phase will change again shortly without anyone
 * touching the page. The detail header polls on this (w6/m46 t005): nothing in
 * the client re-reads `server(id)` when a deploy closes server-side, because
 * that fires no local mutation to hang a refetch off (w6/m45 t003 fixed only
 * the Cancel/Rollback BUTTON, which has one). An empty phase counts — a first
 * reconcile that has not landed is the start of the same transition.
 *
 * Deliberately keyed on the raw phase rather than on `deriveStatus`'s key, the
 * way the databases/keyvalue siblings are: `deriveStatus` folds an ineligible
 * Hibernated service into "pending", but that display fallback is not proof the
 * operator is actively converging and must not create an endless poll loop.
 */
export function isConvergingPhase(s: Pick<ServiceView, "phase">): boolean {
  return CONVERGING_PHASES.has(s.phase.toLowerCase());
}

// The App phases that are still moving, in the same lower-cased vocabulary
// PHASE_STATUS above is keyed on. "deleting" is included so a service observed
// mid-teardown keeps polling until the by-id read resolves to not-found (w3/m81)
// — which fires the detail route's redirect — instead of freezing on a stale
// cached row the way the m81 fixture did for 2+ hours.
const CONVERGING_PHASES = new Set([
  "",
  "pending",
  "building",
  "deploying",
  "deleting",
]);

/**
 * True when an eligible free public web App is auto-sleeping rather than
 * manually suspended — the state that gets the "wakes on the next request" hint.
 */
export function isSleeping(s: ServiceStatusSource): boolean {
  return deriveStatus(s).key === "sleeping";
}

/**
 * True once any release of the service has gone live. The operator sets the
 * active revision only when a release serves and never clears it, so an empty
 * one means nothing has served yet: the first deploy failed or is still
 * running (w4/547, w4/548).
 */
export function hasServed(s: Pick<ServiceView, "revision">): boolean {
  return Boolean(s.revision);
}

/**
 * False while the service is parked at zero instances: suspended, or asleep
 * (phase Hibernated). A read of its current pods, such as the limit read, is
 * then empty without saying anything about the service (w5/m125).
 */
export function runsInstances(
  s: Pick<ServiceView, "suspended" | "phase">,
): boolean {
  return !s.suspended && s.phase.toLowerCase() !== "hibernated";
}

/**
 * runsInstances over a service's raw fields (`suspended` as Render's enum), as
 * a cache or the layout's loader holds them, for a loading frame that draws
 * what only a running service shows (w3/124). Null while its phase is unknown.
 */
export function rawRunsInstances(
  s: { suspended?: string | null; phase?: string | null } | null | undefined,
): boolean | null {
  if (s?.phase == null) return null;
  return runsInstances({
    suspended: isSuspended(s.suspended ?? null),
    phase: s.phase,
  });
}

/**
 * True while the service is being torn down (w3/m81). Keyed on the raw phase,
 * NOT `deriveStatus`'s key — `deriveStatus` folds suspension over phase, so a
 * suspended-then-deleting service would resolve to "suspended" and skip the
 * dead-URL suppression the header needs. Centralizes the phase-casing here (the
 * `isConvergingPhase` rule) so a caller never re-spells the "deleting" literal.
 */
export function isDeleting(s: Pick<ServiceView, "phase">): boolean {
  return s.phase.toLowerCase() === "deleting";
}

/** Stat-tile counts computed from the live list (total / running / suspended). */
export function computeStats(services: ServiceView[]): ServiceStats {
  return {
    total: services.length,
    running: services.filter((s) => deriveStatus(s).key === "running").length,
    suspended: services.filter((s) => s.suspended).length,
  };
}

/** Which undeployed-changes notice to show: while a rolling deploy already
 *  carries the saved settings, telling the user to deploy again invites a
 *  redundant second deploy (w4/m184); a suspended service must resume before
 *  any deploy can run (w4/m234). */
export function undeployedChangesHintKey(
  s: Pick<
    ServiceView,
    "undeployedChangesApplying" | "suspended" | "undeployedChangesReason"
  >,
):
  | "services.undeployedChangesApplyingHint"
  | "services.undeployedChangesSuspendedHint"
  | "services.undeployedChangesOverrideHint"
  | "services.undeployedChangesHint" {
  if (s.undeployedChangesApplying)
    return "services.undeployedChangesApplyingHint";
  if (s.suspended) return "services.undeployedChangesSuspendedHint";
  // A per-deploy image override saved nothing: the notice names the running
  // and saved images instead of urging a deploy that would undo it (w4/414).
  if (s.undeployedChangesReason === "image_override")
    return "services.undeployedChangesOverrideHint";
  return "services.undeployedChangesHint";
}

/** What deployAppliesSavedPlan reads of a service. */
export type SavedPlanDeployState = Partial<
  Pick<
    ServiceView,
    | "undeployedChanges"
    | "undeployedChangesApplying"
    | "suspended"
    | "phase"
    | "revision"
  >
>;

/**
 * Whether a deploy already on its way applies the saved compute plan, for a
 * service whose saved and running plans differ. The flags decide once they
 * report the save: the save's own answer does (w3-routine/280), and so does the
 * operator a moment later. A read from in between has a plan that differs and no
 * flag. That plan was saved from the dashboard, which started its deploy, so no
 * other one is asked for (w3-routine/276). Two services have no such deploy: a
 * suspended one, whose save waits, and one that never served and whose last
 * deploy ended, which the operator does not flag at all.
 */
export function deployAppliesSavedPlan(s: SavedPlanDeployState): boolean {
  if (s.undeployedChanges) return s.undeployedChangesApplying === true;
  if (s.suspended) return false;
  return (
    hasServed({ revision: s.revision ?? null }) ||
    isConvergingPhase({ phase: s.phase ?? "" })
  );
}
