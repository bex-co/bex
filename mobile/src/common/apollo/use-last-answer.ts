import { useRef } from "react";
import type { ErrorLike } from "@apollo/client";
import { isUnavailableItemError } from "./error-code";

type Answer<Data> = {
  data: Data | undefined;
  error?: ErrorLike | undefined;
};

/**
 * What a screen shows of a query with `errorPolicy: "all"`. A read that failed
 * has no `data`, and null for a field that alone could not be read. Neither may
 * empty the screen: `data` stays as it was last answered for the same
 * variables, with `error` beside it until a read answers.
 *
 * To show, never to act on: hasAuthoritativeCurrentEvidence reads the query
 * itself. Nothing is kept once the server says that the caller has no such
 * item, nor when AccessBoundary unmounts the screen, for a lost access or
 * another workspace.
 */
export function useLastAnswer<Data extends object>(
  query: Answer<Data> & { variables: object; loading: boolean },
): Answer<Data> {
  const variables = JSON.stringify(query.variables);
  const last = useRef<Answer<Data> & { variables?: string }>({
    data: undefined,
  });
  const kept =
    last.current.variables === variables && !isUnavailableItemError(query.error)
      ? last.current
      : undefined;
  // The next read is on its way: the failure before it is still the last word.
  const error =
    query.error ?? (query.loading && kept?.data ? kept.error : undefined);
  const data = error ? fill(query.data, kept?.data) : query.data;
  last.current = { variables, data, error };
  return last.current;
}

function fill<Data extends object>(
  data: Data | undefined,
  kept: Data | undefined,
): Data | undefined {
  if (!data || !kept) return data ?? kept;
  return Object.fromEntries(
    Object.entries(data).map(([field, value]) => [
      field,
      value ?? kept[field as keyof Data],
    ]),
  ) as Data;
}
