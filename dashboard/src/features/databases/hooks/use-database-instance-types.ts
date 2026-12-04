import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useCatalogRetry } from "@/common/hooks/use-catalog-retry";
import {
  DatabaseInstanceTypesDocument,
  type DatabaseInstanceTypesQuery,
} from "@/graphql/definitions";
import type { DatabaseInstanceTypeView } from "@/features/databases/types";

export interface UseDatabaseInstanceTypesResult {
  /** The Postgres catalog, in ladder order (empty while loading or on error). */
  instanceTypes: DatabaseInstanceTypeView[];
  loading: boolean;
  error: Error | undefined;
  /** Re-reads the catalog in place; busy in `retrying` (w4/m218). */
  retry: () => Promise<void>;
  retrying: boolean;
}

/**
 * Reads bex-api's `databaseInstanceTypes` (w5/m8, backed by lego/types/tiers'
 * Postgres family) — the create dialog's plan-picker source. A bex extension
 * (Render's dashboard hardcodes its own list), so there is nothing to poll
 * against; the default cache-first policy is fine. Never a hardcoded ladder
 * here — the plans come from the shared catalog.
 */
export function useDatabaseInstanceTypes(): UseDatabaseInstanceTypesResult {
  const { data, loading, error, refetch } = useQuery(
    DatabaseInstanceTypesDocument,
  );
  const { retry, retrying } = useCatalogRetry(refetch);

  const instanceTypes = useMemo(() => toDatabaseInstanceTypes(data), [data]);

  return { instanceTypes, loading, error, retry, retrying };
}

/** The catalog's plans as the dashboard reads them, in ladder order. */
export function toDatabaseInstanceTypes(
  data: DatabaseInstanceTypesQuery | undefined,
): DatabaseInstanceTypeView[] {
  return (data?.databaseInstanceTypes ?? [])
    .filter((t): t is NonNullable<typeof t> => t?.id != null)
    .map((t) => ({
      id: t.id!,
      name: t.name ?? t.id!,
      cpu: t.cpu ?? "",
      memory: t.memory ?? "",
      storageGB: t.storageGB ?? 0,
      maxStorageGB: t.maxStorageGB ?? null,
      supportsDiskAutoscaling: t.supportsDiskAutoscaling ?? false,
      supportsConnectionPooling: t.supportsConnectionPooling ?? false,
      maxReadReplicas: t.maxReadReplicas ?? 0,
      readReplicaMinStorageGB: t.readReplicaMinStorageGB ?? 0,
      supportsHighAvailability: t.supportsHighAvailability ?? false,
      monthlyUsd: t.monthlyUsd ?? "",
      storageMonthlyUsdPerGB: t.storageMonthlyUsdPerGB ?? "",
      maxConnections: t.maxConnections > 0 ? t.maxConnections : undefined,
    }));
}
