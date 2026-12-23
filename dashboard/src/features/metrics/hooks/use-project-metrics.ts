import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { isThrottledError } from "@/common/lib/graphql-error";
import { MetricsDocument } from "@/graphql/definitions";
import type { ChartSeries } from "@/features/metrics/types";
import {
  degradedSourcesOf,
  isMetricsUnavailable,
  toChartSeries,
} from "@/features/metrics/lib/graphql-series";
import { useHeldRead } from "@/features/metrics/hooks/use-held-read";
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
 *  Environment picked, the section's resource types, and the document the
 *  page's controls make. No region: every resource runs in bex's one data
 *  center (ADR128 D5). */
export interface ProjectChartScope {
  project: string;
  environmentId?: string;
  /** None: the section reads nothing. */
  resourceTypes: readonly ProjectResourceType[];
  /** Absent on a custom range, as Render's page sends none there. */
  filterDocument?: Record<string, unknown>;
}

/** A chart's read: `useMetrics`' shape, and whether its read has answered
 *  (or was never sent), which a chart still waiting on its first answer has
 *  not, even before Apollo reports it loading. It stays answered through a
 *  live window's ticks. */
export interface ProjectChartResult extends UseMetricsResult {
  answered: boolean;
}

/**
 * One chart of a project's Service Metrics page (w2/m853, w2/m854): GraphQL
 * `metrics(query:)` as Render's page sends it, the project, the Environment
 * picked and the section's resource types in `filters`, the page's document
 * beside them. A section with no resource
 * type to read reads nothing. The result has `useMetrics`' shape, so a chart
 * shows the same loading, unavailable, throttled and plan states as a
 * service page's.
 */
export function useProjectChart(
  scope: ProjectChartScope,
  input: ProjectChartInput,
  window: { startTime?: string; endTime?: string; windowKey?: string },
  { skip = false }: { skip?: boolean } = {},
): ProjectChartResult {
  const types = scope.resourceTypes;
  const skipped = skip || types.length === 0;
  const query = {
    filters: [
      { field: "PROJECT", values: [scope.project] },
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
  };
  const { data, loading, refetching, error, answered } = useHeldRead(
    useQuery(MetricsDocument, {
      variables: { query },
      skip: skipped,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
    }),
    {
      field: "metrics",
      input: query,
      chart: [scope.project, input.name],
      windowKey: window.windowKey,
      dropFailedSelection: true,
      skip: skipped,
    },
  );

  const unavailable = data === undefined && isMetricsUnavailable(error);
  const throttled = !unavailable && isThrottledError(error);
  const series: ChartSeries[] = useMemo(
    () => toChartSeries(data?.metrics?.series),
    [data],
  );
  const degradedSources = useMemo(() => degradedSourcesOf(series), [series]);
  return {
    series,
    loading,
    refetching,
    unavailable,
    storeUnavailable: false,
    throttled,
    error: unavailable || throttled ? undefined : error,
    degradedSources,
    answered,
  };
}
