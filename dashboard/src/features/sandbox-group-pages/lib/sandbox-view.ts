import { formatMinorUnits } from "@/common/lib/format";
import { compareLogTimestamps } from "@/features/logs/lib/map";
import { parseUsd } from "@/common/lib/plan-list";
import type { en } from "@/i18n";

export type MessageKey = keyof typeof en;

/**
 * How a sandbox group's pages read what bex-api answers (w1/m658), in the
 * words Render's dashboard uses for the same states
 * (docs/render-artifacts/sandbox-groups.md § The dashboard).
 */

/** bex's sandbox statuses, Render's SandboxStatus in lower case. */
export const SANDBOX_STATUSES = [
  "creating",
  "running",
  "resuming",
  "suspending",
  "suspended",
  "errored",
  "terminated",
] as const;
export type SandboxStatus = (typeof SANDBOX_STATUSES)[number];

export function isSandboxStatus(value: string): value is SandboxStatus {
  return (SANDBOX_STATUSES as readonly string[]).includes(value);
}

export const SANDBOX_STATUS_LABEL: Record<SandboxStatus, MessageKey> = {
  creating: "sandboxGroupPages.statusCreating",
  running: "sandboxGroupPages.statusRunning",
  resuming: "sandboxGroupPages.statusResuming",
  suspending: "sandboxGroupPages.statusSuspending",
  suspended: "sandboxGroupPages.statusSuspended",
  errored: "sandboxGroupPages.statusErrored",
  terminated: "sandboxGroupPages.statusTerminated",
};

/**
 * The statuses that count against a group's concurrency limit and that a
 * sandbox can still change from: Render's "Creating, running, resuming, or
 * suspending now". A drawer and a row keep polling while one holds.
 */
export function isActiveSandbox(status: string): boolean {
  return (
    status === "creating" ||
    status === "running" ||
    status === "resuming" ||
    status === "suspending"
  );
}

/** A sandbox that has ended: nothing about it changes any more. */
export function isEndedSandbox(status: string): boolean {
  return status === "terminated" || status === "errored";
}

/**
 * Render's search box turns a status word into a status filter ("running"
 * lists the running sandboxes). The word may be bex's status or its label in
 * the reader's language.
 */
export function statusFromSearch(
  search: string,
  label: (key: MessageKey) => string,
): SandboxStatus | null {
  const word = search.trim().toLowerCase();
  if (!word) return null;
  return (
    SANDBOX_STATUSES.find(
      (status) =>
        status === word ||
        label(SANDBOX_STATUS_LABEL[status]).toLowerCase() === word,
    ) ?? null
  );
}

/** The time ranges Render's Sandboxes and Snapshots pages offer. */
export const TIME_RANGES = ["1h", "24h", "7d", "30d", "all"] as const;
export type TimeRange = (typeof TIME_RANGES)[number];
/** Render opens the Sandboxes page on the last 7 days. */
export const DEFAULT_TIME_RANGE: TimeRange = "7d";

export const TIME_RANGE_LABEL: Record<TimeRange, MessageKey> = {
  "1h": "sandboxGroupPages.rangeHour",
  "24h": "sandboxGroupPages.rangeDay",
  "7d": "sandboxGroupPages.rangeWeek",
  "30d": "sandboxGroupPages.rangeMonth",
  all: "sandboxGroupPages.rangeAll",
};

const RANGE_MS: Record<Exclude<TimeRange, "all">, number> = {
  "1h": 3_600_000,
  "24h": 86_400_000,
  "7d": 7 * 86_400_000,
  "30d": 30 * 86_400_000,
};

export function isTimeRange(value: unknown): value is TimeRange {
  return (
    typeof value === "string" &&
    (TIME_RANGES as readonly string[]).includes(value)
  );
}

/**
 * The start of a range as bex-api takes it (`createdAfter`), rounded down to
 * the minute so a poll does not ask a new question every second; undefined
 * for All time.
 */
export function rangeStart(range: TimeRange, now: number): string | undefined {
  if (range === "all") return undefined;
  const start = Math.floor((now - RANGE_MS[range]) / 60_000) * 60_000;
  return new Date(start).toISOString();
}

/**
 * Render's Errored share: of the runs that ended in the range, the share
 * that ended in an error, `<0.1%` below a tenth of a percent and none when
 * nothing ended.
 */
