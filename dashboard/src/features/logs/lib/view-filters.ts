import type { en } from "@/i18n";
import { SavedSearchType } from "@/graphql/definitions";
import {
  LOG_TYPE_APP,
  LOG_TYPE_REQUEST,
  STRUCTURED_LABEL_KEYS,
  type StructuredFilterKey,
} from "../types";
import { instanceSlug } from "@/common/lib/instance-slug";
import { RANGE_PRESETS, type RangePreset } from "@/features/metrics/lib/range";
import { LOG_RANGE_PRESETS } from "./log-range";

/**
 * The Edit view modal's model of a saved search's filter document (w3/m507):
 * Render's `{version: 1, filters: [{field, operator, values}], timeRange:
 * {relative}, display}` (w3/083), edited as rows, the time range and a
 * metrics view's display options (w2/m854) as rows of their own, as
 * Render's SavedViewFiltersModal edits them. bex-api's
 * `internal/savedsearch` validates every document it stores; these tables
 * are the editor's half of the same rules, so it only offers what the server
 * takes.
 */

export const VIEW_FILTER_VERSION = 1;

export type ViewOperator = "IS" | "IS_NOT" | "CONTAINS";

export const VIEW_FIELDS = [
  "ENVIRONMENT",
  "RESOURCE",
  "RESOURCE_TYPE",
  "LEVEL",
  "INSTANCE",
  "TEXT_SEARCH",
  "METHOD",
  "STATUS_CODE",
  "HOST",
  "PATH",
  "TIME_RANGE",
  "AGGREGATION_METHOD",
  "REQUEST_GROUP_BY",
] as const;
/** A row's field. `TIME_RANGE` is the editor's row for the document's
 *  top-level `timeRange`, and `AGGREGATION_METHOD` and `REQUEST_GROUP_BY` its
 *  rows for `display.aggregationMethod` and `display.requestGroupBy`; none is
 *  a filter of its own. */
export type ViewField = (typeof VIEW_FIELDS)[number];

/** The display options a metrics view's editor edits, by their row's field. */
const DISPLAY_KEYS = {
  AGGREGATION_METHOD: "aggregationMethod",
  REQUEST_GROUP_BY: "requestGroupBy",
} as const;
type DisplayField = keyof typeof DISPLAY_KEYS;
const isDisplayField = (field: unknown): field is DisplayField =>
  typeof field === "string" && Object.hasOwn(DISPLAY_KEYS, field);

type FilterField = Exclude<ViewField, "TIME_RANGE" | DisplayField>;

/** Which fields each view type's editor offers, in Render's order (the capture's table). */
export const VIEW_FIELDS_BY_TYPE: Record<SavedSearchType, ViewField[]> = {
  [SavedSearchType.ApplicationLogs]: [
    "ENVIRONMENT",
    "RESOURCE",
    "RESOURCE_TYPE",
    "LEVEL",
    "INSTANCE",
    "TEXT_SEARCH",
    "TIME_RANGE",
  ],
  [SavedSearchType.RequestLogs]: [
    "ENVIRONMENT",
    "RESOURCE",
    "RESOURCE_TYPE",
    "LEVEL",
    "INSTANCE",
    "METHOD",
    "STATUS_CODE",
    "HOST",
    "PATH",
    "TIME_RANGE",
  ],
  // Render's five (its ProjectMetrics chunk's `Tt`, w2/m854): a metrics view
  // narrows by type and environment, not by resource.
  [SavedSearchType.Metrics]: [
    "RESOURCE_TYPE",
    "ENVIRONMENT",
    "TIME_RANGE",
    "AGGREGATION_METHOD",
    "REQUEST_GROUP_BY",
  ],
};

