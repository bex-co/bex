import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { isThrottledError } from "@/common/lib/graphql-error";
import { MetricsDocument } from "@/graphql/definitions";
import type { ChartSeries } from "@/features/metrics/types";
import {
  isMetricsUnavailable,
  toChartSeries,
} from "@/features/metrics/lib/graphql-series";
import type { ProjectResourceType } from "@/features/metrics/lib/project-metrics";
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

/** What a section's charts read (Render's `Z` input): the project, the
 *  Region picker's region, the Environment picked, the section's resource
 *  types, and the document the page's controls make. */
export interface ProjectChartScope {
  project: string;
  region?: string;
  environmentId?: string;
  /** None: the section reads nothing. */
  resourceTypes: readonly ProjectResourceType[];
  /** Absent on a custom range, as Render's page sends none there. */
  filterDocument?: Record<string, unknown>;
}

/** A chart's read: `useMetrics`' shape, and whether its read has answered
 *  (or was never sent), which a chart still waiting on its first answer has
 *  not, even before Apollo reports it loading. */
export interface ProjectChartResult extends UseMetricsResult {
  answered: boolean;
}

/**
 * One chart of a project's Service Metrics page (w2/m853, w2/m854): GraphQL
 * `metrics(query:)` as Render's page sends it, the project, the Region
 * picker's region, the Environment picked and the section's resource types
 * in `filters`, the page's document beside them. A section with no resource
 * type to read reads nothing. The result has `useMetrics`' shape, so a chart
 * shows the same loading, unavailable, throttled and plan states as a
 * service page's.
 */
export function useProjectChart(
  scope: ProjectChartScope,
  input: ProjectChartInput,
  window: { startTime?: string; endTime?: string },
  { skip = false }: { skip?: boolean } = {},
): ProjectChartResult {
  const types = scope.resourceTypes;
  const skipped = skip || types.length === 0;
  const { data, loading, error } = useQuery(MetricsDocument, {
    variables: {
      query: {
        filters: [
          { field: "PROJECT", values: [scope.project] },
          ...(scope.region
            ? [{ field: "REGION", values: [scope.region] }]
            : []),
          ...(scope.environmentId
            ? [{ field: "ENVIRONMENT", values: [scope.environmentId] }]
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
    skip: skipped,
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
    answered:
      skipped || (!loading && (data !== undefined || error !== undefined)),
  };
}
