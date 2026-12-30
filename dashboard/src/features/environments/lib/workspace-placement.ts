import type { ApolloClient } from "@apollo/client";
import { toast } from "sonner";
import {
  EnvGroupScopeIndexDocument,
  EnvironmentsDocument,
  SandboxGroupsDocument,
  type EnvGroupScopeIndexQuery,
} from "@/graphql/definitions";
import type { Translate } from "@/common/hooks/use-translations";
import { nonNull } from "@/common/lib/non-null";
import { toSandboxGroupRow } from "@/features/projects/hooks/use-grouped-resources";
import type { ResourceRow } from "@/features/projects/types";
import {
  mapProjects,
  type ProjectView,
} from "@/features/projects/hooks/use-projects";
import {
  mapEnvironments,
  type EnvironmentView,
} from "@/features/environments/hooks/use-environments";
import { rowEnvironment } from "@/features/environments/lib/move-candidates";
import { settleInFlight } from "@/features/environments/lib/refresh-environments";

/** Where the workspace's resources are: its projects and their environments,
 *  each with its members. */
export interface WorkspacePlacement {
  projects: ProjectView[];
  environments: EnvironmentView[];
  /** Environment group id → linked service ids, from the scope index's
   *  `envGroups`. Optional so hand-built placements may omit it; an omitted
   *  map reads as no links. */
  envGroupServiceLinks?: ReadonlyMap<string, readonly string[]>;
}

/** The placement in an answer, or null while either list is missing: an
 *  unread list is never an empty one. */
export function mapPlacement(
  data: EnvGroupScopeIndexQuery | undefined,
  ownerId: string,
): WorkspacePlacement | null {
  if (!data?.projects || !data.workspaceEnvironments) return null;
  return {
    projects: mapProjects(data.projects, ownerId),
    environments: mapEnvironments(data.workspaceEnvironments),
    envGroupServiceLinks: new Map(
      (data.envGroups ?? []).map((group) => [group.id, group.serviceLinks]),
    ),
  };
}

/**
 * Read where everything is now, for a write that replaces a whole membership
 * list or to show one that landed. The answer reaches every list on screen
 * through the cache, each project's environments included. Reads already in
 * flight settle first (`settleInFlight`), so none lands later with the
 * placement from before a write; throws when the read fails.
 */
export async function readPlacement(
  client: ApolloClient,
  ownerId: string,
): Promise<WorkspacePlacement> {
  await settleInFlight(client, [
    EnvironmentsDocument,
    EnvGroupScopeIndexDocument,
  ]);
  const { data } = await client.query({
    query: EnvGroupScopeIndexDocument,
    variables: { ownerId },
    fetchPolicy: "network-only",
    context: { queryDeduplication: false },
  });
  const placement = mapPlacement(data, ownerId);
  if (!placement) throw new Error("workspace placement is incomplete");
  return placement;
}

/**
 * Read the placement again after a move. It shows the move in every section,
 * and the answer says which environment each moved row is in now, which
 * settles a write whose answer was lost or that stopped partway. A sandbox
 * group says where it is itself, so those are read too when one moved.
 *
 * Null when it cannot be read: a warning then offers to read again, which
 * never writes again.
 */
export async function rereadPlacement(
  client: ApolloClient,
  ownerId: string,
  rows: readonly ResourceRow[],
  t: Translate,
): Promise<((row: ResourceRow) => EnvironmentView | undefined) | null> {
  try {
    const [placement, groups] = await Promise.all([
      readPlacement(client, ownerId),
      rows.some((row) => row.kind === "sandboxgroup")
        ? client.query({
            query: SandboxGroupsDocument,
            variables: { ownerId },
            fetchPolicy: "network-only",
          })
        : null,
    ]);
    const environmentOf = rowEnvironment(placement.environments);
    const current = new Map(
      (groups?.data?.sandboxGroups ?? [])
        .filter(nonNull)
        .map((group) => [group.id, toSandboxGroupRow(group)]),
    );
    return (row) => environmentOf(current.get(row.id) ?? row);
  } catch {
    toast.warning(t("environments.moveRefreshFailed"), {
      action: {
        label: t("common.tryAgain"),
        onClick: () => void rereadPlacement(client, ownerId, rows, t),
      },
    });
    return null;
  }
}
