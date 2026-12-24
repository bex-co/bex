import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  PushNotificationSettingsDocument,
  UpdatePushNotificationSettingsDocument,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * Saves the caller's push policy in the selected workspace. The answer goes to
 * the cache entry of the workspace the save named, which may no longer be the
 * selected one when it arrives.
 */
export function useUpdatePushNotificationSettings() {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [busy, setBusy] = useState(false);
  const [mutate] = useMutation(UpdatePushNotificationSettingsDocument, {
    update: (cache, { data }, { variables }) => {
      if (!data?.updatePushNotificationSettings) return;
      const entry = {
        query: PushNotificationSettingsDocument,
        variables: { ownerId: variables?.ownerId ?? null },
      };
      const current = cache.readQuery(entry);
      cache.writeQuery({
        ...entry,
        data: {
          pushNotificationsAvailable:
            current?.pushNotificationsAvailable ?? false,
          webPushAvailable: current?.webPushAvailable ?? false,
          webPushVapidPublicKey: current?.webPushVapidPublicKey ?? null,
          pushEventUrgencies: current?.pushEventUrgencies ?? [],
          pushNotificationSettings: data.updatePushNotificationSettings,
        },
      });
    },
  });

  const update = useCallback(
    async (settings: PushNotificationSettingsInput) => {
      setBusy(true);
      try {
        await mutate({ variables: { settings, ownerId: currentWorkspaceId } });
        toast.success(t("notifications.pushSaved"));
        return true;
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("notifications.pushUpdateError")),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [mutate, t, currentWorkspaceId],
  );

  return { update, busy };
}
