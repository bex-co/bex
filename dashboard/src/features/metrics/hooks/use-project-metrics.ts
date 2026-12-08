import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { isThrottledError } from "@/common/lib/graphql-error";
import { MetricsDocument } from "@/graphql/definitions";
import type { ChartSeries } from "@/features/metrics/types";
import {
  isMetricsUnavailable,
  toChartSeries,
} from "@/features/metrics/lib/graphql-series";
import type {
  ProjectMetricsScope,
  ProjectResourceType,
} from "@/features/metrics/lib/project-metrics";
import type { UseMetricsResult } from "./use-metrics";

/** One chart's read, as Render's page builds it (project-observability.md §
 *  Queries, "The 13 charts"). */
export interface ProjectChartInput {
  /** Render's metric name: MEMORY, CPU, DISK_USAGE, HTTP_REQUESTS, … */
  name: string;
  /** NONE, MIN, AVG, MAX, SUM or QUANTILE. */
  aggregationMethod: string;
  aggregateBy?: string[];
  quantile?: number;
  /** Step in seconds. */
  resolution: number;
}

/**
 * One chart of a project's Service Metrics page (w2/m853): GraphQL
 * `metrics(query:)` as Render's page sends it, the project, the Region
 * picker's region and the section's resource types in `filters`, the view's
 * filter document beside them. A section with no resource type to read
 * (`types` empty) reads nothing. The result has `useMetrics`' shape, so a
 * chart shows the same loading, unavailable, throttled and plan states as a
 * service page's.
 */
export function useProjectChart(
  scope: ProjectMetricsScope,
  types: readonly ProjectResourceType[],
  input: ProjectChartInput,
  window: { startTime?: string; endTime?: string },
  { skip = false }: { skip?: boolean } = {},
): UseMetricsResult {
  const { data, loading, error } = useQuery(MetricsDocument, {
    variables: {
      query: {
        filters: [
          { field: "PROJECT", values: [scope.project] },
          ...(scope.region
            ? [{ field: "REGION", values: [scope.region] }]
            : []),
          { field: "RESOURCE_TYPE", values: [...types] },
        ],
        filterDocument: scope.filterDocument,
        name: input.name,
        start: window.startTime,
        end: window.endTime,
        resolution: input.resolution,
        aggregationMethod: input.aggregationMethod,
        aggregateBy: input.aggregateBy,
        parameters:
          input.quantile != null ? [{ quantile: input.quantile }] : undefined,
      },
    },
    skip: skip || types.length === 0,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  const unavailable = isMetricsUnavailable(error);
  const throttled = !unavailable && isThrottledError(error);
  const series: ChartSeries[] = useMemo(
    () => toChartSeries(data?.metrics?.series),
    [data],
  );
  return {
    series,
    loading,
    unavailable,
    storeUnavailable: false,
    throttled,
    error: unavailable || throttled ? undefined : error,
    degradedSources: [],
  };
}
