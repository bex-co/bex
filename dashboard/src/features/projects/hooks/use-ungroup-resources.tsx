import { useCallback, useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { useRouter } from "@tanstack/react-router";
import { toast } from "sonner";
import {
  EnvGroupsDocument,
  MoveEnvGroupDocument,
  SetProjectDatabasesDocument,
  SetProjectKeyValuesDocument,
  SetProjectServicesDocument,
  SetSandboxGroupEnvironmentDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { MovedToast } from "@/features/environments/components/moved-toast";
import { placementErrorMessage } from "@/features/environments/lib/placement";
import {
  readPlacement,
  rereadPlacement,
} from "@/features/environments/lib/workspace-placement";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import {
  PROJECT_RESOURCE_KINDS,
  type ProjectResourceKind,
  type ResourceRow,
} from "@/features/projects/types";

export interface UngroupResources {
  /**
   * Take the rows, all in one of this project's environments, out of their
   * environment and the project. Resolves the rows that left.
   */
  ungroup: (
    project: Pick<ProjectView, "id" | "name">,
    rows: readonly ResourceRow[],
  ) => Promise<ResourceRow[]>;
  ungrouping: boolean;
}

/**
 * Render's Move to the workspace, which ungroups the selection. Services,
 * Postgres and Key Value leave by their project's member list, so that is read
 * first and nothing is written when it cannot be; a sandbox group leaves its
 * environment, and an env group becomes the workspace's.
 *
 * A row that is in no environment in the read afterwards has left, whatever
 * its write answered. That read answers the project's members together with
 * its environments', so every list on screen shows it leave at once. The
 * route's loader reruns too: Project Settings counts the project's resources
 * from it.
 *
 * The project's write only drops members, which bex-api allows: it refuses to
 * add one that is in none of the project's environments (w1/m764).
 */
export function useUngroupResources(): UngroupResources {
  const { t } = useTranslations();
  const client = useApolloClient();
  const router = useRouter();
  const { currentWorkspaceId } = useWorkspace();
  const ownerId = currentWorkspaceId ?? "";
  const [ungrouping, setUngrouping] = useState(false);

  const ungroup = useCallback<UngroupResources["ungroup"]>(
    async (project, rows) => {
      setUngrouping(true);
      try {
        const failures = await writeUngrouped(
          client,
          ownerId,
          project.id,
          rows,
        );
        const environmentNow = await rereadPlacement(client, ownerId, rows, t);
        for (const row of failures.keys()) {
          if (environmentNow && !environmentNow(row)) failures.delete(row);
        }
        // Its answer leaves out the group's new revision.
        if (rows.some((row) => row.kind === "envgroup")) {
          client
            .refetchQueries({ include: [EnvGroupsDocument] })
            .catch(() => undefined);
        }
        void router.invalidate().catch(() => undefined);

        const left = rows.filter((row) => !failures.has(row));
        if (left.length > 0) {
          toast.success(<MovedToast rows={left} project={project} />);
        }
        const failed = t("environments.moveFailed", { count: failures.size });
        const reasons = [...failures.values()].map((error) =>
          placementErrorMessage(error, failed, t),
        );
        for (const reason of new Set(reasons)) toast.error(reason);
        return left;
      } catch (error) {
        // Only the read before the first write throws: nothing was written.
        toast.error(
          mutationErrorMessage(
            error,
            t("environments.moveFailed", { count: rows.length }),
          ),
        );
        return [];
      } finally {
        setUngrouping(false);
      }
    },
    [client, ownerId, router, t],
  );

  return { ungroup, ungrouping };
}

/** Writes each row's ungrouping and returns the ones that failed. */
async function writeUngrouped(
  client: ApolloClient,
  ownerId: string,
  projectId: string,
  rows: readonly ResourceRow[],
): Promise<Map<ResourceRow, unknown>> {
  const { projects } = await readPlacement(client, ownerId);
  const project = projects.find((p) => p.id === projectId);
  if (!project) throw new Error(`project ${projectId} is gone`);

  const failures = new Map<ResourceRow, unknown>();
  const attempt = async (
    batch: readonly ResourceRow[],
    write: () => Promise<unknown>,
  ) => {
    try {
      if (batch.length > 0) await write();
    } catch (error) {
      for (const row of batch) failures.set(row, error);
    }
  };
  await Promise.all([
    ...PROJECT_RESOURCE_KINDS.map((kind) => {
      const batch = rows.filter((row) => row.kind === kind);
      const leaving = new Set(batch.map((row) => row.id));
      return attempt(batch, () =>
        WRITE_MEMBERS[kind](
          client,
          projectId,
          idsOf(kind, project).filter((id) => !leaving.has(id)),
        ),
      );
    }),
    ...rows
      .filter((row) => row.kind === "envgroup")
      .map((row) =>
        attempt([row], () =>
          client.mutate({
            mutation: MoveEnvGroupDocument,
            // The workspace's, in no environment.
            variables: { id: row.id, environmentId: "" },
          }),
        ),
      ),
    ...rows
      .filter((row) => row.kind === "sandboxgroup")
      .map((row) =>
        attempt([row], () =>
          client.mutate({
            mutation: SetSandboxGroupEnvironmentDocument,
            variables: { id: row.id, environmentId: null, ownerId },
          }),
        ),
      ),
  ]);
  return failures;
}

/** A project's members of one kind. */
function idsOf(kind: ProjectResourceKind, project: ProjectView): string[] {
  if (kind === "service") return project.serviceIds;
  if (kind === "database") return project.databaseIds;
  return project.keyValueIds;
}

/** Replaces a project's members of one kind. */
const WRITE_MEMBERS: Record<
  ProjectResourceKind,
  (client: ApolloClient, id: string, ids: string[]) => Promise<unknown>
> = {
  service: (client, id, serviceIds) =>
    client.mutate({
      mutation: SetProjectServicesDocument,
      variables: { id, serviceIds },
    }),
  database: (client, id, databaseIds) =>
    client.mutate({
      mutation: SetProjectDatabasesDocument,
      variables: { id, databaseIds },
    }),
  keyvalue: (client, id, keyValueIds) =>
    client.mutate({
      mutation: SetProjectKeyValuesDocument,
      variables: { id, keyValueIds },
    }),
};
