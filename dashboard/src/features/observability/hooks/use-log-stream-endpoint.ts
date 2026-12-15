import { useQuery } from "@apollo/client/react";
import { LogStreamSettingsDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * Whether the workspace has a default log stream endpoint, as Render's log
 * explorer reads its owner's `logEndpoint` to decide whether to suggest one
 * (w6/m1100). It reads the same `logStreamSettings` the Observability page
 * does, from the cache when that page already read it. Undefined while it
 * loads, when the read fails and with no workspace: an explorer then
 * suggests no log stream, since it cannot tell whether one is set.
 */
export function useHasLogStreamEndpoint(): boolean | undefined {
  const { currentWorkspaceId } = useWorkspace();
  const { data, error } = useQuery(LogStreamSettingsDocument, {
    variables: { ownerId: currentWorkspaceId },
    skip: currentWorkspaceId == null,
    errorPolicy: "all",
  });
  const settings = data?.logStreamSettings;
  if (error || !settings) return undefined;
  return Boolean(settings.endpoint);
}
