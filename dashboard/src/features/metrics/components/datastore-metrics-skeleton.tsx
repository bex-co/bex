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
import { InMemoryKeyValueDiskSection } from "@/features/metrics/components/in-memory-disk-section";
import {
  MetricsStreamBannerSkeleton,
  MetricsStreamFooterSkeleton,
} from "@/features/metrics/components/metrics-stream-prompt";
import { RangeSelectFrame } from "@/features/metrics/components/range-select-frame";
import { DATABASE_CHARTS } from "@/features/metrics/lib/database-charts";
import { DATASTORE_METRICS_SECTIONS } from "@/features/metrics/lib/datastore-metrics-sections";
import {
  OutboundBandwidthSkeleton,
  ReservedSegments,
} from "@/features/services/components/service-metrics-skeleton";

// DatastoreMetricsPanel's charts, in its order. An in-memory Key Value has no
// disk to chart (w5/m855).
const IN_MEMORY_CHARTS = [
  { title: "metrics.datastoreCpuTitle" },
  { title: "metrics.memoryTitle" },
  { title: "metrics.connectionsTitle" },
] as const;
const CHARTS = {
  keyvalue: [
    { title: "metrics.diskTitle" },
    { title: "metrics.diskActivityTitle" },
    ...IN_MEMORY_CHARTS,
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

interface DatastoreMetricsSkeletonProps {
  kind: "database" | "keyvalue";
  /** A Key Value's id once it is known to be an in-memory Free one, whose
   *  Disk Activity is Render's upgrade notice. One with a disk stands in
   *  until then. */
  inMemoryId?: string;
}

/**
 * A Postgres's Metrics page while it loads (w3/m641): its metrics, then
 * Insights, which Render keeps below its charts.
 */
export function DatabaseMetricsSkeleton() {
  return (
    <PendingFrame route="database-metrics" className="space-y-6">
      <DatastoreMetricsSections kind="database" />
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
export function DatastoreMetricsSkeleton(props: DatastoreMetricsSkeletonProps) {
  return (
    <PendingFrame
      route={`${props.kind}-metrics`}
      className="mx-auto w-full max-w-5xl space-y-6"
    >
      <DatastoreMetricsSections {...props} />
    </PendingFrame>
  );
}

/** The panel's own section list. A member whose role may not view metrics
 *  reads why in both (w9/m621). */
function DatastoreMetricsSections(props: DatastoreMetricsSkeletonProps) {
  return (
    <ActivityGate>
      <PageSectionsSkeleton
        sections={DATASTORE_METRICS_SECTIONS}
        draw={{
          "stream-banner": <MetricsStreamBannerSkeleton />,
          "datastore-metrics": <DatastoreMetricsCardSkeleton {...props} />,
          "network-metrics": <NetworkMetricsCardSkeleton />,
          "stream-footer": <MetricsStreamFooterSkeleton />,
        }}
      />
    </ActivityGate>
  );
}

function DatastoreMetricsCardSkeleton({
  kind,
  inMemoryId,
}: DatastoreMetricsSkeletonProps) {
  const { t } = useTranslations();
  const isDatabase = kind === "database";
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
          <RangeSelectFrame />
          <ReservedSegments
            labels={[t("metrics.filterPercentage"), t("metrics.filterTotal")]}
          />
          {isDatabase && <DatabaseToolbarSkeleton />}
        </Region>
        <ChartsRowSkeleton timeline={isDatabase}>
          <Region name="charts" className="space-y-6">
            {/* It needs no data, so the frame draws the section itself,
                inert: its link waits for the page. */}
            {inMemoryId && (
              <div inert>
                <InMemoryKeyValueDiskSection resource={inMemoryId} />
              </div>
            )}
            {(inMemoryId ? IN_MEMORY_CHARTS : CHARTS[kind]).map((chart) => (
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
                <Skeleton
                  className="w-full rounded-md"
                  style={CHART_FRAME_STYLE}
                />
                {"legend" in chart && <div aria-hidden className="min-h-5" />}
              </div>
            ))}
          </Region>
        </ChartsRowSkeleton>
      </CardContent>
    </Card>
  );
}

/** A Postgres's toolbar after its range picker and Percentage/Total switch:
 *  the chart picker, then at the right the events picker (icon-only on
 *  phones) and the event timeline's toggle (w37/m1007). */
function DatabaseToolbarSkeleton() {
  const { t } = useTranslations();
  return (
    <>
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
