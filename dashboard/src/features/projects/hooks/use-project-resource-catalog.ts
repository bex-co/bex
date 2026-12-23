import { useServices } from "@/features/services/hooks/use-services";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import type { ProjectResourceCatalog } from "@/features/projects/lib/resource-filter";

/**
 * The three workspace resource lists a Project Overview joins its membership
 * against, plus whether each has answered (w4/m227). An unread or failed list
 * is unknown membership, never an empty one, so its environment must not say
 * "0 resources"; a list whose refresh failed keeps its last rows
 * (`useKeptAnswer`). `catalog.retry` re-reads only the failed lists.
 */
export function useProjectResourceCatalog() {
  const services = useServices();
  const databases = useDatabases();
  const keyValues = useKeyValues();
  const families = [
    ["services", services],
    ["databases", databases],
    ["keyvalues", keyValues],
  ] as const;
  const catalog: ProjectResourceCatalog = {
    pending: families.filter(([, list]) => list.loading).map(([kind]) => kind),
    failed: families.filter(([, list]) => list.error).map(([kind]) => kind),
    retry: () =>
      Promise.all(
        families.map(([, list]) => (list.error ? list.refetch() : null)),
      ),
  };
  return {
    services: services.services,
    databases: databases.databases,
    keyValues: keyValues.keyValues,
    refetchServices: services.refetch,
    refetchDatabases: databases.refetch,
    refetchKeyValues: keyValues.refetch,
    catalog,
  };
}