export const VIEW_FIELD_LABEL_KEYS: Record<ViewField, keyof typeof en> = {
  ENVIRONMENT: "logs.viewFieldEnvironment",
  RESOURCE: "logs.viewFieldResource",
  RESOURCE_TYPE: "logs.viewFieldResourceType",
  LEVEL: STRUCTURED_LABEL_KEYS.level,
  INSTANCE: STRUCTURED_LABEL_KEYS.instance,
  TEXT_SEARCH: "logs.viewFieldText",
  METHOD: STRUCTURED_LABEL_KEYS.method,
  STATUS_CODE: STRUCTURED_LABEL_KEYS.statusCode,
  HOST: STRUCTURED_LABEL_KEYS.host,
  PATH: STRUCTURED_LABEL_KEYS.path,
  TIME_RANGE: "logs.viewFieldTimeRange",
  AGGREGATION_METHOD: "metrics.aggregateFilter",
  REQUEST_GROUP_BY: "logs.viewFieldRequestGrouping",
};

/** Render's Resource Type values, in its order, each with its label: Services
 *  (every service, a static site included), Cron jobs, Postgres and Key
 *  Value (its project-metrics-config chunk, read 2026-12-08, w2/m852). */
export const VIEW_RESOURCE_TYPE_OPTIONS = [
  { value: "server", labelKey: "logs.viewResourceTypeService" },
  { value: "cron_job", labelKey: "logs.viewResourceTypeCronJob" },
  { value: "postgres", labelKey: "logs.viewResourceTypePostgres" },
  { value: "redis", labelKey: "logs.viewResourceTypeKeyValue" },
] as const satisfies readonly ViewOption[];
export type ViewResourceType =
  (typeof VIEW_RESOURCE_TYPE_OPTIONS)[number]["value"];

/** bex's own spelling of the same four, which its Edit view wrote until
 *  w2/088 and bex-api's migration 0385 rewrote. */
const BEX_RESOURCE_TYPES: Readonly<Record<string, ViewResourceType>> = {
  SERVICE: "server",
  CRON_JOB: "cron_job",
  POSTGRES: "postgres",
  KEY_VALUE: "redis",
};

/** A stored Resource Type in Render's spelling: bex's earlier one read as
 *  Render's, any other value as it is. */
export function renderResourceType(value: string): string {
  return Object.hasOwn(BEX_RESOURCE_TYPES, value)
    ? BEX_RESOURCE_TYPES[value]
    : value;
}

/** One fixed value of a field: shown as itself, or by its label. */
export interface ViewOption {
  value: string;
  labelKey?: keyof typeof en;
}

/** Application Metrics' Aggregation, Render's None, Min, Average and Max
 *  (its metrics chunk's `$e`): the Service Metrics page's control and its
 *  view's Aggregation row. None keeps each instance its own series, and the
 *  others reduce a resource's instances to one. */
export const VIEW_AGGREGATION_OPTIONS = [
  { value: "NONE", labelKey: "metrics.projectAggregationNone" },
  { value: "MIN", labelKey: "metrics.aggregateMin" },
  { value: "AVG", labelKey: "metrics.projectAggregationAverage" },
  { value: "MAX", labelKey: "metrics.aggregateMax" },
] as const satisfies readonly ViewOption[];
export type AppAggregation = (typeof VIEW_AGGREGATION_OPTIONS)[number]["value"];

/** Total Requests' Group by, Render's Resource and Status code
 *  (`requestGroupBy`): the Service Metrics page's control and its view's
 *  Request Grouping row. */
export const VIEW_REQUEST_GROUPING_OPTIONS = [
  { value: "RESOURCE", labelKey: "metrics.groupByResource" },
  { value: "STATUS_CODE", labelKey: "metrics.groupByStatus" },
] as const satisfies readonly ViewOption[];
export type RequestGroupBy =
  (typeof VIEW_REQUEST_GROUPING_OPTIONS)[number]["value"];

/**
 * How a field's values are picked: from the project's environments or
 * resources, from Resource Type's fixed list, one of a display option's
 * fixed values, from the values the project's logs hold (a level, an
 * instance, a method, a status code, a host or a path), or typed (a search
 * term).
 */
export type ViewValueKind =
  | "environment"
  | "resource"
  | "options"
  | "choice"
  | "discovered"
  | "timeRange"
  | "text";

/**
 * The log label a `discovered` field's values are read from, across the
 * project's view (w3/079, w3/084), as Render's editor reads `logValues` for
 * each line field. Render's log URL names its label filters by the same
 * fields (`l=[["INSTANCE","…"]]`, w3/m707).
 */
