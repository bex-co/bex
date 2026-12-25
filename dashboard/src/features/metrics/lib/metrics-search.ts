import {
  CLEARED_RANGE_SEARCH,
  parseMetricsRangeSearch,
  type MetricsRangeSearch,
} from "@/features/metrics/lib/range";

/** Replica aggregation on Application Metrics (`""` = Raw / Render's `NONE`). */
export type AppAggregateMethod = "" | "MIN" | "MAX" | "AVG";

/** Total Requests Group by (`undefined` = All requests / Render's `INSTANCE`). */
export type MetricsRequestGroupBy = "status" | "method" | "host" | undefined;

/** Render's non-default URL values for `u`, `a`, `r`, `l` (lowercase per `Kt`). */
export type MetricsUnitParam = "total";
export type MetricsAppAggParam = "min" | "max" | "avg";
export type MetricsRequestAggParam = "status_code" | "method" | "host";
export type MetricsResponseAggParam = "all" | "p50" | "p75" | "p99";

// Backend guardrails (lego/backend/internal/metrics/select.go & service.go):
// capping/validating URL inputs keeps a malformed deep link from triggering 400s.
// maxInstanceBytes: the instance ids one read takes, in bytes in all (w6/406).
const MAX_INSTANCE_BYTES = 16384;
const MAX_HOST_PATTERN_BYTES = 512;
const MAX_PATH_PATTERN_BYTES = 512;
const MAX_PATH_WILDCARDS = 8;
// maxStatusCodeFilters (source.go), maxHostFilters and maxPathFilters (service.go).
const MAX_FILTER_VALUES = 64;

// Exact Render status-filter grammar (lego/backend/internal/metrics/source.go
// `normalizeStatusCodeFilter`): 1xx..5xx or 100..599.
const STATUS_CODE_PATTERN = /^[1-5](?:xx|\d{2})$/;

const UTF8 = new TextEncoder();

/**
 * A running budget of MAX_INSTANCE_BYTES: each call answers whether its entry
 * still fits, and spends its bytes when it does.
 */
function instanceBytesBudget(): (entry: string) => boolean {
  let left = MAX_INSTANCE_BYTES;
  return (entry) => {
    const size = utf8Bytes(entry);
    if (size > left) return false;
    left -= size;
    return true;
  };
}

function utf8Bytes(s: string): number {
  return UTF8.encode(s).length;
}

// TanStack Router JSON-parses query values, so `?s=404` arrives as number 404.
function str(value: unknown): string | undefined {
  if (typeof value === "number" && Number.isFinite(value)) return String(value);
  return typeof value === "string" && value !== "" ? value : undefined;
}

function countAsterisks(s: string): number {
  let count = 0;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === "*") count++;
  }
  return count;
}

/**
 * Service Metrics URL search state (w3/161; Render's `src-*.js` `et` enum and
 * `service-metrics-utils-*.js` `Gt`/`Kt`, verified 2026-11-30):
 * - Time range: bex's `range`/`rangeStart`/`rangeEnd` plus Render's inbound `t`.
 * - Non-default card state written back in Render's exact short keys:
 *   `i` (instances), `u` (unit), `a` (app aggregation), `r` (request group by),
 *   `l` (response percentile), and the comma lists `s` (status codes), `h`
 *   (hosts) and `p` (paths, w6/m870).
 * - Render's `et` (picked event types, w37/020) and `event` (selected event
 *   timestamp, w37/006).
 * - Render's `ares` and `rres` (w22/108): the app and request steps, in
 *   seconds, that a link pins for every range the page then shows. No control
 *   writes them; once read they stay in the URL, as Render's writer keeps them.
 * - Render's `m` (selected metrics), which bex has no control for, is
 *   tombstoned so a raw query value never lingers on writes.
 */
