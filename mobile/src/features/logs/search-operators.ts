import type { LogApiError, LogFilters } from "./types";

/**
 * Render's log search operators (render.com/docs/logging) with the names people
 * type, read as the dashboard reads them
 * (dashboard/src/features/logs/lib/log-search-operators.ts). Both test suites
 * assert log-search-operator-vectors.json, beside the dashboard's tests.
 */
const OPERATORS = {
  level: "level",
  method: "method",
  statusCode: "status_code",
  host: "host",
  path: "path",
  instance: "instance",
} as const;

export type SearchField = keyof typeof OPERATORS;

const SEARCH_FIELDS = Object.keys(OPERATORS) as SearchField[];

const fieldNamed = new Map<string, SearchField>(
  SEARCH_FIELDS.map((field) => [OPERATORS[field], field]),
);

/** Whether bex-api has request lines of a service: those of a web service, on
 * the plans above Hobby. What is not known yet does not rule them out. */
export function hasRequestLines(
  type: string | null | undefined,
  plan: string | null,
): boolean {
  return (type ?? "web_service") === "web_service" && plan !== "hobby";
}

/**
 * The fields a search can name: a request line adds its method, status code,
 * host and path to the level and the instance.
 */
export function searchFields({
  requests,
  instances,
}: {
  requests: boolean;
  instances: boolean;
}): SearchField[] {
  return SEARCH_FIELDS.filter((field) => {
    if (field === "level") return true;
    return field === "instance" ? instances : requests;
  });
}

/** The operators by the names people type: `level, status_code`. */
export function operatorNames(fields: readonly SearchField[]): string {
  return fields.map((field) => OPERATORS[field]).join(", ");
}

// A space inside a slash-delimited expression never starts another operator,
// including while the closing slash is still being typed.
const SEARCH_TERM = /\/(?:\\.|[^\\/])*(?:\/(?=\s|$)|$)|\S+/g;
const OPERATOR_TERM = /^([A-Za-z_]+):(\S+)$/;

/**
 * Splits a search into its operators and the text left between them. A name
 * outside `fields` and an operator with no value stay text, and the last of a
 * repeated operator counts.
 */
export function parseSearchOperators(
  text: string,
  fields: readonly SearchField[] = SEARCH_FIELDS,
): { text: string; filters: Partial<Record<SearchField, string>> } {
  const filters: Partial<Record<SearchField, string>> = {};
  let rest = "";
  let from = 0;
  for (const term of text.matchAll(SEARCH_TERM)) {
    const match = OPERATOR_TERM.exec(term[0]);
    const field = match && fieldNamed.get(match[1].toLowerCase());
    if (!match || !field || !fields.includes(field)) continue;
    filters[field] = match[2];
    rest += text.slice(from, term.index).trimEnd();
    from = term.index + term[0].length;
  }
  return { text: from ? (rest + text.slice(from)).trim() : text, filters };
}

/** Whether bex-api refused the search itself: an expression that is none, or an
 * instance that cannot exist. */
export function isInvalidSearch(error: LogApiError): boolean {
  return (
    error.code === "invalid_filter" &&
    /\binvalid (\w+ filter|instance ID)\b/.test(error.message)
  );
}

/** What a search asks bex-api for, in history and in the live stream alike. */
export function searchFilters(
  typed: string,
  resource: string,
  fields: readonly SearchField[],
): Partial<LogFilters> {
  const { text, filters } = parseSearchOperators(typed, fields);
  const query: Partial<LogFilters> = text ? { text, textMode: "display" } : {};
  for (const field of fields) {
    const value = filters[field];
    if (value)
      query[field] = [
        field === "instance" ? instanceId(value, resource) : value,
      ];
  }
  return query;
}

/** bex-api takes an instance's whole id, not the slug that the dashboard shows
 * beside a line. */
function instanceId(value: string, resource: string): string {
  return /^\w+$/.test(value) ? `${resource}-${value}` : value;
}
