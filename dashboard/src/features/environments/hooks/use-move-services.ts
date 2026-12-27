import { useCallback } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import {
  MoveEnvironmentResourcesDocument,
  SetEnvironmentDatabasesDocument,
  SetEnvironmentKeyValuesDocument,
  SetEnvironmentServicesDocument,
  SetSandboxGroupEnvironmentDocument,
} from "@/graphql/definitions";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import {
  graphQLErrorCodes,
  isForbiddenError,
  isNotFoundError,
} from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { inEnvironment } from "@/features/environments/lib/link-id";
import {
  aclBearing,
  ENV_GROUP_MOVE_LINKED_SERVICES_CODE,
  placementErrorMessage,
  PROTECTED_PLACEMENT_CODE,
  SERVICE_MOVE_LINKED_ENV_GROUPS_CODE,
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
  /** One refusal reason for a batch, including an interrupted batch. */
  failure?: string;
}

/**
 * An existing destination accepts a multi-resource selection in one batch.
 * Single moves and moves after creating a destination keep the existing
 * membership writes and their per-resource outcomes.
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
      destination: "existing" | "created" = "existing",
    ): Promise<MoveOutcome> => {
      if (destination === "existing" && selection.length > 1) {
        return moveBatch(client, ownerId, targetId, selection, t);
      }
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
                  // The API refuses a blank ownerId: with no workspace, send
                  // none.
                  ownerId: ownerId || undefined,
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

const BATCH_VALIDATION_CODES = new Set([
  "BAD_REQUEST",
  "FORBIDDEN",
  PROTECTED_PLACEMENT_CODE,
  SERVICE_MOVE_LINKED_ENV_GROUPS_CODE,
  ENV_GROUP_MOVE_LINKED_SERVICES_CODE,
]);

async function moveBatch(
  client: ApolloClient,
  ownerId: string,
  targetId: string,
  selection: readonly MoveCandidate[],
  t: Translate,
): Promise<MoveOutcome> {
  const rows = selection.map(({ row }) => row);
  try {
    await client.mutate({
      mutation: MoveEnvironmentResourcesDocument,
      variables: {
        environmentId: targetId,
        resourceIds: rows.map(({ id }) => id),
      },
    });
  } catch (error) {
    const validationRefusal =
      isNotFoundError(error) ||
      graphQLErrorCodes(error).some((code) => BATCH_VALIDATION_CODES.has(code));
    const placement = validationRefusal
      ? null
      : await rereadPlacement(client, ownerId, rows, t);
    const moved: MoveCandidate[] = [];
    const refused = new Map<string, string>();
    const reason = placementErrorMessage(
      error,
      t("environments.moveFailed", { count: selection.length }),
      t,
    );
    for (const candidate of selection) {
      if (inEnvironment(placement?.(candidate.row)?.id, targetId)) {
        moved.push(candidate);
      } else {
        refused.set(candidate.key, reason);
      }
    }
    return { moved, refused, failure: refused.size > 0 ? reason : undefined };
  }
  await rereadPlacement(client, ownerId, rows, t);
  return { moved: [...selection], refused: new Map() };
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