export interface ServiceMetricsSearch extends MetricsRangeSearch {
  i?: string;
  u?: MetricsUnitParam;
  a?: MetricsAppAggParam;
  r?: MetricsRequestAggParam;
  l?: MetricsResponseAggParam;
  s?: string;
  h?: string;
  p?: string;
  /** Picked event types, Render's `et` (w37/020). */
  et?: string;
  /** The selected event's timestamp, Render's `event` (w37/006). */
  event?: string;
  /** Render's app step override, `ares` (w22/108). */
  ares?: number;
  /** Render's request step override, `rres` (w22/108). */
  rres?: number;
  m?: undefined;
}

export const CLEARED_SERVICE_METRICS_SEARCH = {
  ...CLEARED_RANGE_SEARCH,
  t: undefined,
  i: undefined,
  u: undefined,
  a: undefined,
  r: undefined,
  l: undefined,
  s: undefined,
  h: undefined,
  p: undefined,
  et: undefined,
  event: undefined,
  ares: undefined,
  rres: undefined,
  m: undefined,
} as const satisfies ServiceMetricsSearch;

function parseUnitParam(value: unknown): MetricsUnitParam | undefined {
  const raw = str(value)?.trim().toLowerCase();
  return raw === "total" ? "total" : undefined;
}

function parseAppAggParam(value: unknown): MetricsAppAggParam | undefined {
  const raw = str(value)?.trim().toLowerCase();
  return raw === "min" || raw === "max" || raw === "avg" ? raw : undefined;
}

function parseRequestAggParam(
  value: unknown,
): MetricsRequestAggParam | undefined {
  const raw = str(value)?.trim().toLowerCase();
  return raw === "status_code" || raw === "method" || raw === "host"
    ? raw
    : undefined;
}

function parseResponseAggParam(
  value: unknown,
): MetricsResponseAggParam | undefined {
  const raw = str(value)?.trim().toLowerCase();
  return raw === "all" || raw === "p50" || raw === "p75" || raw === "p99"
    ? raw
    : undefined;
}

// GraphQL's Int, the widest `resolution` bex-api takes.
const MAX_RESOLUTION_SECONDS = 2 ** 31 - 1;

/**
 * Render's `ares`/`rres`: it keeps any integer (`Number.isInteger(+value)`).
 * bex keeps a positive one its API takes, so a zero, a negative or a
 * fractional step opens on the range's own.
 */
function parseResolutionParam(value: unknown): number | undefined {
  const n =
    typeof value === "number"
      ? value
      : typeof value === "string" && value.trim() !== ""
        ? Number(value)
        : Number.NaN;
  return Number.isInteger(n) && n > 0 && n <= MAX_RESOLUTION_SECONDS
    ? n
    : undefined;
}

function parseInstancesParam(value: unknown): string | undefined {
  const raw = str(value);
  if (!raw) return undefined;
  const out: string[] = [];
  const seen = new Set<string>();
  const fits = instanceBytesBudget();
  for (const part of raw.split(",")) {
    const token = part.trim();
    if (!token) continue;
    const suffix = token.split("-").at(-1);
    if (!suffix) continue;
    if (seen.has(token)) continue;
    if (!fits(token)) break;
    seen.add(token);
    out.push(token);
  }
  return out.length > 0 ? out.join(",") : undefined;
}

/**
 * Keeps every valid comma-separated entry of a filter param, in order and
 * without repeats, capped at the backend's list limit: Render writes `s`, `h`
 * and `p` as comma lists and splits them on `,` (w6/m870).
 */
function parseListParam(
  value: unknown,
  normalize: (part: string) => string | undefined,
): string | undefined {
  const raw = str(value);
  if (!raw) return undefined;
  const out: string[] = [];
  for (const part of raw.split(",")) {
    const normalized = normalize(part);
    if (normalized === undefined || out.includes(normalized)) continue;
    out.push(normalized);
    if (out.length >= MAX_FILTER_VALUES) break;
  }
  return out.length > 0 ? out.join(",") : undefined;
}

/** Validates a status-code filter param, keeping every valid comma-separated code or class. */
export function parseStatusCodeParam(value: unknown): string | undefined {
  return parseListParam(value, (part) => {
    const normalized = part.trim().toLowerCase();
    return STATUS_CODE_PATTERN.test(normalized) ? normalized : undefined;
  });
}

