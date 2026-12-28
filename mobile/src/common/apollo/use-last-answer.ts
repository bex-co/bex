import { useRef } from "react";
import type { ErrorLike } from "@apollo/client";
import { isUnavailableItemError } from "./error-code";

type Answer<Data> = {
  data: Data | undefined;
  error?: ErrorLike | undefined;
};

/** `stale`: some of `data` is older than the read that failed with `error`. */
type LastAnswer<Data> = Answer<Data> & { stale: boolean };

/**
 * What a screen shows of a query with `errorPolicy: "all"`. A read that failed
 * has no `data`, and null for a field that alone could not be read. Neither may
 * empty the screen: `data` stays as it was last answered for the same
 * variables, with `error` beside it until a read answers. That holds also where
 * nothing was ever read, so a screen that shows a spinner for `loading` shows it
 * for `loading && !error`: a failed read is retried at every poll.
 *
 * To show, never to act on: hasAuthoritativeCurrentEvidence reads the query
 * itself. Nothing is kept once the server says that the caller has no such
 * item, nor when AccessBoundary unmounts the screen, for a lost access or
 * another workspace. `isAnswer` names the errors that are such an answer, for a
 * query with more of them.
 */
export function useLastAnswer<Data extends object>(
  query: Answer<Data> & { variables: object; loading: boolean },
  isAnswer: (error: unknown) => boolean = isUnavailableItemError,
): LastAnswer<Data> {
  const variables = JSON.stringify(query.variables);
  const last = useRef<LastAnswer<Data> & { variables?: string }>({
    data: undefined,
    stale: false,
  });
  const kept =
    last.current.variables === variables && !isAnswer(query.error)
      ? last.current
      : undefined;
  // The next read is on its way: the failure before it is still the last word.
  const error = query.error ?? (query.loading ? kept?.error : undefined);
  const data = error ? fill(query.data, kept?.data) : query.data;
  const stale = query.error
    ? Object.entries(kept?.data ?? {}).some(
        ([field, value]) =>
          value != null && query.data?.[field as keyof Data] == null,
      )
    : Boolean(error && kept?.stale);
  last.current = { variables, data, error, stale };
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
