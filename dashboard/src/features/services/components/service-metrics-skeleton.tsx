import type { ReactNode } from "react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@/common/components/ui/card";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { PendingFrame, Region } from "@/common/components/skeleton-frame";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { CHART_FRAME_STYLE } from "@/features/metrics/components/chart-layout";
import {
  EVENT_TIMELINE_PENDING_CLASS,
  EventTimelineSkeleton,
} from "@/features/metrics/components/event-timeline-skeleton";
import { FreeApplicationMetricsCard } from "@/features/metrics/components/free-application-metrics-card";
import {
  MetricsStreamBannerSkeleton,
  MetricsStreamFooterSkeleton,
} from "@/features/metrics/components/metrics-stream-prompt";
import { NETWORK_FILTER_CLASS } from "@/features/metrics/lib/network-filters";
import { MonthToDateUsageSkeleton } from "@/features/metrics/components/month-to-date-usage";
import { showsRequestMetrics } from "@/features/metrics/lib/free-plan";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import {
  metricsRows,
  metricsSections,
  type MetricsColumnSectionId,
} from "@/features/services/lib/metrics-sections";
import {
  isCronType,
  isStaticSiteType,
} from "@/features/services/lib/service-type";

// A ready control's touch rule (style.css): below lg or on a coarse pointer a
// select, button or input in the service layout's touch region is at least
// 44 px tall, and a segmented control's tabs grow to 44 px (the Application
// card's own TOUCH_SEGMENTS_CLASS).
const TOUCH_MIN_HEIGHT = "max-lg:min-h-11 pointer-coarse:min-h-11";

/**
 * A ready `Select` trigger's box (`size="sm"`: 32 px, 44 px under the touch
 * rule) around its label, value and chevron laid out invisibly, so it is as
 * wide as the ready one in every language and wraps where it does (w3/124).
 */
function ReservedSelect({
  label,
  value,
  className,
}: {
  label: string;
  value: string;
  /** The ready trigger's own width and flex classes. */
  className?: string;
}) {
  return (
    <span
      className={cn(
        "relative flex h-8 w-fit items-center justify-between gap-2 rounded-md border border-transparent px-3 py-2 text-sm whitespace-nowrap",
        TOUCH_MIN_HEIGHT,
        className,
      )}
    >
      <span className="invisible">{label}</span>
      <span className="invisible">{value}</span>
      <span className="size-4 shrink-0" />
      <SkeletonSpan />
    </span>
  );
}

/**
 * A ready segmented control (`TabsList` of `TabsTrigger`s) as one bar: its
 * 3 px padding around each tab's label laid out invisibly, 36 px tall, and
 * 50 px where the touch rule grows each tab to 44 px (w3/124).
 */
function ReservedSegments({ labels }: { labels: readonly string[] }) {
  return (
    <span className="relative inline-flex h-9 w-fit items-center rounded-lg p-[3px] max-lg:h-auto pointer-coarse:h-auto">
      {labels.map((label) => (
        <span
          key={label}
          className={cn(
            "invisible inline-flex h-[calc(100%-1px)] items-center justify-center border border-transparent px-2 py-1 text-sm font-medium whitespace-nowrap",
            TOUCH_MIN_HEIGHT,
          )}
        >
          {label}
        </span>
      ))}
      <SkeletonSpan className="rounded-lg" />
    </span>
  );
}

/**
 * One chart section of a service metrics card, on MetricSection's geometry:
 * the title row (the section's title laid out invisibly, so it wraps with the
 * row's controls where the ready one does), 8 px under it the empty 24 px
 * event lane, and the plot at the chart's own ratio (w4/446, w3/124).
 */
function MetricSectionSkeleton({
  title,
  extra,
  children,
}: {
  title: string;
  /** The row's controls and figures, beside the title. */
  extra?: ReactNode;
  /** What stands under the plot. */
  children?: ReactNode;
}) {
  return (
    <div>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <div className="relative text-sm font-medium [overflow-wrap:normal]">
          <ReservedText>{title}</ReservedText>
        </div>
        {extra}
      </div>
      <div className="h-6" />
      <Skeleton className="w-full" style={CHART_FRAME_STYLE} />
      {children}
    </div>
  );
}

