import type { LogFilters, StructuredFilterKey } from "@/features/logs/types";

/**
 * Render's log search fields (render.com/docs/logging), each by the name a
 * `name:value` term spells, in the order its search box's "Add a filter" menu
 * lists them (its `log-filters-*.js` example-value table).
 */
export const SEARCH_FIELDS = [
  "level",
  "method",
  "statusCode",
  "host",
  "path",
  "instance",
] as const satisfies readonly StructuredFilterKey[];

/** The name each field's operator spells. */
export const SEARCH_FIELD_NAMES: Record<StructuredFilterKey, string> = {
  level: "level",
  method: "method",
  statusCode: "status_code",
  host: "host",
  path: "path",
  instance: "instance",
};

/**
 * The example values "Add a filter" shows beside each field: Render's table,
 * its first four values and `, ...` when it has more. A service's verified
 * domains replace `[domain name]` (hostExample).
 */
export const SEARCH_FIELD_EXAMPLES: Record<StructuredFilterKey, string> = {
  level: "info, debug, warning, error, ...",
  method: "GET, POST, PATCH, DELETE, ...",
  statusCode: "200, 404, 500, ...",
  host: "[domain name]",
  path: "/, /index.html, ...",
  instance: "lqtnn, 22nrk, sn5g9, jjfpc, ...",
};

/**
 * The `host` field's example for a service's verified domains, as Render's
 * `formatLabelValue` writes it (its `log-filters-*.js`, read 2026-12-09): the
 * first domain while there are one or two, the first two and `...` past
 * that. Undefined with none, where `[domain name]` stays (w4/817).
 */
export function hostExample(
  domains: readonly string[] | undefined,
): string | undefined {
  if (!domains || domains.length === 0) return undefined;
  return domains.length > 2
    ? [...domains.slice(0, 2), "..."].join(", ")
    : domains[0];
}

/**
 * The fields a log view's search offers, as Render's do per log type:
 * application lines carry a level and an instance, and request lines add the
 * method, status code, host and path. An explorer whose lines name no
 * instance (Render's `shouldDisplayInstanceId: false`: a Postgres, a Key
 * Value or a sandbox) offers no `instance:` (w4/824).
 */
export function searchFields(
  requestLines: boolean,
  { instances = true }: { instances?: boolean } = {},
): readonly StructuredFilterKey[] {
  return SEARCH_FIELDS.filter(
    (key) =>
      (requestLines || key === "level" || key === "instance") &&
      (instances || key !== "instance"),
  );
}

// A `name:value` term filters on that field instead of matching text, with
// the value's literal, `*` wildcard or `/RE2/` semantics the server already
// implements (w8/176); `instance:` takes an instance alone (w6/362). Typed into
// the search box they used to be sent as literal text and matched nothing
// (w4/538).
const SEARCH_OPERATORS = new Map(
  SEARCH_FIELDS.map((key) => [SEARCH_FIELD_NAMES[key], key]),
);

// A space inside a slash-delimited expression never starts another field,
// including while the closing slash is still being typed.
const SEARCH_TERM = /\/(?:\\.|[^\\/])*(?:\/(?=\s|$)|$)|\S+/g;

/** When typing a colon, only the word immediately before it can start a chip. */
export function trailingSearchField(
  text: string,
  offered: readonly StructuredFilterKey[],
) {
  const word = text.match(SEARCH_TERM)?.at(-1);
  if (!word || !text.endsWith(word)) return;
  const field = SEARCH_OPERATORS.get(word.toLowerCase());
  if (field && offered.includes(field))
    return { field, rest: text.slice(0, -word.length).trimEnd() };
}

const OPERATOR_TERM = /^([A-Za-z_]+):(\S+)$/;

/**
 * Splits a search string into Render's field operators and the remaining
 * free text. An unknown `name:` stays text, and so does an operator with no
 * value or one outside `fields` (an explorer's own); a repeated operator
 * keeps its last value.
 */
export function parseSearchOperators(
  text: string,
  fields: readonly StructuredFilterKey[] = SEARCH_FIELDS,
): {
  text: string;
  filters: Partial<Pick<LogFilters, StructuredFilterKey>>;
} {
  const filters: Partial<Pick<LogFilters, StructuredFilterKey>> = {};
  // Keep the original slices between operators, including whitespace inside
  // literals and slash-delimited expressions. A field inside a regex is text.
  let rest = "";
  let from = 0;
  for (const term of text.matchAll(SEARCH_TERM)) {
    const match = OPERATOR_TERM.exec(term[0]);
    const key = match && SEARCH_OPERATORS.get(match[1].toLowerCase());
    if (!match || !key || !fields.includes(key)) continue;
    filters[key] = match[2];
    rest += text.slice(from, term.index).trimEnd();
    from = term.index + term[0].length;
  }
  return { text: from ? (rest + text.slice(from)).trim() : text, filters };
}
