import { useQuery } from "@apollo/client/react";
import { NotificationSettingsDocument } from "@/graphql/definitions";
import { PRIMED_WORKSPACE_READ } from "@/common/lib/fetch-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface NotificationSettingsView {
  deployFailed: boolean;
}

const defaults: NotificationSettingsView = {
  deployFailed: true,
};

export interface UseNotificationSettingsResult {
  settings: NotificationSettingsView;
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
}

/**
 * Reads the CALLER's own deploy-notification preferences for the CURRENT
 * workspace (backend/internal/notifications, w3/m9 + w4/m128). Preferences are
 * stored and applied per workspace, so the panel asks about the workspace it is
 * showing rather than whichever one the server would pick as the default — the
 * gap that let a member turn deploy email off and keep receiving it from their
 * other workspaces. A caller who never customized them gets the server default.
 * Loading until a workspace is selected, so the switch never shows, or saves,
 * another one's preference.
 */
export function useNotificationSettings(): UseNotificationSettingsResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, refetch } = useQuery(
    NotificationSettingsDocument,
    {
      variables: { ownerId: currentWorkspaceId },
      skip: !resolved,
      ...PRIMED_WORKSPACE_READ,
      // Under "all" a refused read's null would be cached without its error,
      // and the next mount would draw it as the default, ready to save.
      errorPolicy: "none",
    },
  );

  const raw = data?.notificationSettings;
  const settings: NotificationSettingsView = raw
    ? {
        deployFailed: raw.deployFailed ?? defaults.deployFailed,
      }
    : defaults;

  return {
    settings,
    loading: !resolved || (loading && !raw),
    error,
    refetch,
  };
}