/** Outbound Bandwidth and the month's usage under it, in a service's or a
 *  datastore's Network Metrics card (`OutboundBandwidth`). */
export function OutboundBandwidthSkeleton() {
  const { t } = useTranslations();
  return (
    <>
      <MetricSectionSkeleton title={t("metrics.outboundBandwidth")}>
        <p className="relative mt-2 w-fit text-xs">
          <ReservedText>{t("metrics.bandwidthResolution")}</ReservedText>
        </p>
      </MetricSectionSkeleton>
      <MonthToDateUsageSkeleton />
    </>
  );
}

/**
 * ApplicationMetricsCard's frame (w3/124): the title alone on its row, then
 * the instance filter and the two segmented controls wrapping under it, and
 * Memory, CPU and Total Instances, each with its limit and latest figure.
 */
function ApplicationMetricsCardSkeleton({
  instanceFilter,
}: {
  /** The service runs instances, so the card draws its instance filter. */
  instanceFilter: boolean;
}) {
  const { t } = useTranslations();
  const figure = <Skeleton className="h-4 w-32" />;
  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-3">
        <Skeleton className="h-4 w-40" />
        <div className="flex flex-wrap items-center gap-2">
          {instanceFilter ? (
            <Skeleton className={cn("h-9 w-36", TOUCH_TARGET_HEIGHT)} />
          ) : null}
          <ReservedSegments
            labels={[
              t("metrics.aggregateRaw"),
              t("metrics.aggregateMin"),
              t("metrics.aggregateMax"),
              t("metrics.aggregateAvg"),
            ]}
          />
          <ReservedSegments
            labels={[t("metrics.filterPercentage"), t("metrics.filterTotal")]}
          />
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        <MetricSectionSkeleton title={t("metrics.memory")} extra={figure} />
        <MetricSectionSkeleton title={t("metrics.cpu")} extra={figure} />
        <MetricSectionSkeleton
          title={t("metrics.totalInstances")}
          extra={figure}
        />
      </CardContent>
    </Card>
  );
}

/**
 * NetworkMetricsCard's frame (w3/124): its title, and for a paid web service
 * the subtitle, the Status Code, Host and Path filters, Total Requests (its
 * count and Group by) and Response Times (its Percentile). Every type has
 * Outbound Bandwidth and the month-to-date line under it (w4/613, w3/103,
 * w4/m728, w4/766).
 */
function NetworkMetricsCardSkeleton({
  servesRequests,
}: {
  servesRequests: boolean;
}) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-2">
        <div className="space-y-1.5">
          <Skeleton className="h-4 w-32" />
          {servesRequests ? (
            <CardDescription className="relative">
              <ReservedText>{t("metrics.networkDescription")}</ReservedText>
            </CardDescription>
          ) : null}
        </div>
        {servesRequests ? (
          <div className="flex flex-wrap items-center gap-2">
            {(
              [
                ["metrics.statusCode", "metrics.statusCodeAll"],
                ["metrics.host", "metrics.hostAll"],
                ["metrics.path", "metrics.pathAll"],
              ] as const
            ).map(([label, value]) => (
              <ReservedSelect
                key={label}
                label={t(label)}
                value={t(value)}
                className={NETWORK_FILTER_CLASS}
              />
            ))}
          </div>
        ) : null}
      </CardHeader>
      <CardContent className="space-y-6">
        {servesRequests ? (
          <>
            <MetricSectionSkeleton
              title={t("metrics.totalRequests")}
              extra={
                <div className="flex flex-wrap items-center gap-2">
                  <Skeleton className="h-4 w-20" />
                  <ReservedSelect
                    label={t("metrics.groupBy")}
                    value={t("metrics.groupByAllRequests")}
                    className="min-w-40"
                  />
                </div>
              }
            />
            <MetricSectionSkeleton
              title={t("metrics.responseTimes")}
              extra={
                <ReservedSelect
                  label={t("metrics.percentile")}
                  value="p90"
                  className="min-w-36"
                />
              }
            />
          </>
        ) : null}
        <OutboundBandwidthSkeleton />
      </CardContent>
    </Card>
  );
}

