import { useCallback } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import {
  SetEnvironmentDatabasesDocument,
  SetEnvironmentKeyValuesDocument,
  SetEnvironmentServicesDocument,
  SetSandboxGroupEnvironmentDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { inEnvironment } from "@/features/environments/lib/link-id";
import {
  aclBearing,
  placementErrorMessage,
  servicesHeldByEnvGroups,
} from "@/features/environments/lib/placement";
import { environmentMemberIds } from "@/features/environments/lib/unread-resources";
import {
  readPlacement,
  rereadPlacement,
  type WorkspacePlacement,
} from "@/features/environments/lib/workspace-placement";
import {
  rowEnvironment,
  type MoveCandidate,
} from "@/features/environments/lib/move-candidates";
import { FILTER_KIND_BY_RESOURCE } from "@/features/projects/lib/resource-filter";
import {
  PROJECT_RESOURCE_KINDS,
  type ProjectResourceKind,
} from "@/features/projects/types";

export interface MoveOutcome {
  moved: MoveCandidate[];
  /** Why each of the others did not move, by candidate key. */
  refused: ReadonlyMap<string, string>;
}

/**
 * Moves resources into one environment with bex-api's membership writes, and
 * answers for each one whether it moved: Move Services' write, and each row
 * menu's Move (w1/m764). A write replaces a whole member list, so a move first
 * reads where everything is now, and throws with nothing written when it
 * cannot.
 *
 * A refusal depends on the environment a resource leaves (a protected one, for
 * example, needs an Admin), so each kind is written once per environment it
 * comes from, and a refusal holds back only the resources that share it. A
 * service an env group in its environment links is the one refusal that names
 * its services (w1/191): those stay, and the rest of their write is sent
 * again without them. Sandbox groups are written one at a time. What is here
 * in the read afterwards has moved, whatever its write answered.
 */
export function useMoveServices() {
  const { t } = useTranslations();
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  const ownerId = currentWorkspaceId ?? "";
  const notAdmin = useCapabilities().denied("can_manage");

  return useCallback(
    async (
      targetId: string,
      selection: readonly MoveCandidate[],
    ): Promise<MoveOutcome> => {
      const before = await readPlacement(client, ownerId);
      const target = environmentIn(before, targetId);
      const environmentOf = rowEnvironment(before.environments);
      const failures = new Map<MoveCandidate, unknown>();

      await Promise.all([
        ...PROJECT_RESOURCE_KINDS.map(async (kind) => {
          const batches = new Map<string | undefined, MoveCandidate[]>();
          for (const candidate of selection) {
            if (candidate.row.kind !== kind) continue;
            const source = environmentOf(candidate.row)?.id;
            batches.set(source, [...(batches.get(source) ?? []), candidate]);
          }
          const membersOf = (environment: EnvironmentView) =>
            environmentMemberIds(environment)[FILTER_KIND_BY_RESOURCE[kind]];
          // What the next write adds to; null once that is unknown.
          let members: string[] | null = membersOf(target);
          for (let batch of batches.values()) {
            while (batch.length > 0) {
              try {
                members ??= membersOf(
                  environmentIn(await readPlacement(client, ownerId), targetId),
                );
                const wanted: string[] = [
                  ...new Set([...members, ...batch.map(({ row }) => row.id)]),
                ];
                await WRITE_MEMBERS[kind](client, targetId, wanted);
                members = wanted;
                batch = [];
              } catch (error) {
                // Part of it may have landed, and adding the next batch to the
                // old list would take that out again.
                members = null;
                const held = servicesHeldByEnvGroups(error);
                const rest = batch.filter(({ row }) => !held.has(row.id));
                const retry = rest.length > 0 && rest.length < batch.length;
                for (const candidate of batch) {
                  if (!retry || !rest.includes(candidate)) {
                    failures.set(candidate, error);
                  }
                }
                batch = retry ? rest : [];
              }
            }
          }
        }),
        ...selection
          .filter(({ row }) => row.kind === "sandboxgroup")
          .map(async (candidate) => {
            try {
              await client.mutate({
                mutation: SetSandboxGroupEnvironmentDocument,
                variables: {
                  id: candidate.row.id,
                  environmentId: targetId,
                  ownerId,
                },
              });
            } catch (error) {
              failures.set(candidate, error);
            }
          }),
      ]);

      const environmentNow = await rereadPlacement(
        client,
        ownerId,
        selection.map(({ row }) => row),
        t,
      );
      for (const candidate of failures.keys()) {
        if (inEnvironment(environmentNow?.(candidate.row)?.id, targetId)) {
          failures.delete(candidate);
        }
      }

      return {
        moved: selection.filter((candidate) => !failures.has(candidate)),
        refused: new Map(
          [...failures].map(([{ key, row }, error]) => {
            const source = environmentOf(row);
            return [
              key,
              notAdmin &&
              source &&
              aclBearing(source) &&
              isForbiddenError(error)
                ? t("environments.moveNeedsAdmin", { environment: source.name })
                : placementErrorMessage(
                    error,
                    t("environments.moveFailed", { count: 1 }),
                    t,
                  ),
            ];
          }),
        ),
      };
    },
    [client, notAdmin, ownerId, t],
  );
}

function environmentIn(
  { environments }: WorkspacePlacement,
  id: string,
): EnvironmentView {
  const environment = environments.find((e) => inEnvironment(id, e.id));
  if (!environment) throw new Error(`environment ${id} is gone`);
  return environment;
}

/** Replaces an environment's members of one kind. */
const WRITE_MEMBERS: Record<
  ProjectResourceKind,
  (client: ApolloClient, id: string, ids: string[]) => Promise<unknown>
> = {
  service: (client, id, serviceIds) =>
    client.mutate({
      mutation: SetEnvironmentServicesDocument,
      variables: { id, serviceIds },
    }),
  database: (client, id, databaseIds) =>
    client.mutate({
      mutation: SetEnvironmentDatabasesDocument,
      variables: { id, databaseIds },
    }),
  keyvalue: (client, id, keyValueIds) =>
    client.mutate({
      mutation: SetEnvironmentKeyValuesDocument,
      variables: { id, keyValueIds },
    }),
};