/** Validates a host filter param, keeping every valid comma-separated host. */
export function parseHostParam(value: unknown): string | undefined {
  return parseListParam(value, (part) => {
    const normalized = part.trim().toLowerCase();
    return normalized !== "" && utf8Bytes(normalized) <= MAX_HOST_PATTERN_BYTES
      ? normalized
      : undefined;
  });
}

/** Validates a path filter param, keeping every valid comma-separated path (case-preserving). */
export function parsePathParam(value: unknown): string | undefined {
  return parseListParam(value, (part) => {
    const trimmed = part.trim();
    return trimmed !== "" &&
      utf8Bytes(trimmed) <= MAX_PATH_PATTERN_BYTES &&
      countAsterisks(trimmed) <= MAX_PATH_WILDCARDS
      ? trimmed
      : undefined;
  });
}

/** A validated `s`, `h` or `p` param as the values its filter selects. */
export function filterValuesFromParam(param: string | undefined): string[] {
  return param ? param.split(",") : [];
}

export function parseServiceMetricsSearch(
  search: Record<string, unknown>,
): ServiceMetricsSearch {
  return {
    ...CLEARED_SERVICE_METRICS_SEARCH,
    ...parseMetricsRangeSearch(search),
    i: parseInstancesParam(search.i),
    u: parseUnitParam(search.u),
    a: parseAppAggParam(search.a),
    r: parseRequestAggParam(search.r),
    l: parseResponseAggParam(search.l),
    s: parseStatusCodeParam(search.s),
    h: parseHostParam(search.h),
    p: parsePathParam(search.p),
    et: str(search.et),
    event: str(search.event),
    ares: parseResolutionParam(search.ares),
    rres: parseResolutionParam(search.rres),
  };
}

/**
 * Merges a partial filter/range update over the current search, explicitly
 * tombstoning inbound-only / unsupported keys (`t`, `m`) so they leave the
 * URL on write. `ares` and `rres` stay, as Render's do.
 */
export function mergeServiceMetricsSearch(
  prev: ServiceMetricsSearch,
  patch: Partial<ServiceMetricsSearch>,
): ServiceMetricsSearch {
  return {
    ...CLEARED_SERVICE_METRICS_SEARCH,
    ...prev,
    ...patch,
    t: undefined,
    m: undefined,
  };
}

/**
 * A datastore Metrics page's URL state (w6/m871): the range, `u`, the
 * Percentage/Total unit in service Metrics' key, and on a Postgres's page
 * `replica`, a read replica's name, which lands on that replica's own
 * Metrics page (w6/m1158).
 */
export interface DatastoreMetricsSearch extends MetricsRangeSearch {
  u?: MetricsUnitParam;
  replica?: string;
}

export function parseDatastoreMetricsSearch(
  search: Record<string, unknown>,
): DatastoreMetricsSearch {
  return {
    ...parseMetricsRangeSearch(search),
    u: parseUnitParam(search.u),
    replica: str(search.replica),
  };
}

/**
 * A Postgres's Metrics URL state (w37/m1007): a datastore page's, with
 * Render's events picker pick in `et` (its type ids, absent while every type
 * is picked) and the selected event's timestamp in `event`. A Key Value's
 * page has neither.
 */
export interface DatabaseMetricsSearch extends DatastoreMetricsSearch {
  et?: string;
  event?: string;
}

export function parseDatabaseMetricsSearch(
  search: Record<string, unknown>,
): DatabaseMetricsSearch {
  return {
    ...parseDatastoreMetricsSearch(search),
    et: str(search.et),
    event: str(search.event),
  };
}

export function percentageFromSearch(u: MetricsUnitParam | undefined): boolean {
  return u !== "total";
}

export function unitToParam(percentage: boolean): MetricsUnitParam | undefined {
  return percentage ? undefined : "total";
}

export function appAggregateFromSearch(
  a: MetricsAppAggParam | undefined,
): AppAggregateMethod {
  switch (a) {
    case "min":
      return "MIN";
    case "max":
      return "MAX";
    case "avg":
      return "AVG";
    default:
      return "";
  }
}