/** The range select, and for all but a cron job MetricsFilters' row (w37/020):
 *  Render's events picker (icon-only on phones) and timeline toggle on the
 *  right, each 44 px tall below lg or on a coarse pointer. */
function MetricsFiltersSkeleton({ events }: { events: boolean }) {
  if (!events) {
    return (
      <div className="flex items-center">
        <Skeleton className="h-8 w-40 max-lg:h-11 pointer-coarse:h-11" />
      </div>
    );
  }
  return (
    <div className="flex flex-wrap items-center gap-3 max-sm:flex-nowrap max-sm:gap-2">
      <Skeleton className="h-8 w-40 max-lg:h-11 pointer-coarse:h-11 max-sm:w-auto max-sm:flex-1" />
      <div className="ml-auto flex shrink-0 items-center gap-3 max-sm:gap-2">
        <Skeleton className="h-8 w-36 max-lg:h-11 pointer-coarse:h-11 max-sm:size-11" />
        <Skeleton className="h-8 w-[38px] max-lg:size-11 pointer-coarse:size-11" />
      </div>
    </div>
  );
}

/**
 * A service's Metrics page while it loads, from the page's own section list.
 * A member whose role may not view metrics reads why in both (w9/m621).
 */
export function ServiceMetricsSkeleton({
  service,
  serviceId = "",
  runsInstances = true,
}: {
  /** What decides the page's sections: its type and plan. A paid web service
   *  stands in until the type is known. */
  service?: {
    type?: string | null;
    plan?: string | null;
    runningPlan?: string | null;
  } | null;
  /** Where the Free card's Upgrade leads. */
  serviceId?: string;
  /** False while the service is suspended or asleep: its Application card
   *  has no instance filter (w3/124). */
  runsInstances?: boolean;
}) {
  const shape = { ...service, type: service?.type ?? "web_service" };
  const rows = metricsRows(metricsSections(shape));
  const draw: { [Section in MetricsColumnSectionId]?: ReactNode } = {
    "stream-banner": <MetricsStreamBannerSkeleton />,
    "metrics-filters": (
      <MetricsFiltersSkeleton events={!isCronType(shape.type)} />
    ),
    "application-metrics": (
      <ApplicationMetricsCardSkeleton instanceFilter={runsInstances} />
    ),
    "network-metrics": (
      <NetworkMetricsCardSkeleton servesRequests={showsRequestMetrics(shape)} />
    ),
    // It needs no data, so the frame draws the card itself, inert: its links
    // wait for the page.
    "free-application-metrics": (
      <div inert>
        <FreeApplicationMetricsCard serviceId={serviceId} />
      </div>
    ),
    "stream-footer": <MetricsStreamFooterSkeleton />,
  };
  return (
    <PendingFrame
      route={
        isStaticSiteType(shape.type) ? "static-metrics" : "service-metrics"
      }
      className="space-y-6"
    >
      <ActivityGate>
        <PageSectionsSkeleton sections={rows.above} draw={draw} />
        <div className="@container/charts">
          <div className="flex gap-6">
            <div className="min-w-0 flex-1 space-y-6">
              <PageSectionsSkeleton sections={rows.charts} draw={draw} />
            </div>
            {rows.timeline ? (
              <Region
                name="event-timeline"
                className={EVENT_TIMELINE_PENDING_CLASS}
              >
                <EventTimelineSkeleton />
              </Region>
            ) : null}
          </div>
        </div>
      </ActivityGate>
    </PendingFrame>
  );
}