export function erroredShare(
  total: number,
  errored: number,
  language: string,
): string | null {
  if (total === 0) return null;
  const share = errored / total;
  if (errored > 0 && share < 0.001) return "<0.1%";
  return share.toLocaleString(language, {
    style: "percent",
    maximumFractionDigits: 1,
  });
}

/**
 * How long a sandbox ran: from when it started (or was created) to when it
 * ended, or to now while it lives. Null before it starts.
 */
export function sandboxDurationMs(
  sandbox: {
    createdAt: string | null;
    startedAt: string | null;
    endedAt: string | null;
  },
  now: number,
): number | null {
  const start = Date.parse(sandbox.startedAt ?? sandbox.createdAt ?? "");
  if (Number.isNaN(start)) return null;
  const end = sandbox.endedAt ? Date.parse(sandbox.endedAt) : now;
  return Math.max(0, end - start);
}

/**
 * Rows newest first by their createdAt instant, a row with no time last.
 * bex-api keeps the fraction of a second and drops its trailing zeros
 * (w6/308), so the strings do not sort as text.
 */
export function newestCreatedFirst<T extends { createdAt: string | null }>(
  rows: readonly T[],
): T[] {
  return [...rows].sort((a, b) =>
    compareLogTimestamps(b.createdAt ?? "", a.createdAt ?? ""),
  );
}

/**
 * A sandbox's cost as Render's drawer reads one (w1/m759): its currency with
 * two fraction digits, in the reader's number format ("$0.20", "0,20 $").
 * bex-api answers the amount as an exact decimal to the micro-dollar, which
 * scales to whole micro-dollars exactly; it is rounded half up to the cent in
 * integers, so a float never turns $1.005 into $1.00 and a short run reads
 * $0.00.
 */
export function formatSandboxCost(
  cost: { amountUsd: string; currency: string },
  locale: string,
): string {
  const micro = parseUsd(cost.amountUsd, 1_000_000);
  if (micro == null) return cost.amountUsd;
  return formatMinorUnits(
    Math.floor((micro + 5_000) / 10_000),
    cost.currency,
    locale,
  );
}

/** A time-out in seconds as Render words it ("Off" for none). */
export function formatSeconds(
  seconds: number | null | undefined,
  off: string,
): string {
  if (seconds == null) return "—";
  if (seconds === 0) return off;
  if (seconds % 3600 === 0) return `${seconds / 3600}h`;
  if (seconds % 60 === 0) return `${seconds / 60}m`;
  return `${seconds}s`;
}

const OUTCOME_DOT: Record<string, string> = {
  SUCCESS: "bg-emerald-600",
  ERROR: "bg-destructive",
  IN_PROGRESS: "bg-primary animate-pulse",
};

function timelineDayKey(instant: string, local: boolean): string {
  const date = new Date(instant);
  if (Number.isNaN(date.getTime())) return "";
  const offset = local ? date.getTimezoneOffset() * 60_000 : 0;
  return new Date(date.getTime() - offset).toISOString().slice(0, 10);
}

/**
 * Which of the drawer's cards, oldest first, a day divider goes before, as
 * Render's `$B` draws them (w8-routine/m996): none while every card is from
 * one day, and once they span more than one, before each day's first card.
 */
export function timelineDayStarts(
  instants: readonly string[],
  local: boolean,
): boolean[] {
  const days = instants.map((instant) => timelineDayKey(instant, local));
  const spans = days.some((day) => day !== days[0]);
  return days.map((day, at) => spans && (at === 0 || day !== days[at - 1]));
}

/** A drawer event's marker colour, by its outcome. */
export function outcomeDotClass(outcome: string): string {
  return OUTCOME_DOT[outcome] ?? "bg-muted-foreground";
}

/** Render's snapshot statuses: Capturing, Available, Failed. */
export const SNAPSHOT_STATUS_LABEL: Record<string, MessageKey> = {
  creating: "sandboxGroupPages.snapshotCapturing",
  available: "sandboxGroupPages.snapshotAvailable",
  failed: "sandboxGroupPages.snapshotFailed",
};