const VIEW_FIELD_LOG_LABELS: Readonly<Record<string, StructuredFilterKey>> = {
  LEVEL: "level",
  INSTANCE: "instance",
  METHOD: "method",
  STATUS_CODE: "statusCode",
  HOST: "host",
  PATH: "path",
};

export function viewValueKind(field: ViewField): ViewValueKind {
  if (viewFieldLogLabel(field)) return "discovered";
  switch (field) {
    case "ENVIRONMENT":
      return "environment";
    case "RESOURCE":
      return "resource";
    case "RESOURCE_TYPE":
      return "options";
    case "TIME_RANGE":
      return "timeRange";
    case "AGGREGATION_METHOD":
    case "REQUEST_GROUP_BY":
      return "choice";
    default:
      return "text";
  }
}

/** The log label a `discovered` field reads its values from, or a Render
 *  log URL's label filter names; undefined for any other field. */
export function viewFieldLogLabel(
  field: string,
): StructuredFilterKey | undefined {
  return Object.hasOwn(VIEW_FIELD_LOG_LABELS, field)
    ? VIEW_FIELD_LOG_LABELS[field]
    : undefined;
}

/** The log type a view of this type reads: its lines' `type`. */
export function viewLogType(
  type: SavedSearchType,
): typeof LOG_TYPE_APP | typeof LOG_TYPE_REQUEST {
  return type === SavedSearchType.RequestLogs ? LOG_TYPE_REQUEST : LOG_TYPE_APP;
}

/**
 * How the Instance picker names an instance: its resource's name and the
 * short instance a log line shows (`storefront · 01234`), when its id starts
 * with one of the resources' ids; otherwise the id itself.
 */
export function instanceChoiceLabel(
  instance: string,
  resources: readonly { value: string; label: string }[],
): string {
  const owner = resources.find((r) => instance.startsWith(`${r.value}-`));
  return owner ? `${owner.label} · ${instanceSlug(instance)}` : instance;
}

/** The fixed values of an `options` or `choice` field: Resource Type's, and
 *  a display option's. */
export function viewFieldOptions(field: ViewField): readonly ViewOption[] {
  switch (field) {
    case "RESOURCE_TYPE":
      return VIEW_RESOURCE_TYPE_OPTIONS;
    case "AGGREGATION_METHOD":
      return VIEW_AGGREGATION_OPTIONS;
    case "REQUEST_GROUP_BY":
      return VIEW_REQUEST_GROUPING_OPTIONS;
    default:
      return [];
  }
}

/** A log view's ranges, Last hour to Last 7 days: Render's log ranges less
 *  Last 14 days and Last 30 days, which carry a plan gate (`ownerTiers`) its
 *  ProjectLogs chunk leaves out (`!e.ownerTiers`, w2/097). */
const LOG_VIEW_RANGE_PRESETS = LOG_RANGE_PRESETS.filter(
  (preset) => preset.id !== "14d" && preset.id !== "30d",
);

/** The ranges a view's Time Range row offers, and the stored ranges its page
 *  opens on: Metrics' ladder for a metrics view, Render's five for a log
 *  view (w2/097). */
export function viewRangePresets(
  type: SavedSearchType,
): readonly RangePreset[] {
  return type === SavedSearchType.Metrics
    ? RANGE_PRESETS
    : LOG_VIEW_RANGE_PRESETS;
}

/** A field that takes exactly one value: an environment, a time range, a
 *  display option. */
export function viewFieldIsSingle(field: ViewField): boolean {
  return (
    field === "ENVIRONMENT" || field === "TIME_RANGE" || isDisplayField(field)
  );
}

/**
 * The operators a field takes in a view of this type, as Render's Edit view
 * offers them (w3/m523): Environment, Time Range and the display options
 * take `is` and one value, Text Search takes `contains`, a metrics view's
 * Resource Type takes `is one of` (w2/m854), and every other field, Level,
 * Instance, Method, Status Code, Host and Path as well as Resource and a log
 * view's Resource Type, takes `is one of` / `is not one of`.
 */
