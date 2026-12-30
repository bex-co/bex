import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { CopyButton } from "@/common/components/copy-button";
import { RelativeAge } from "@/common/components/relative-time";
import { Badge } from "@/common/components/ui/badge";
import { Card, CardContent } from "@/common/components/ui/card";
import { EmptyState } from "@/common/components/empty-state";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import { LogsGate } from "@/features/capabilities/components/logs-gate";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useLogRetention } from "@/features/logs/hooks/use-log-retention";
import { LogViewer } from "@/features/logs/components/log-viewer";
import { isLiveTail, type LogRange } from "@/features/logs/lib/log-range";
import { ServiceUpgradeDialog } from "@/features/services/components/service-upgrade-dialog";
import { useServer } from "@/features/services/hooks/use-server";
import { useServiceJobs } from "@/features/services/hooks/use-service-jobs";
import { opensUpgradeDialog } from "@/features/services/lib/free-upgrade";
import {
  LIST_JOBS_API_DOCS,
  ONE_OFF_JOBS_DOCS,
  SERVICE_JOBS_PAGE_SIZE,
  SERVICE_JOB_STATE_LABEL,
  jobLogsExpired,
  serviceJobLogRange,
  serviceJobState,
  type ServiceJobState,
  type ServiceJobView,
} from "@/features/services/lib/service-jobs";
import {
  SERVICE_TYPE_LABEL,
  deriveServiceType,
} from "@/features/services/lib/service-type";

const STATE_BADGE: Record<
  ServiceJobState,
  {
    variant: "success" | "destructive" | "secondary" | "outline";
    extra?: string;
  }
> = {
  pending: { variant: "outline", extra: "text-amber-700 dark:text-amber-400" },
  running: { variant: "secondary" },
  succeeded: { variant: "success" },
  failed: { variant: "destructive" },
  canceled: { variant: "secondary" },
  unknown: { variant: "secondary" },
};

/**
 * A service's One-Off Jobs page (w6/m999), as Render's draws it
 * (docs/render-artifacts/one-off-jobs-page.md): the jobs the API or the CLI
 * created, newest first, each a closed row that opens its fields and its
 * logs. The page only reads, as Render's does: a job is created and canceled
 * through the API, the CLI or MCP. A Free service's page opens Render's
 * upgrade dialog over the list or empty state once access is confirmed.
 *
 * Render hides One-Off Jobs without `viewServerJobs` (the Billing role), so
 * the page sits behind the service-activity gate (w38/m1054).
 */
export function ServiceJobsPage({ serviceId }: { serviceId: string }) {
  return (
    <ActivityGate>
      <ServiceJobsContent serviceId={serviceId} />
    </ActivityGate>
  );
}

function ServiceJobsContent({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  const { canViewActivity } = useCapabilities();
  const { service } = useServer(serviceId, { poll: false });
  const { jobs, loading, failed } = useServiceJobs(serviceId);
  const noun = service
    ? t(SERVICE_TYPE_LABEL[deriveServiceType(service.type)])
    : t("services.jobsThisService");
  if (failed) {
    return (
      <div
        role="alert"
        data-jobs-state="failed"
        className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm"
      >
        {t("services.jobsLoadFailed", { type: noun })}
      </div>
    );
  }
  if (loading && jobs.length === 0) {
    return (
      <p
        role="status"
        data-jobs-state="loading"
        className="text-muted-foreground py-8 text-center text-sm"
      >
        {t("common.loading")}
      </p>
    );
  }
  // Wait for confirmed activity access before opening the Free upgrade dialog
  // so a Billing member cold-loading a Free service never sees it flash.
  const upgrade =
    canViewActivity && opensUpgradeDialog(service) ? (
      <ServiceUpgradeDialog serviceId={serviceId} feature="jobs" />
    ) : null;
  if (jobs.length === 0) {
    const learnMore = (
      <a
        href={ONE_OFF_JOBS_DOCS}
        target="_blank"
        rel="noreferrer"
        className="text-primary font-medium underline-offset-4 hover:underline"
      >
        {t("services.jobsLearnMore")}
      </a>
    );
    return (
      <div className="space-y-6">
        {upgrade}
        <EmptyState
          iconName="Clock"
          title={t("services.jobsEmptyTitle")}
          description={
            <span data-jobs-state="empty">
              <span className="block">
                {t("services.jobsEmptyDescription")} {learnMore}
              </span>
              <span className="block">
                {t("services.jobsEmptyLine", {
                  type: noun.toLocaleLowerCase(),
                })}
              </span>
            </span>
          }
        />
      </div>
    );
  }
  return (
    <div className="space-y-6">
      {upgrade}
      <ul className="divide-y rounded-lg border" data-jobs-list>
        {jobs.map((job) => (
          <ServiceJobItem key={job.id} job={job} />
        ))}
      </ul>
      {jobs.length === SERVICE_JOBS_PAGE_SIZE ? (
        <p className="text-muted-foreground text-center text-sm">
          {withNodes(
            {
              link: (
                <a
                  href={LIST_JOBS_API_DOCS}
                  target="_blank"
                  rel="noreferrer"
                  className="text-primary font-medium underline-offset-4 hover:underline"
                >
                  {t("services.jobsMoreLink")}
                </a>
              ),
            },
            (values) => t("services.jobsMore", values),
          )}
        </p>
      ) : null}
    </div>
  );
}

/** One job: its id, status and age, opening onto its fields and logs. */
function ServiceJobItem({ job }: { job: ServiceJobView }) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const state = serviceJobState(job);
  const badge = STATE_BADGE[state];
  const panelId = `job-${job.id}`;
  return (
    <li data-job-id={job.id}>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((value) => !value)}
        className="hover:bg-accent/50 flex w-full flex-col items-start gap-2 px-4 py-3 text-left md:flex-row md:items-center"
      >
        <span className="flex items-center gap-2">
          <ChevronRight
            aria-hidden="true"
            className={cn("size-4 transition-transform", open && "rotate-90")}
          />
          <strong className="text-sm font-semibold">{job.id}</strong>
        </span>
        <span className="flex w-full flex-1 items-center justify-between gap-2">
          <Badge
            variant={badge.variant}
            className={badge.extra}
            data-job-status={state}
          >
            {t(SERVICE_JOB_STATE_LABEL[state])}
          </Badge>
          <RelativeAge
            value={job.createdAt}
            className="text-muted-foreground text-sm"
          />
        </span>
      </button>
      {open ? (
        <div id={panelId} className="grid gap-6 px-4 pb-4 md:pl-10">
          {state === "failed" && job.reason ? (
            <div
              role="alert"
              data-job-error
              className="border-destructive/40 bg-destructive/10 rounded-lg border px-4 py-3 text-sm"
            >
              <strong className="font-semibold">
                {t("services.jobErrorTitle")}
              </strong>
              <p className="mt-1 break-words">{job.reason}</p>
            </div>
          ) : null}
          <JobFields job={job} />
          <JobLogsPanel job={job} />
        </div>
      ) : null}
    </li>
  );
}