/** Render's failure text for each snapshot failureCode. */
export function snapshotFailureKey(code: string | null): MessageKey {
  switch (code) {
    case "DEADLINE_EXCEEDED":
      return "sandboxGroupPages.snapshotFailureTimeout";
    case "SOURCE_TERMINATED":
      return "sandboxGroupPages.snapshotFailureSourceTerminated";
    case "SOURCE_ERRORED":
      return "sandboxGroupPages.snapshotFailureSourceErrored";
    default:
      return "sandboxGroupPages.snapshotFailureInternal";
  }
}

/** A snapshot kept until it is deleted: `ttlSeconds: 0`, expiring 9999. */
export function snapshotNeverExpires(snapshot: {
  ttlSeconds: number | null;
  expiresAt: string | null;
}): boolean {
  return (
    snapshot.ttlSeconds === 0 || (snapshot.expiresAt ?? "").startsWith("9999-")
  );
}

/** Render's image statuses, by bex's build status. */
export const BUILD_STATUS_LABEL: Record<string, MessageKey> = {
  pending: "sandboxGroupPages.imageQueued",
  running: "sandboxGroupPages.imageImporting",
  succeeded: "sandboxGroupPages.imageAvailable",
  failed: "sandboxGroupPages.imageFailed",
};

export function isBuildInProgress(status: string): boolean {
  return status === "pending" || status === "running";
}

/**
 * An image name's status on the Images page, as Render reads it from
 * the name's builds: its newest import while that is in flight, else
 * Available once any version is, else Unavailable.
 */
export function imageSourceStatus(source: {
  latestBuild: { status: string };
  latestSucceededBuild: unknown;
}): MessageKey {
  const latest = source.latestBuild.status;
  if (isBuildInProgress(latest)) {
    return BUILD_STATUS_LABEL[latest];
  }
  return source.latestSucceededBuild
    ? "sandboxGroupPages.imageAvailable"
    : "sandboxGroupPages.imageUnavailable";
}

/**
 * Render's words for an import's failure reason, matched on the reason's
 * text as Render's dashboard matches it; null when none fits, and the
 * reason is shown as it is.
 */
export function imageFailureKey(reason: string | null): {
  key: MessageKey;
  params?: Record<string, string>;
} | null {
  if (!reason) return null;
  const text = reason.trim().replace(/\.$/, "");
  const lower = text.toLowerCase();
  if (lower.startsWith("deadlineexceeded"))
    return { key: "sandboxGroupPages.imageFailureTimeout" };
  if (lower.startsWith("backofflimitexceeded"))
    return { key: "sandboxGroupPages.imageFailureRetries" };
  if (lower.startsWith("fetch source image")) {
    if (/unauthorized|authentication required|denied/.test(lower))
      return { key: "sandboxGroupPages.imageFailureCredentials" };
    if (/manifest unknown|not found|name unknown/.test(lower))
      return { key: "sandboxGroupPages.imageFailureNotFound" };
    return { key: "sandboxGroupPages.imageFailurePull" };
  }
  const platform =
    /^source image is (\S+); only linux\/amd64 is supported/i.exec(text);
  if (platform)
    return {
      key: "sandboxGroupPages.imageFailurePlatform",
      params: { platform: platform[1] },
    };
  const missing = /^image lacks (.+), which sandbox boot requires/i.exec(text);
  if (missing)
    return {
      key: "sandboxGroupPages.imageFailureMissing",
      params: { what: missing[1] },
    };
  if (lower === "internal error converting the image")
    return { key: "sandboxGroupPages.imageFailureConvert" };
  if (lower.startsWith("read image tar"))
    return { key: "sandboxGroupPages.imageFailureLayers" };
  if (lower === "failed to start build")
    return { key: "sandboxGroupPages.imageFailureStart" };
  if (lower === "build did not finish")
    return { key: "sandboxGroupPages.imageFailureStopped" };
  return null;
}

/** A digest as Render shortens it: the first 7 hex digits of sha256. */
export function shortDigest(digest: string): string {
  const [algorithm, hex] = digest.split(":");
  if (!hex) return digest.slice(0, 14);
  return algorithm === "sha256"
    ? hex.slice(0, 7)
    : `${algorithm}:${hex.slice(0, 7)}`;
}

/** Render's lifecycle event labels, by lifecycleType. */
export const LIFECYCLE_LABEL: Record<string, MessageKey> = {
  CREATED: "sandboxGroupPages.eventCreated",
  READY: "sandboxGroupPages.eventReady",
  SUSPENDING: "sandboxGroupPages.eventSuspending",
  SUSPENDED: "sandboxGroupPages.eventSuspended",
  RESUMING: "sandboxGroupPages.eventResuming",
  TERMINATED: "sandboxGroupPages.eventTerminated",
  ERRORED: "sandboxGroupPages.eventErrored",
};

