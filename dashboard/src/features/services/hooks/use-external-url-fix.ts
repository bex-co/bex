import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useDebounce } from "@/common/hooks/use-debounce";
import {
  ExternalUrlDatabasesDocument,
  ExternalUrlKeyValuesDocument,
} from "@/graphql/definitions";
import {
  externalUrlKind,
  internalUrlFix,
  type ExternalUrlScope,
  type KeyValueHosts,
} from "@/features/services/lib/external-url";

/**
 * The Internal URL that replaces a value's External URL, or null (w1/m699).
 * The workspace's Postgres or Key Value list is read once the value has held
 * that kind of URL for a moment, and only then: a value that is no datastore
 * URL reads nothing. The lists are the workspace's own, filtered by bex-api
 * to what the member may read, so a URL of another workspace's datastore, or
 * of one the member may not read, finds nothing, and a refused read shows
 * nothing either.
 */
export function useExternalUrlFix(
  value: string,
  scope: ExternalUrlScope,
): string | null {
  const kind = useDebounce(externalUrlKind(value), 300);
  const variables = { ownerId: scope.ownerId };
  const databases = useQuery(ExternalUrlDatabasesDocument, {
    variables,
    skip: kind !== "postgres",
    errorPolicy: "all",
  });
  const keyValues = useQuery(ExternalUrlKeyValuesDocument, {
    variables,
    skip: kind !== "keyvalue",
    errorPolicy: "all",
  });
  const databaseList = databases.data?.databases;
  const keyValueList = keyValues.data?.keyValues;
  return useMemo(
    () =>
      kind
        ? internalUrlFix(value, scope, {
            databases: (databaseList ?? []).flatMap((db) => (db ? [db] : [])),
            keyValues: (keyValueList ?? []).flatMap((kv): KeyValueHosts[] =>
              kv?.id ? [{ ...kv, id: kv.id }] : [],
            ),
          })
        : null,
    [kind, value, scope, databaseList, keyValueList],
  );
}
