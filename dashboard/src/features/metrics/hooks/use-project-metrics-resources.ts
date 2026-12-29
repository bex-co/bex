import { shownName } from "@/common/lib/utils/shown-name";
import { useMemo } from "react";
import { useProject } from "@/features/projects/hooks/use-project";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { useServices } from "@/features/services/hooks/use-services";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import {
  KEY_VALUE_TYPE,
  POSTGRES_TYPE,
  type ProjectResource,
} from "@/features/metrics/lib/project-metrics";

export interface UseProjectMetricsResourcesResult {
  /** The project's services, cron jobs, Postgres and Key Value. */
  resources: ProjectResource[];
  /** Each environment's name, by id. */
  environmentNames: ReadonlyMap<string, string>;
  /** A list has not answered yet. */
  loading: boolean;
  /** A list failed: what the project holds is not known. */
  failed: boolean;
}

/**
 * What a project's Service Metrics page knows of the project's resources
 * (w2/m853), as Render's page reads them from its project query: each one's
 * name, type and environment, joined from the project's and its
 * environments' member ids and the workspace's resource lists the app has
 * already read. None of these reads polls: another page's reader keeps them
 * fresh.
 */
export function useProjectMetricsResources(
  projectId: string,
): UseProjectMetricsResourcesResult {
  const project = useProject(projectId);
  const environments = useEnvironments(projectId, { poll: false });
  const services = useServices({ poll: false });
  const databases = useDatabases({ poll: false });
  const keyValues = useKeyValues({ poll: false });

  const resources = useMemo(() => {
    const environmentOf = new Map<string, string>();
    for (const env of environments.environments) {
      for (const id of [
        ...env.serviceIds,
        ...env.databaseIds,
        ...env.keyValueIds,
      ]) {
        environmentOf.set(id, env.id);
      }
    }
    const members = new Set([
      ...(project.project?.serviceIds ?? []),
      ...(project.project?.databaseIds ?? []),
      ...(project.project?.keyValueIds ?? []),
      ...environmentOf.keys(),
    ]);
    const out: ProjectResource[] = [];
    const add = (
      r: { id: string; name: string },
      type: string,
      environmentId?: string | null,
    ) => {
      if (!members.has(r.id)) return;
      out.push({
        id: r.id,
        name: shownName(r.name, r.id),
        type,
        environmentId: environmentOf.get(r.id) ?? environmentId ?? null,
      });
    };
    for (const s of services.services) add(s, s.type, s.environmentId);
    for (const d of databases.databases) add(d, POSTGRES_TYPE);
    for (const k of keyValues.keyValues) add(k, KEY_VALUE_TYPE);
    return out;
  }, [
    project.project,
    environments.environments,
    services.services,
    databases.databases,
    keyValues.keyValues,
  ]);

  const environmentNames = useMemo(
    () => new Map(environments.environments.map((e) => [e.id, e.name])),
    [environments.environments],
  );

  const reads = [project, environments, services, databases, keyValues];
  return {
    resources,
    environmentNames,
    loading: reads.some((read) => read.loading),
    failed: reads.some((read) => read.error != null),
  };
}
