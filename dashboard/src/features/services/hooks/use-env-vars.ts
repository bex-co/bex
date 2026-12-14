import { useCallback, useEffect, useMemo, useState } from "react";
import { useQuery, useMutation, useApolloClient } from "@apollo/client/react";
import { toast } from "sonner";
import {
  EnvVarKeysDocument,
  EnvVarValueDocument,
  SetEnvVarDocument,
  DeleteEnvVarDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { compareEnvName } from "@/features/services/lib/env-sort";
import { pageIdentity } from "@/features/services/lib/page-identity";
import { revealedValue } from "@/features/services/lib/secret-store";
import type { EnvVarKey } from "@/features/services/types";

// bex-api's env-vars GraphQL is Render dashboard-shaped (docs/ADR006-bex-api.md#env-vars):
// the paged `envVars` query selects keys only (values are fetched per key via
// service.envVar(key), "Show secret"), and every write rolls the pods — there is
// no separate deploy step, so the toast says the service is redeploying.

const PAGE_SIZE = 100;

type RawEnvVar = {
  id: string | null;
  key: string | null;
  // Optional on the type, not just nullable: a response cached before w4/m120
  // has no such field at all, and "absent" is a different state from "empty"
  // (see EnvVarKey.managedBy).
  managedBy?: string | null;
};

type RawPageItem = {
  envVar: RawEnvVar | null;
  cursor: string | null;
} | null;

function mapPage(raw: Array<RawPageItem> | null | undefined) {
  const items = (raw ?? []).filter((item): item is NonNullable<RawPageItem> =>
    Boolean(item?.envVar?.key),
  );
  const keys = items
    .map((item) => item.envVar)
    .filter(
      (envVar): envVar is RawEnvVar & { key: string } => envVar?.key != null,
    )
    .map((envVar) => ({
      id: envVar.id ?? envVar.key,
      key: envVar.key,
      ...("managedBy" in envVar ? { managedBy: envVar.managedBy } : {}),
    }));
  return { items, keys };
}

function uniqueKeys(keys: EnvVarKey[]): EnvVarKey[] {
  return [...new Map(keys.map((key) => [key.id, key])).values()].sort((a, b) =>
    compareEnvName(a.key, b.key),
  );
}

/**
 * The keys' first page, the read the Environment page makes: its loading frame
 * looks for the same read in Apollo's cache (w1/211).
 */
export function envVarKeysFirstPage(serviceId: string) {
  return { serviceId, limit: PAGE_SIZE };
}

/** How many keys a page of the list holds, as useEnvVarKeys counts them. */
export function envVarKeyCount(raw: Array<RawPageItem> | null | undefined) {
  return mapPage(raw).keys.length;
}

export interface UseEnvVarKeysResult {
  keys: EnvVarKey[];
  /**
   * No list read yet, or its later pages still being read. A list Apollo's
   * cache already holds (an earlier visit) is not loading while
   * cache-and-network refreshes it: the page draws it, an empty one as its
   * empty state (default-options.ts, w1/211).
   */
  loading: boolean;
  error: Error | undefined;
  /** Re-run the keys query, resolving to the fresh (key-sorted) list. */
  refetch: () => Promise<EnvVarKey[]>;
}

/**
 * Reads every page of a service's env-var keys. Keys only — no values are
 * selected by the list query.
 */
export function useEnvVarKeys(serviceId: string): UseEnvVarKeysResult {
  const client = useApolloClient();
  const { data, loading, error, refetch } = useQuery(EnvVarKeysDocument, {
    variables: envVarKeysFirstPage(serviceId),
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const first = useMemo(() => mapPage(data?.envVars), [data?.envVars]);
  const firstPageID = pageIdentity(serviceId, first.items);
  const [tail, setTail] = useState<{
    pageID: string;
    keys: EnvVarKey[];
    error?: Error;
  }>({ pageID: "", keys: [] });

  const fetchTail = useCallback(
    async (items: Array<NonNullable<RawPageItem>>) => {
      const tail: EnvVarKey[] = [];
      let page = items;
      let priorCursor = "";
      while (page.length === PAGE_SIZE) {
        const cursor = page.at(-1)?.cursor ?? "";
        if (!cursor || cursor === priorCursor) break;
        priorCursor = cursor;
        const result = await client.query({
          query: EnvVarKeysDocument,
          variables: { serviceId, cursor, limit: PAGE_SIZE },
          fetchPolicy: "network-only",
          errorPolicy: "none",
        });
        const mapped = mapPage(result.data?.envVars);
        tail.push(...mapped.keys);
        page = mapped.items;
      }
      return tail;
    },
    [client, serviceId],
  );

  useEffect(() => {
    let active = true;
    if (first.items.length < PAGE_SIZE) return () => undefined;
    void fetchTail(first.items)
      .then((keys) => {
        if (active) setTail({ pageID: firstPageID, keys });
      })
      .catch((err: unknown) => {
        if (active)
          setTail({
            pageID: firstPageID,
            keys: [],
            error: err instanceof Error ? err : new Error(String(err)),
          });
      });
    return () => {
      active = false;
    };
  }, [fetchTail, first.items, firstPageID]);

  const refetchKeys = useCallback(async () => {
    const res = await refetch({
      ...envVarKeysFirstPage(serviceId),
      cursor: undefined,
    });
    const fresh = mapPage(res.data?.envVars);
    const keys = await fetchTail(fresh.items);
    setTail({ pageID: pageIdentity(serviceId, fresh.items), keys });
    return uniqueKeys([...fresh.keys, ...keys]);
  }, [fetchTail, refetch, serviceId]);

  const currentTail = tail.pageID === firstPageID ? tail : undefined;
  const tailKeys = currentTail?.keys;
  const paging = first.items.length === PAGE_SIZE && currentTail == null;
  const keys = useMemo(
    () => uniqueKeys([...first.keys, ...(tailKeys ?? [])]),
    [first.keys, tailKeys],
  );

  return {
    keys,
    loading: (loading && data === undefined) || paging,
    error: error ?? currentTail?.error,
    refetch: refetchKeys,
  };
}

/**
 * Returns a function that fetches a single variable's value on demand (the
 * dashboard's "Show secret"): `service(id){ envVar(key){ value } }`. Network-only
 * so a revealed value is always fresh; throws on an authz/store error so the row
 * can surface it.
 */
export function useRevealEnvVar(serviceId: string) {
  const client = useApolloClient();
  return useCallback(
    async (key: string): Promise<string> => {
      const res = await client.query({
        query: EnvVarValueDocument,
        variables: { id: serviceId, key },
        fetchPolicy: "network-only",
        errorPolicy: "none",
      });
      return revealedValue(res.data?.service?.envVar?.value);
    },
    [client, serviceId],
  );
}

export interface UseEnvVarMutationsResult {
  /** Add or update one variable (merges into the set); resolves true on success. */
  setVar: (
    key: string,
    value: string,
    generateValue?: boolean,
  ) => Promise<boolean>;
  /** Remove one variable; resolves true on success. */
  deleteVar: (key: string) => Promise<boolean>;
  /** A write is in flight (disable the form while true). */
  busy: boolean;
}

/**
 * Wires the env-var write mutations (`setEnvVar` / `deleteEnvVar`), refetching
 * the keys after each write and toasting the result. Every write rolls the
 * service's pods, so the success toast says the change is redeploying rather than
 * implying an instant apply.
 */
export function useEnvVarMutations(
  serviceId: string,
  refetch: () => Promise<EnvVarKey[]>,
): UseEnvVarMutationsResult {
  const { t } = useTranslations();
  const [setEnvVar] = useMutation(SetEnvVarDocument);
  const [deleteEnvVar] = useMutation(DeleteEnvVarDocument);
  const [busy, setBusy] = useState(false);

  const setVar = useCallback(
    async (key: string, value: string, generateValue = false) => {
      setBusy(true);
      try {
        await setEnvVar({
          variables: {
            serviceId,
            key,
            value: generateValue ? undefined : value,
            generateValue: generateValue || undefined,
          },
        });
        await refetch();
        toast.success(t("services.envSaveSuccess", { key }), {
          description: t("services.envRolloutNote"),
        });
        return true;
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("services.envSaveError", { key })),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [serviceId, setEnvVar, refetch, t],
  );

  const deleteVar = useCallback(
    async (key: string) => {
      setBusy(true);
      try {
        await deleteEnvVar({ variables: { serviceId, key } });
        await refetch();
        toast.success(t("services.envDeleteSuccess", { key }), {
          description: t("services.envRolloutNote"),
        });
        return true;
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("services.envDeleteError", { key })),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [serviceId, deleteEnvVar, refetch, t],
  );

  return { setVar, deleteVar, busy };
}
