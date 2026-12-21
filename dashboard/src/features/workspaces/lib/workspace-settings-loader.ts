import type { DocumentNode } from "graphql";
import { titleLoaderFetchPolicy } from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import type { RouterContext } from "@/common/types/router-context";
import { hasVerifiedSession } from "@/features/onboarding/lib/email-verification";
import { selectedWorkspaceId } from "@/features/workspaces/lib/selection";
import {
  AgentEnvironmentDocument,
  NotificationOverridesDocument,
  OwnerNotificationSettingsDocument,
  RegistryCredentialsWithCreatorsDocument,
  WorkspaceMembersDocument,
  WorkspaceOverlappingDeployPolicyDocument,
  WorkspacesDocument,
} from "@/graphql/definitions";

/**
 * Workspace Settings' loader (w36/m1149): the workspace list every card waits
 * on, then the reads of the cards every member may see, so a hover on the
 * Settings link warms the page and a direct load renders it instead of its
 * skeleton.
 *
 * Only reads bex-api lets every role make (`can_view`): Team's members,
 * Overlapping Deploy Policy, Notifications and their overrides, Agents'
 * environment and Registry Credentials. The cards that need more (Audit Logs
 * and invites `can_manage`, Build Pipeline billing, Agents' secrets,
 * repository environments and skills `can_create`) read for themselves once
 * the page knows the role, so a Viewer's load is refused nothing.
 *
 * Nothing at all without a session bex-api serves: one still walled behind
 * email verification is refused every request (w6/078, w6/079). The cards
 * read the workspace WorkspaceProvider selects (`selectedWorkspaceId`), so
 * a remembered workspace the caller has left is asked for nothing.
 */
export async function prefetchWorkspaceSettings({
  context,
  cause,
}: {
  context: Pick<RouterContext, "client" | "session" | "workspaceId">;
  cause: Parameters<typeof titleLoaderFetchPolicy>[0];
}): Promise<void> {
  if (!hasVerifiedSession(context.session)) return;
  const { client } = context;
  const workspaces = await client
    .query({
      query: WorkspacesDocument,
      fetchPolicy: "cache-first",
      errorPolicy: "none",
    })
    .then(
      (result) => result.data?.workspaces ?? [],
      () => [],
    );
  const ownerId = selectedWorkspaceId(
    context.workspaceId,
    workspaces.flatMap((workspace) => (workspace?.id ? [workspace.id] : [])),
  );
  if (!ownerId) return;
  const fetchPolicy = titleLoaderFetchPolicy(cause);
  const read =
    (document: DocumentNode, variables: Record<string, string>) => () =>
      client.query({
        query: document,
        variables,
        fetchPolicy,
        errorPolicy: "none",
      });
  await prefetchInParallel([
    read(WorkspaceOverlappingDeployPolicyDocument, { id: ownerId }),
    read(WorkspaceMembersDocument, { workspaceId: ownerId }),
    read(OwnerNotificationSettingsDocument, { ownerId }),
    read(NotificationOverridesDocument, { ownerId }),
    read(AgentEnvironmentDocument, { ownerId }),
    read(RegistryCredentialsWithCreatorsDocument, { ownerId }),
  ]);
}