function JobFields({ job }: { job: ServiceJobView }) {
  const { t } = useTranslations();
  const copyable = (label: string, value: string) => ({
    label,
    value: (
      <span className="flex items-center gap-1">
        <code className="font-mono text-xs break-all">{value}</code>
        <CopyButton
          value={value}
          label={t("common.copyField", { field: label })}
          successText={t("common.copied")}
          errorText={t("services.jobCopyFailed")}
        />
      </span>
    ),
  });
  const time = (label: string, value: string) => ({
    label,
    value: <RelativeAge value={value} className="text-sm" />,
  });
  const rows = [
    copyable(t("services.jobFieldId"), job.id),
    copyable(t("services.jobFieldPlan"), job.planId),
    copyable(t("services.jobFieldCommand"), job.startCommand),
    time(t("services.jobFieldCreated"), job.createdAt),
    job.startedAt ? time(t("services.jobFieldStarted"), job.startedAt) : null,
    job.finishedAt
      ? time(t("services.jobFieldFinished"), job.finishedAt)
      : null,
  ];
  return (
    <dl className="flex flex-col gap-y-2">
      {rows.map((row) =>
        row ? (
          <div key={row.label} className="flex items-center gap-2">
            <dt className="min-w-[7.5rem] text-sm font-semibold">
              {row.label}
            </dt>
            <dd>{row.value}</dd>
          </div>
        ) : null,
      )}
    </dl>
  );
}

/** The job's logs, or, once the job is older than the workspace keeps logs,
 *  Render's notice in their place (docs/render-artifacts/one-off-jobs-page.md). */
function JobLogsPanel({ job }: { job: ServiceJobView }) {
  const { t } = useTranslations();
  const retention = useLogRetention(job.id);
  if (jobLogsExpired(job, retention?.days)) {
    return (
      <p
        data-job-logs-expired
        className="text-muted-foreground rounded-lg border px-4 py-3 text-sm"
      >
        <span>
          {t("services.jobLogsExpired", { count: retention?.days ?? 0 })}
        </span>{" "}
        <span>
          {withNodes(
            {
              link: (
                <Link
                  to="/observability"
                  hash="log-streams"
                  className={INLINE_LINK_CLASS}
                >
                  {t("services.jobLogsExpiredStreamsLink")}
                </Link>
              ),
            },
            (values) => t("services.jobLogsExpiredStreams", values),
          )}
        </span>
      </p>
    );
  }
  return (
    <div className="h-[28rem] min-w-0">
      <LogsGate>
        <JobLogs job={job} />
      </LogsGate>
    </div>
  );
}

/** The Logs explorer on this job alone: live while it runs, then the minute
 *  around it once it finishes (unless the user picked another range), with no
 *  request logs or instance filter, as Render's embedded one opens. */
function JobLogs({ job }: { job: ServiceJobView }) {
  const [userRange, setUserRange] = useState<LogRange | null>(null);
  const autoRange = useMemo(
    () =>
      serviceJobLogRange({
        createdAt: job.createdAt,
        finishedAt: job.finishedAt,
      }),
    [job.createdAt, job.finishedAt],
  );
  const range = userRange ?? autoRange;
  return (
    <Card className="h-full overflow-hidden py-0">
      <CardContent className="h-full p-0">
        <LogViewer
          resource={job.id}
          range={range}
          onRangeChange={(next) =>
            setUserRange(isLiveTail(next) && !job.finishedAt ? null : next)
          }
          servesRequests={false}
          displayInstanceId={false}
          metricsPath=""
        />
      </CardContent>
    </Card>
  );
}
