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
import {
  ENV_LIST_PAGE_SIZE,
  envVarKeysFirstPage,
  mapEnvVarPage,
  type RawEnvVarPageItem,
} from "@/features/services/lib/env-frame-helpers";
import { pageIdentity } from "@/features/services/lib/page-identity";
import { revealedValue } from "@/features/services/lib/secret-store";
import type { EnvVarKey } from "@/features/services/types";

// bex-api's env-vars GraphQL is Render dashboard-shaped (docs/ADR006-bex-api.md#env-vars):
// the paged `envVars` query selects keys only (values are fetched per key via
// service.envVar(key), "Show secret"), and every write rolls the pods — there is
// no separate deploy step, so the toast says the service is redeploying.

function uniqueKeys(keys: EnvVarKey[]): EnvVarKey[] {
  return [...new Map(keys.map((key) => [key.id, key])).values()].sort((a, b) =>
    compareEnvName(a.key, b.key),
  );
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
  const first = useMemo(() => mapEnvVarPage(data?.envVars), [data?.envVars]);
  const firstPageID = pageIdentity(serviceId, first.items);
  const [tail, setTail] = useState<{
    pageID: string;
    keys: EnvVarKey[];
    error?: Error;
  }>({ pageID: "", keys: [] });

  const fetchTail = useCallback(
    async (items: Array<NonNullable<RawEnvVarPageItem>>) => {
      const tail: EnvVarKey[] = [];
      let page = items;
      let priorCursor = "";
      while (page.length === ENV_LIST_PAGE_SIZE) {
        const cursor = page.at(-1)?.cursor ?? "";
        if (!cursor || cursor === priorCursor) break;
        priorCursor = cursor;
        const result = await client.query({
          query: EnvVarKeysDocument,
          variables: { serviceId, cursor, limit: ENV_LIST_PAGE_SIZE },
          fetchPolicy: "network-only",
          errorPolicy: "none",
        });
        const mapped = mapEnvVarPage(result.data?.envVars);
        tail.push(...mapped.keys);
        page = mapped.items;
      }
      return tail;
    },
    [client, serviceId],
  );

  useEffect(() => {
    let active = true;
    if (first.items.length < ENV_LIST_PAGE_SIZE) return () => undefined;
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
    const fresh = mapEnvVarPage(res.data?.envVars);
    const keys = await fetchTail(fresh.items);
    setTail({ pageID: pageIdentity(serviceId, fresh.items), keys });
    return uniqueKeys([...fresh.keys, ...keys]);
  }, [fetchTail, refetch, serviceId]);

  const currentTail = tail.pageID === firstPageID ? tail : undefined;
  const tailKeys = currentTail?.keys;
  const paging =
    first.items.length === ENV_LIST_PAGE_SIZE && currentTail == null;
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
 * dashboard's "Show secret"): `service(id){ envVar(key){ value } }`. `no-cache`
 * so a revealed value is always fresh and never cached; throws on an
 * authz/store error so the row can surface it.
 */
export function useRevealEnvVar(serviceId: string) {
  const client = useApolloClient();
  return useCallback(
    async (key: string): Promise<string> => {
      const res = await client.query({
        query: EnvVarValueDocument,
        variables: { id: serviceId, key },
        fetchPolicy: "no-cache",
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
