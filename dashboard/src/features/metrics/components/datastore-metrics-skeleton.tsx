import { ChevronDown, ListFilter, PanelRight } from "lucide-react";
import { ReservedCardSkeleton } from "@/common/components/detail-skeletons";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import { ReservedButton } from "@/common/components/reserved-skeleton";
import { PendingFrame, Region } from "@/common/components/skeleton-frame";
import { Badge } from "@/common/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import { CHART_FRAME_STYLE } from "@/features/metrics/components/chart-layout";
import { ChartsRowSkeleton } from "@/features/metrics/components/event-timeline-skeleton";
import {
  MetricsStreamBannerSkeleton,
  MetricsStreamFooterSkeleton,
} from "@/features/metrics/components/metrics-stream-prompt";
import { DATABASE_CHARTS } from "@/features/metrics/lib/database-charts";
import { DATASTORE_METRICS_SECTIONS } from "@/features/metrics/lib/datastore-metrics-sections";
import {
  OutboundBandwidthSkeleton,
  ReservedSegments,
} from "@/features/services/components/service-metrics-skeleton";

// DatastoreMetricsPanel's charts, in its order.
const CHARTS = {
  keyvalue: [
    { title: "metrics.diskTitle" },
    { title: "metrics.diskActivityTitle" },
    { title: "metrics.datastoreCpuTitle" },
    { title: "metrics.memoryTitle" },
    { title: "metrics.connectionsTitle" },
  ],
  database: [
    { title: "metrics.diskTitle" },
    { title: "metrics.diskActivityTitle" },
    { title: "metrics.diskOperationsTitle", legend: true },
    { title: "metrics.datastoreCpuTitle" },
    { title: "metrics.memoryTitle" },
    { title: "metrics.networkActivityTitle" },
    // Replication Lag appears only with a read replica (w6/m871), which the
    // preview cannot know of, so it previews the database without one.
    ...DATABASE_CHARTS.filter((chart) => chart.id !== "replication-lag"),
  ],
} as const;

/**
 * A Postgres's Metrics page while it loads (w3/m641): its metrics, then
 * Insights, which Render keeps below its charts.
 */
export function DatabaseMetricsSkeleton() {
  return (
    <PendingFrame route="database-metrics" className="space-y-6">
      <DatabaseMetricsSections />
      <Region name="insights">
        <ReservedCardSkeleton height={360} />
      </Region>
    </PendingFrame>
  );
}

/**
 * DatastoreMetricsPanel before its resource resolves (w4/m209): the panel's
 * real description and section headings (the parent layout renders the page's
 * h2, w3-routine/207), its toolbar's slots (w7/072, w6/m871, w27/011), and
 * each plot at the populated chart's responsive 600:180 ratio, so nothing
 * moves when the panel and then its series arrive.
 */
export function DatastoreMetricsSkeleton({
  kind,
}: {
  kind: "database" | "keyvalue";
}) {
  if (kind === "database") {
    return (
      <PendingFrame
        route="database-metrics"
        className="mx-auto w-full max-w-5xl space-y-6"
      >
        <DatabaseMetricsSections />
      </PendingFrame>
    );
  }
  return (
    <PendingFrame route="keyvalue-metrics" className="mx-auto w-full max-w-5xl">
      <Region name="datastore-metrics" className="space-y-6">
        <MetricsStreamBannerSkeleton />
        <DatastoreMetricsCardSkeleton kind="keyvalue" />
        <NetworkMetricsCardSkeleton />
      </Region>
    </PendingFrame>
  );
}

/** The panel's own section list. A member whose role may not view metrics
 *  reads why in both (w9/m621). */
function DatabaseMetricsSections() {
  return (
    <ActivityGate>
      <PageSectionsSkeleton
        sections={DATASTORE_METRICS_SECTIONS}
        draw={{
          "stream-banner": <MetricsStreamBannerSkeleton />,
          "datastore-metrics": <DatastoreMetricsCardSkeleton kind="database" />,
          "network-metrics": <NetworkMetricsCardSkeleton />,
          "stream-footer": <MetricsStreamFooterSkeleton />,
        }}
      />
    </ActivityGate>
  );
}

function DatastoreMetricsCardSkeleton({
  kind,
}: {
  kind: "database" | "keyvalue";
}) {
  const { t } = useTranslations();
  const isDatabase = kind === "database";
  const charts = CHARTS[kind].map((chart) => (
    <div key={chart.title}>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <div className="text-sm font-medium text-foreground [overflow-wrap:normal]">
          {t(chart.title)}
        </div>
      </div>
      {"description" in chart && (
        <p className="mb-2 text-xs text-muted-foreground">
          {t(chart.description)}
        </p>
      )}
      {isDatabase && <div className="h-6" />}
      <Skeleton className="w-full rounded-md" style={CHART_FRAME_STYLE} />
      {"legend" in chart && <div aria-hidden className="min-h-5" />}
    </div>
  ));
  return (
    <Card>
      <CardHeader>
        <CardDescription>
          {t("metrics.datastoreMetricsDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        <Region
          name="metrics-range"
          className="flex flex-wrap items-center gap-3"
        >
          <Skeleton className="h-8 w-40" />
          {isDatabase ? (
            <DatabaseToolbarSkeleton />
          ) : (
            <Skeleton className="h-8 w-44" />
          )}
        </Region>
        {isDatabase ? (
          <ChartsRowSkeleton>
            <Region name="charts" className="space-y-6">
              {charts}
            </Region>
          </ChartsRowSkeleton>
        ) : (
          charts
        )}
      </CardContent>
    </Card>
  );
}

/** A Postgres's toolbar after its range picker: the Percentage/Total switch
 *  and the chart picker, then at the right the events picker (icon-only on
 *  phones) and the event timeline's toggle (w37/m1007). */
function DatabaseToolbarSkeleton() {
  const { t } = useTranslations();
  return (
    <>
      <ReservedSegments
        labels={[t("metrics.filterPercentage"), t("metrics.filterTotal")]}
      />
      <ReservedButton variant="outline" size="sm" className="font-normal">
        {t("metrics.databaseChartPicker")}
        <ChevronDown aria-hidden />
      </ReservedButton>
      <div className="ml-auto flex items-center gap-3 max-sm:gap-2">
        <ReservedButton
          variant="outline"
          size="sm"
          className="font-normal max-lg:min-w-11 pointer-coarse:min-w-11"
        >
          <ListFilter aria-hidden />
          <span className="max-sm:sr-only">
            {t("metrics.eventsPicker")}
          </span>{" "}
          {/* How many types there are: the page opens with all of them picked. */}
          <Badge variant="secondary" className="max-sm:hidden">
            32
          </Badge>
        </ReservedButton>
        {/* Pressed, as it is beside an open timeline. */}
        <ReservedButton
          variant="default"
          size="sm"
          className="max-lg:min-w-11 pointer-coarse:min-w-11"
        >
          <PanelRight aria-hidden />
        </ReservedButton>
      </div>
    </>
  );
}

/** The Network Metrics card under a datastore's panel (w6/m868). */
function NetworkMetricsCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("metrics.networkTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <OutboundBandwidthSkeleton />
      </CardContent>
    </Card>
  );
}