export function viewFieldOperators(
  field: ViewField,
  type: SavedSearchType,
): ViewOperator[] {
  if (viewFieldIsSingle(field)) return ["IS"];
  if (field === "TEXT_SEARCH") return ["CONTAINS"];
  if (field === "RESOURCE_TYPE" && type === SavedSearchType.Metrics) {
    return ["IS"];
  }
  return ["IS", "IS_NOT"];
}

/** One condition row in the editor. `key` keys the row in the list only. */
export interface ViewFilterRow {
  key: string;
  field: ViewField;
  operator: ViewOperator;
  values: string[];
}

export interface ViewFilterDocument extends Record<string, unknown> {
  filters: { field: FilterField; operator: ViewOperator; values: string[] }[];
  version: number;
  /** The view's default range: one preset. */
  timeRange?: { relative: string };
  /** A metrics view's display options, Render's, kept as written. */
  display?: Record<string, unknown>;
}

let rowCounter = 0;
function rowKey(): string {
  rowCounter += 1;
  return `filter-${rowCounter}`;
}

function isFilterField(value: unknown): value is FilterField {
  return (
    value !== "TIME_RANGE" &&
    !isDisplayField(value) &&
    VIEW_FIELDS.some((f) => f === value)
  );
}

export function isObject(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

export function stringValues(values: unknown): string[] {
  return Array.isArray(values)
    ? values.filter((v): v is string => typeof v === "string")
    : [];
}

/**
 * A view document's default range, the preset of its top-level
 * `timeRange.relative`, or of a `TIME_RANGE` row in bex's earlier shape.
 * Undefined when it names none.
 */
export function documentTimeRange(
  doc: Record<string, unknown> | undefined,
): string | undefined {
  const range = doc?.timeRange;
  if (isObject(range) && typeof range.relative === "string" && range.relative) {
    return range.relative;
  }
  const filters = doc?.filters;
  if (!Array.isArray(filters)) return undefined;
  for (const raw of filters) {
    if (isObject(raw) && raw.field === "TIME_RANGE" && raw.operator === "IS") {
      return stringValues(raw.values)[0];
    }
  }
  return undefined;
}

/**
 * The rows of a stored document, keeping only what the editor can show: a
 * field of this view's type, one of the field's operators and string values,
 * then the time range and a metrics view's display options as rows of their
 * own, each only for a value its row offers (a log view's range off its
 * ladder is left out, as Render's editor leaves out a one-value row whose
 * field does not list the value). The rows follow the
 * type's fields, as Render's editor lists them. bex-api validated the
 * document when it stored it, so nothing is normally dropped. A view bex
 * stored before w3/083 may still spell Text Search `TEXT` with `IS`, and its
 * range as a `TIME_RANGE` row, and one stored before w2/088 its Resource
 * Types `SERVICE`, `CRON_JOB`, `POSTGRES` and `KEY_VALUE`; bex-api reads
 * each as Render's, and so does the editor, which saves Render's.
 */
export function rowsFromDocument(
  doc: Record<string, unknown> | undefined,
  type: SavedSearchType,
): ViewFilterRow[] {
  const filters = doc?.filters;
  const allowed = VIEW_FIELDS_BY_TYPE[type];
  const rows: ViewFilterRow[] = [];
  for (const raw of Array.isArray(filters) ? filters : []) {
    if (!isObject(raw)) continue;
    const legacyText = raw.field === "TEXT";
    const field = legacyText ? "TEXT_SEARCH" : raw.field;
    const operator =
      legacyText && raw.operator === "IS" ? "CONTAINS" : raw.operator;
    if (!isFilterField(field) || !allowed.includes(field)) continue;
    if (!viewFieldOperators(field, type).some((op) => op === operator)) {
      continue;
    }
    const values = stringValues(raw.values);
    rows.push({
      key: rowKey(),
      field,
      operator: operator as ViewOperator,
      values:
        field === "RESOURCE_TYPE" ? values.map(renderResourceType) : values,
    });
  }
  const single = (field: ViewField, value: string) => ({
    key: rowKey(),
    field,
    operator: "IS" as const,
    values: [value],
  });
  // Every view type takes a time range.
  const range = documentTimeRange(doc);
  if (range && viewRangePresets(type).some((preset) => preset.id === range)) {
    rows.push(single("TIME_RANGE", range));
  }
  const display = isObject(doc?.display) ? doc.display : {};
  for (const field of allowed.filter(isDisplayField)) {
    const value = display[DISPLAY_KEYS[field]];
    if (viewFieldOptions(field).some((option) => option.value === value)) {
      rows.push(single(field, value as string));
    }
  }
  return rows.sort(
    (a, b) => allowed.indexOf(a.field) - allowed.indexOf(b.field),
  );
}

/**
 * The document a set of rows saves as, in Render's shape: the Time Range row
 * is the top-level `timeRange`, and a display option's row its key in
 * `display`. A row left with no value is dropped, as Render's Done drops it
 * (`filter(e => e.values.length > 0)`). The stored document's other display
 * options, which the editor does not show, are kept, and an option the
 * type's editor shows but no row holds is dropped.
 */
export function documentFromRows(
  rows: ViewFilterRow[],
  type: SavedSearchType,
  stored?: Record<string, unknown>,
): ViewFilterDocument {
  const doc: ViewFilterDocument = { filters: [], version: VIEW_FILTER_VERSION };
  const display: Record<string, unknown> = isObject(stored?.display)
    ? { ...stored.display }
    : {};
  for (const field of VIEW_FIELDS_BY_TYPE[type].filter(isDisplayField)) {
    delete display[DISPLAY_KEYS[field]];
  }
  for (const { field, operator, values } of rows) {
    if (values.length === 0) continue;
    if (field === "TIME_RANGE") {
      doc.timeRange = { relative: values[0] };
    } else if (isDisplayField(field)) {
      display[DISPLAY_KEYS[field]] = values[0];
    } else {
      doc.filters.push({ field, operator, values });
    }
  }
  if (Object.keys(display).length > 0) doc.display = display;
  return doc;
}

/**
 * A new row: the first of the type's fields no row uses yet, with its first
 * operator and no values. Null when every field is in use (a field appears at
 * most once in a document).
 */
export function newFilterRow(
  type: SavedSearchType,
  rows: ViewFilterRow[],
): ViewFilterRow | null {
  const used = new Set(rows.map((row) => row.field));
  const field = VIEW_FIELDS_BY_TYPE[type].find((f) => !used.has(f));
  if (!field) return null;
  return {
    key: rowKey(),
    field,
    operator: viewFieldOperators(field, type)[0],
    values: [],
  };
}

/**
 * The rows Edit view opens on, as Render's SavedViewFiltersModal opens: the
 * stored rows, less an Environment row naming none of `environments` (an
 * environment the project no longer has; undefined when they could not be
 * read, which keeps it), or, when none is left, one empty row of the type's
 * first field (`n.slice(0,1)`), a new view's too.
 */
export function openingRows(
  stored: ViewFilterRow[],
  type: SavedSearchType,
  environments: readonly string[] | undefined,
): ViewFilterRow[] {
  const rows = stored.filter(
    (row) =>
      row.field !== "ENVIRONMENT" ||
      !environments ||
      environments.includes(row.values[0]),
  );
  const first = newFilterRow(type, []);
  return rows.length > 0 || !first ? rows : [first];
}

/** Whether a field of the type is left for another row. */
export function canAddFilterRow(
  type: SavedSearchType,
  rows: ViewFilterRow[],
): boolean {
  return rows.length < VIEW_FIELDS_BY_TYPE[type].length;
}

/** A row moved to another field: the field's first operator, no values. */
export function withField(
  row: ViewFilterRow,
  field: ViewField,
  type: SavedSearchType,
): ViewFilterRow {
  return {
    ...row,
    field,
    operator: viewFieldOperators(field, type)[0],
    values: [],
  };
}

/**
 * The name a new view of a type starts with: the type's own name, numbered
 * when the project already has a view called that ("Application Logs 2"), so
 * Done does not meet `duplicate_saved_search_name` unless the user picks a
 * taken name.
 */
export function freeViewName(base: string, taken: readonly string[]): string {
  const names = new Set(taken);
  if (!names.has(base)) return base;
  for (let n = 2; ; n += 1) {
    const candidate = `${base} ${n}`;
    if (!names.has(candidate)) return candidate;
  }
}
