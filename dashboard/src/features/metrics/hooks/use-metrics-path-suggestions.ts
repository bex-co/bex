import { useQuery } from "@apollo/client/react";
import { MetricsPathFilterSuggestionsDocument } from "@/graphql/definitions";
import { useDebounce } from "@/common/hooks/use-debounce";
import { useLastAnswer } from "@/common/hooks/use-last-answer";

/** Render asks again this long after the last keystroke (its `Ne`). */
const SEARCH_DEBOUNCE_MS = 500;

/**
 * The pattern Render's Path picker asks for: every path (`*`) while its box
 * is empty, else the typed text, with a trailing `*` unless it has one.
 */
export function pathSuggestionPattern(text: string): string {
  const typed = text.trim();
  if (typed === "") return "*";
  return typed.includes("*") ? typed : `${typed}*`;
}

/**
 * Paths the service recently answered that match the Path filter's box —
 * bex-api's `metricsPathFilterSuggestions`, read from the request-log store
 * (w34-routine/m587) — for Render's Path picker (w6/m870). Asked 500 ms after
 * typing stops, as Render's is. A read that fails (no log store) leaves the
 * list empty, and while another pattern loads the last answer stays.
 */
export function useMetricsPathSuggestions(
  resource: string,
  text: string,
  { skip = false }: { skip?: boolean } = {},
): string[] {
  const pattern = useDebounce(pathSuggestionPattern(text), SEARCH_DEBOUNCE_MS);
  const { data } = useQuery(MetricsPathFilterSuggestionsDocument, {
    variables: { query: { serviceIDs: [resource], paths: [pattern] } },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const answered =
    data?.metricsPathFilterSuggestions?.paths?.filter(
      (path): path is string => !!path,
    ) ?? null;
  return useLastAnswer(resource, answered) ?? [];
}
