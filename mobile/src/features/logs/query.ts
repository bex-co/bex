import type { LogFilters } from "./types";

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

/** Filters the kubelet-backed live stream cannot honor. History remains valid. */
export function hasStoreOnlyTailFilters(filters: LogFilters): boolean {
  return (
    filters.types?.includes("request") === true ||
    (filters.level?.length ?? 0) > 0 ||
    (filters.host?.length ?? 0) > 0 ||
    (filters.statusCode?.length ?? 0) > 0 ||
    (filters.method?.length ?? 0) > 0 ||
    (filters.path?.length ?? 0) > 0
  );
}