export function appAggregateToParam(
  method: AppAggregateMethod,
): MetricsAppAggParam | undefined {
  return method ? (method.toLowerCase() as MetricsAppAggParam) : undefined;
}

/**
 * Maps one Render `i` token (`<slug>-<suffix>`, `<serviceId>-<suffix>`, or
 * `<suffix>`) onto bex's canonical `<serviceId>-<suffix>` instance id, matching
 * Render's `bt(serviceId, token)` (`service-metrics-utils-*.js`). A token that
 * already begins with `${serviceId}-` is kept intact so multi-hyphen legacy ids
 * survive untouched.
 */
export function instanceIdFromParam(
  serviceId: string,
  token: string,
): string | null {
  const trimmed = token.trim();
  if (!trimmed) return null;
  const prefix = `${serviceId}-`;
  if (trimmed.startsWith(prefix)) {
    return trimmed.length > prefix.length ? trimmed : null;
  }
  const suffix = trimmed.split("-").at(-1);
  return suffix ? `${serviceId}-${suffix}` : null;
}

/** Resolves a validated `i` search param into deduplicated bex instance ids. */
export function instancesFromSearch(
  i: string | undefined,
  serviceId: string,
): string[] {
  if (!i) return [];
  const out: string[] = [];
  const seen = new Set<string>();
  const fits = instanceBytesBudget();
  for (const part of i.split(",")) {
    const id = instanceIdFromParam(serviceId, part);
    if (!id || seen.has(id)) continue;
    if (!fits(id)) break;
    seen.add(id);
    out.push(id);
  }
  return out;
}

/**
 * Formats one bex instance id for the `i` URL param as `<slug>-<suffix>` when
 * the service has a slug and the instance id carries a canonical single-segment
 * suffix after `${serviceId}-` (matching Render's `yt(instanceId, slug)`),
 * falling back to the full instance id otherwise.
 */
export function instanceParamFor(
  instanceId: string,
  serviceId: string,
  slug?: string | null,
): string {
  const prefix = `${serviceId}-`;
  if (slug && instanceId.startsWith(prefix)) {
    const suffix = instanceId.slice(prefix.length);
    if (suffix && !suffix.includes("-")) {
      return `${slug}-${suffix}`.toLowerCase();
    }
  }
  return instanceId.toLowerCase();
}

export function instancesToParam(
  instances: string[],
  serviceId: string,
  slug?: string | null,
): string | undefined {
  const out: string[] = [];
  const seen = new Set<string>();
  const fits = instanceBytesBudget();
  for (const id of instances) {
    if (!id) continue;
    const token = instanceParamFor(id, serviceId, slug);
    if (seen.has(token)) continue;
    if (!fits(token)) break;
    seen.add(token);
    out.push(token);
  }
  return out.length > 0 ? out.join(",") : undefined;
}

export function groupByFromSearch(
  r: MetricsRequestAggParam | undefined,
): MetricsRequestGroupBy {
  switch (r) {
    case "status_code":
      return "status";
    case "method":
      return "method";
    case "host":
      return "host";
    default:
      return undefined;
  }
}

export function groupByToParam(
  groupBy: MetricsRequestGroupBy,
): MetricsRequestAggParam | undefined {
  switch (groupBy) {
    case "status":
      return "status_code";
    case "method":
      return "method";
    case "host":
      return "host";
    default:
      return undefined;
  }
}

export function percentileFromSearch(
  l: MetricsResponseAggParam | undefined,
): string {
  switch (l) {
    case "all":
      return "all";
    case "p50":
      return "0.5";
    case "p75":
      return "0.75";
    case "p99":
      return "0.99";
    default:
      return "0.9";
  }
}

export function percentileToParam(
  percentile: string,
): MetricsResponseAggParam | undefined {
  switch (percentile) {
    case "all":
      return "all";
    case "0.5":
      return "p50";
    case "0.75":
      return "p75";
    case "0.99":
      return "p99";
    default:
      return undefined;
  }
}
