import { createFileRoute } from "@tanstack/react-router";
import { DatastoreMetricsSkeleton } from "@/features/metrics/components/datastore-metrics-skeleton";
import {
  DEFAULT_RANGE_PRESET,
  rangeFromSearch,
  rangeToSearch,
} from "@/features/metrics/lib/range";
import {
  parseDatastoreMetricsSearch,
  percentageFromSearch,
  unitToParam,
} from "@/features/metrics/lib/metrics-search";
import { DatastoreMetricsPanel } from "@/features/metrics/components/datastore-metrics-panel";
import { useKeyValueInstanceTypes } from "@/features/keyvalue/hooks/use-key-value-instance-types";
import { keyValuePageHead } from "@/features/keyvalue/lib/key-value-page-head";
import { useKeyValueDetail } from "@/features/keyvalue/lib/key-value-detail";

/**
 * A Key Value instance's Metrics page, Render's `/r/<id>/metrics` (w3/m649).
 * The range persists in the shared `range`/`rangeStart`/`rangeEnd` URL keys
 * (w6/065, w4/703) and the Percentage/Total unit in `u` (w6/m871), so both
 * survive a reload and a copied link.
 * Render's Active Connections chart reads the plan's connection limit beside
 * its title (w6/m459), from the same cache-first catalog the plan card reads.
 */
export const Route = createFileRoute("/keyvalue/$keyValueId/metrics")({
  head: keyValuePageHead("keyvalue.navMetrics"),
  component: RouteComponent,
  pendingComponent: KeyValueMetricsSkeleton,
  validateSearch: parseDatastoreMetricsSearch,
});

function KeyValueMetricsSkeleton() {
  const { keyValue } = useKeyValueDetail();
  return (
    <DatastoreMetricsSkeleton
      kind="keyvalue"
      inMemoryId={keyValue.inMemory ? keyValue.id : undefined}
    />
  );
}

function RouteComponent() {
  const { keyValue } = useKeyValueDetail();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const { instanceTypes } = useKeyValueInstanceTypes();
  return (
    <DatastoreMetricsPanel
      kind="keyvalue"
      resource={keyValue.id}
      inMemory={keyValue.inMemory}
      range={rangeFromSearch(search, DEFAULT_RANGE_PRESET)}
      onRangeChange={(range) =>
        // Functional form, deliberately: its return is committed verbatim, so
        // rangeToSearch's explicit undefineds actually clear stale custom
        // bounds (w7/m42), and the unit carries over.
        void navigate({
          search: (prev) => ({ ...prev, ...rangeToSearch(range) }),
          replace: true,
        })
      }
      percentage={percentageFromSearch(search.u)}
      onPercentageChange={(p) =>
        void navigate({
          search: (prev) => ({ ...prev, u: unitToParam(p) }),
          replace: true,
        })
      }
      connectionLimit={
        instanceTypes.find((it) => it.id === keyValue.plan)?.connectionLimit
      }
    />
  );
}
