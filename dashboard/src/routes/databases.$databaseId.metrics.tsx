import { lazy, Suspense, type ComponentProps } from "react";
import { createFileRoute, redirect } from "@tanstack/react-router";
import {
  DatabaseMetricsSkeleton,
  DatastoreMetricsSkeleton,
} from "@/features/metrics/components/datastore-metrics-skeleton";
import { CardSkeleton } from "@/common/components/detail-skeletons";
import { DeferredMount } from "@/common/components/deferred-mount";
import {
  DEFAULT_RANGE_PRESET,
  rangeFromSearch,
  rangeToSearch,
} from "@/features/metrics/lib/range";
import {
  parseDatabaseMetricsSearch,
  percentageFromSearch,
  unitToParam,
} from "@/features/metrics/lib/metrics-search";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { databasePageHead } from "@/features/databases/lib/database-page-head";
import { useDatabaseDetail } from "@/features/databases/lib/database-detail";
import {
  databaseQueryBlock,
  deriveStatus,
} from "@/features/databases/lib/status";
import {
  readReplicaId,
  readReplicaPrimaryId,
} from "@/features/databases/lib/read-replicas";
import type { DatabaseDetailView } from "@/features/databases/types";

const DatastoreMetricsPanel = lazy(() =>
  import("@/features/metrics/components/datastore-metrics-panel").then((m) => ({
    default: m.DatastoreMetricsPanel,
  })),
);
const InsightsPanel = lazy(() =>
  import("@/features/databases/components/insights-panel").then((m) => ({
    default: m.InsightsPanel,
  })),
);

/**
 * A Postgres database's Metrics page, Render's `/d/<id>/metrics` (w3/m641):
 * the charts, then Insights, as Render keeps its table and index sizes,
 * processes and top queries below its charts. The range persists in the
 * shared `range`/`rangeStart`/`rangeEnd` URL keys (w6/065, w4/703), the
 * Percentage/Total unit in `u`, and Render's events picker pick in `et` and
 * selected event in `event` (w37/m1007), so each survives a reload and a
 * copied link. A read replica's metrics are on the replica's own page, as on
 * Render (w6/m1158): the selector w6/m871 put here is gone, and its
 * `?replica=<name>` links land on that replica's Metrics, the rest kept.
 */
export const Route = createFileRoute("/databases/$databaseId/metrics")({
  head: databasePageHead("databases.navMetrics"),
  component: RouteComponent,
  pendingComponent: DatabaseMetricsSkeleton,
  validateSearch: parseDatabaseMetricsSearch,
  beforeLoad: ({ params, search }) => {
    const { replica, ...rest } = search;
    if (replica && !readReplicaPrimaryId(params.databaseId)) {
      throw redirect({
        to: "/databases/$databaseId/metrics",
        params: { databaseId: readReplicaId(params.databaseId, replica) },
        search: rest,
        replace: true,
      });
    }
  },
});

function RouteComponent() {
  const { database } = useDatabaseDetail();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  // Functional form, deliberately: its return is committed verbatim, so
  // rangeToSearch's explicit undefineds actually clear stale custom bounds
  // (w7/m42), and every other key carries over.
  const setSearch = (next: Partial<typeof search>) =>
    void navigate({ search: (prev) => ({ ...prev, ...next }), replace: true });
  return (
    <>
      <section id="metrics" className="scroll-mt-6">
        <Suspense fallback={<DatastoreMetricsSkeleton kind="database" />}>
          <DatabaseMetrics
            database={database}
            range={rangeFromSearch(search, DEFAULT_RANGE_PRESET)}
            onRangeChange={(range) => setSearch(rangeToSearch(range))}
            percentage={percentageFromSearch(search.u)}
            onPercentageChange={(p) => setSearch({ u: unitToParam(p) })}
            eventTypes={search.et}
            onEventTypesChange={(et) => setSearch({ et })}
            event={search.event}
            onEventChange={(event) => setSearch({ event })}
          />
        </Suspense>
      </section>
      <section
        id="insights"
        data-page-section="insights"
        className="scroll-mt-6"
      >
        <DeferredMount hashId="insights" minHeight={360}>
          <Suspense fallback={<CardSkeleton rows={4} />}>
            <InsightsPanel
              id={database.id}
              blocked={databaseQueryBlock(deriveStatus(database).key)}
            />
          </Suspense>
        </DeferredMount>
      </section>
    </>
  );
}

/**
 * Render's Active Connections chart reads the plan's connection limit beside
 * its title (w6/138), as the Key Value one does, from the same cache-first
 * catalog the Details card reads.
 */
function DatabaseMetrics({
  database,
  ...panel
}: { database: DatabaseDetailView } & Pick<
  ComponentProps<typeof DatastoreMetricsPanel>,
  | "range"
  | "onRangeChange"
  | "percentage"
  | "onPercentageChange"
  | "eventTypes"
  | "onEventTypesChange"
  | "event"
  | "onEventChange"
>) {
  const { instanceTypes } = useDatabaseInstanceTypes();
  const viewerEmail = useViewerEmail();
  return (
    <DatastoreMetricsPanel
      kind="database"
      resource={database.id}
      {...panel}
      plan={database.plan}
      viewerEmail={viewerEmail}
      readReplicas={database.readReplicas.flatMap((r) =>
        r.id ? [{ id: r.id, name: r.name }] : [],
      )}
      connectionLimit={
        instanceTypes.find((it) => it.id === database.plan)?.maxConnections
      }
    />
  );
}
