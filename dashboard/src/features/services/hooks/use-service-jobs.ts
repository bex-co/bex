import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  ServiceJobsDocument,
  type ServiceJobsQuery,
} from "@/graphql/definitions";
import { skipPollWhenHidden } from "@/common/lib/polling";
import {
  SERVICE_JOBS_PAGE_SIZE,
  SERVICE_JOBS_POLL_MS,
  type ServiceJobView,
} from "@/features/services/lib/service-jobs";

export interface UseServiceJobsResult {
  jobs: ServiceJobView[];
  loading: boolean;
  /** The read failed and nothing is cached to show. */
  failed: boolean;
}

function toJobs(raw: ServiceJobsQuery["jobs"] | undefined): ServiceJobView[] {
  const jobs: ServiceJobView[] = [];
  for (const job of raw ?? []) {
    if (!job?.id) continue;
    jobs.push({
      id: job.id,
      startCommand: job.startCommand ?? "",
      planId: job.planId ?? "",
      status: job.status ?? "",
      createdAt: job.createdAt ?? "",
      startedAt: job.startedAt ?? null,
      finishedAt: job.finishedAt ?? null,
      reason: job.reason ?? "",
    });
  }
  return jobs;
}

/**
 * A service's one-off jobs, newest first as bex-api returns them, read the way
 * Render's One-Off Jobs page reads them: straight from the network, every ten
 * seconds, and never from a stale cache entry (Render's `network-only`).
 */
export function useServiceJobs(serviceId: string): UseServiceJobsResult {
  const { data, loading, error } = useKeptAnswer(
    useQuery(ServiceJobsDocument, {
      variables: { serviceId, limit: SERVICE_JOBS_PAGE_SIZE },
      fetchPolicy: "network-only",
      errorPolicy: "none",
      pollInterval: SERVICE_JOBS_POLL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const jobs = useMemo(() => toJobs(data?.jobs), [data]);
  return { jobs, loading, failed: !data?.jobs && Boolean(error) };
}
