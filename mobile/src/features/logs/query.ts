import type { LogFilters, LogTailFilters } from "./types";

const repeatedKeys = [
  "types",
  "level",
  "instance",
  "host",
  "statusCode",
  "method",
  "path",
] as const;

export function buildLogQuery(filters: LogFilters, ownerId: string): string {
  const params = new URLSearchParams();
  params.append("resource", filters.resource);
  params.append("ownerId", ownerId);
  if (filters.text) {
    params.append("text", filters.text);
    if (filters.textMode) params.append("textMode", filters.textMode);
  }
  if (filters.startTime) params.append("startTime", filters.startTime);
  if (filters.endTime) params.append("endTime", filters.endTime);
  // The REST schema caps each page at 100, independently of the live buffer.
  if (filters.limit)
    params.append("limit", String(Math.min(filters.limit, 100)));
  if (filters.direction) params.append("direction", filters.direction);

  for (const key of repeatedKeys) {
    const values = filters[key];
    if (!values) continue;
    const wireKey = key === "types" ? "type" : key;
    for (const value of values) params.append(wireKey, value);
  }
  return params.toString();
}

export function buildTailQuery(
  filters: LogTailFilters,
  ownerId: string,
): string {
  const query = buildLogQuery(filters, ownerId);
  return filters.requestsFrom
    ? `${query}&replayRequests=${encodeURIComponent(filters.requestsFrom)}`
    : query;
}

/**
 * Whether bex-api streams these lines: `liveSubscribable` in its logs service.
 * Pre-deploy output has no live producer, and only request lines carry a
 * request filter.
 */
export function hasLiveTail(filters: LogFilters): boolean {
  const { types, host, statusCode, method, path } = filters;
  if (!types?.length) return true;
  return [host, statusCode, method, path].some((values) => values?.length)
    ? types.includes("request")
    : types.some((type) => type !== "predeploy");
}

/** Whether the stream is a build's: it ends with the build, and with no build
 * running it says so and ends. */
export function followsBuild({ types }: LogFilters): boolean {
  return types?.length === 1 && types[0] === "build";
}