/**
 * Render's lifecycle trigger labels: what made a transition (bundle of
 * 2026-12-24, docs/render-artifacts/sandbox-groups.md § Lifecycle events).
 * bex-api reads an event stored with a surface as its trigger as MANUAL
 * through that surface, so no surface reaches this map (w8-routine/m992).
 */
export const TRIGGER_LABEL: Record<string, MessageKey> = {
  CONNECTION: "sandboxGroupPages.triggerConnection",
  GROUP_SUSPENDED: "sandboxGroupPages.triggerGroupSuspended",
  IDLE_TIMEOUT: "sandboxGroupPages.triggerIdleTimeout",
  MANUAL: "sandboxGroupPages.triggerManual",
  SYSTEM: "sandboxGroupPages.triggerSystem",
  WORKSPACE_SUSPENDED: "sandboxGroupPages.triggerWorkspaceSuspended",
};

/** Render's lifecycle source labels: the surface a request came through. */
export const SOURCE_LABEL: Record<string, MessageKey> = {
  API: "sandboxGroupPages.sourceApi",
  CLI: "sandboxGroupPages.sourceCli",
  DASHBOARD: "sandboxGroupPages.sourceDashboard",
  SDK: "sandboxGroupPages.sourceSdk",
  SSH: "sandboxGroupPages.sourceSsh",
};

/**
 * The label of the Details' Trigger row, the surface that started the
 * sandbox (`Sandbox.trigger`), as Render's Details label it: a source, or
 * the platform (SYSTEM) when no request did.
 */
export function startedByLabel(
  trigger: string | null | undefined,
): MessageKey | undefined {
  if (!trigger) return undefined;
  return SOURCE_LABEL[trigger] ?? TRIGGER_LABEL[trigger];
}

/** What a suspend line reads of a lifecycle event. */
export interface SuspendCauseEvent {
  __typename?: string;
  lifecycleType?: string;
  trigger?: string | null;
  source?: string | null;
  user?: { email?: string | null } | null;
}

/** A suspend line's words: a message and its values. */
export interface SuspendCause {
  key: MessageKey;
  who?: string;
  sourceKey?: MessageKey;
  timeout?: string;
}

/**
 * Why a suspended sandbox is suspended, in Render's words (its drawer's and
 * list's status tooltip): read from the newest lifecycle event of the
 * timeline, newest first, when it is a suspend. The idle timeout reads the
 * sandbox's own, as its Details show it. Null for anything else, and for a
 * requested suspend with neither a person nor a source.
 */
export function suspendCause(
  events: readonly SuspendCauseEvent[],
  idleTimeoutSeconds: number | null | undefined,
): SuspendCause | null {
  const newest = events.find(
    (event) => event.__typename === "SandboxLifecycleEvent",
  );
  if (
    newest?.lifecycleType !== "SUSPENDING" &&
    newest?.lifecycleType !== "SUSPENDED"
  )
    return null;
  switch (newest.trigger) {
    case "IDLE_TIMEOUT":
      return idleTimeoutSeconds
        ? {
            key: "sandboxGroupPages.suspendCauseIdleTimeout",
            timeout: formatSeconds(idleTimeoutSeconds, ""),
          }
        : { key: "sandboxGroupPages.suspendCauseIdleTimeoutBare" };
    case "GROUP_SUSPENDED":
      return { key: "sandboxGroupPages.triggerGroupSuspended" };
    case "WORKSPACE_SUSPENDED":
      return { key: "sandboxGroupPages.triggerWorkspaceSuspended" };
    case "SYSTEM":
      return { key: "sandboxGroupPages.suspendCauseSystem" };
  }
  const who = newest.user?.email ?? undefined;
  const sourceKey = newest.source ? SOURCE_LABEL[newest.source] : undefined;
  if (who && sourceKey)
    return { key: "sandboxGroupPages.suspendCauseWhoVia", who, sourceKey };
  if (who) return { key: "sandboxGroupPages.suspendCauseRequestedBy", who };
  if (sourceKey)
    return { key: "sandboxGroupPages.suspendCauseRequestedVia", sourceKey };
  return null;
}
