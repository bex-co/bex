import type { en } from "@/i18n";
import { LIVE_TAIL, type LogRange } from "@/features/logs/lib/log-range";
import type { ServiceTypeKey } from "@/features/services/types";

/** What the page asks for, and Render's own limit: past it the page points to
 *  the API (docs/render-artifacts/one-off-jobs-page.md). */
export const SERVICE_JOBS_PAGE_SIZE = 100;

/** The docs a job's empty state links, and the API Render's "see more" line
 *  sends a page of 100 to. */
export const ONE_OFF_JOBS_DOCS = "https://bex.co/docs/platform/one-off-jobs";
export const LIST_JOBS_API_DOCS = "https://bex.co/docs/api#list-job";

/** Render's One-Off Jobs page polls its list every ten seconds. */
export const SERVICE_JOBS_POLL_MS = 10_000;

/** The service types that have a One-Off Jobs page: Render's `o(service)`
 *  holds for a web service, private service, background worker and cron job,
 *  and not for a static site. */
export function hasJobsPage(type: ServiceTypeKey | null | undefined): boolean {
  return (
    type === "web" || type === "private" || type === "worker" || type === "cron"
  );
}

/** A job as the page reads it; an absent time is null. */
export interface ServiceJobView {
  id: string;
  startCommand: string;
  planId: string;
  status: string;
  createdAt: string;
  startedAt: string | null;
  finishedAt: string | null;
  /** Why a failed job failed, "" for any other job. */
  reason: string;
}

export type ServiceJobState =
  | "pending"
  | "running"
  | "succeeded"
  | "failed"
  | "canceled"
  | "unknown";

/**
 * A job's state as Render's page decides it: the timestamps first, so a job
 * with no finish time is Running once it has started and Pending before, and
 * only a finished job reads its status.
 */
export function serviceJobState(
  job: Pick<ServiceJobView, "status" | "startedAt" | "finishedAt">,
): ServiceJobState {
  if (!job.finishedAt) return job.startedAt ? "running" : "pending";
  switch (job.status) {
    case "succeeded":
    case "failed":
    case "canceled":
      return job.status;
    default:
      return "unknown";
  }
}

export const SERVICE_JOB_STATE_LABEL: Record<ServiceJobState, keyof typeof en> =
  {
    pending: "services.jobStatusPending",
    running: "services.jobStatusRunning",
    succeeded: "services.jobStatusSucceeded",
    failed: "services.jobStatusFailed",
    canceled: "services.jobStatusCanceled",
    unknown: "services.jobStatusUnknown",
  };

const MINUTE_MS = 60_000;
const DAY_MS = 24 * 60 * MINUTE_MS;

/**
 * Whether a job's logs are older than the workspace keeps them. Render
 * replaces such a job's logs with a notice (docs/render-artifacts/one-off-jobs-page.md);
 * bex keeps job logs as it keeps every resource's, for the workspace plan's
 * `retentionDays`. Unknown retention (not yet read, or no plan applies) never
 * hides logs.
 */
export function jobLogsExpired(
  job: Pick<ServiceJobView, "createdAt">,
  retentionDays: number | null | undefined,
  nowMs: number = Date.now(),
): boolean {
  const created = Date.parse(job.createdAt);
  if (!retentionDays || Number.isNaN(created)) return false;
  return nowMs - created > retentionDays * DAY_MS;
}

/**
 * The window a job's logs open on, as Render's embedded explorer opens it:
 * live until the job finishes, then from a minute before it was created to a
 * minute after it finished.
 */
export function serviceJobLogRange(
  job: Pick<ServiceJobView, "createdAt" | "finishedAt">,
): LogRange {
  const created = Date.parse(job.createdAt);
  const finished = job.finishedAt ? Date.parse(job.finishedAt) : NaN;
  if (Number.isNaN(created) || Number.isNaN(finished)) return LIVE_TAIL;
  return {
    id: "custom",
    startTime: new Date(created - MINUTE_MS).toISOString(),
    endTime: new Date(finished + MINUTE_MS).toISOString(),
    resolutionSeconds: 60,
  };
}
