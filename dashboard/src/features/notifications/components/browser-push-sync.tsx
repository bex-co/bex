import { useEffect, useEffectEvent } from "react";
import { useApolloClient } from "@apollo/client/react";
import { toast } from "sonner";
import { useAccountId } from "@/common/hooks/use-account-id";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import {
  type RefusedResume,
  resumeBrowserPush,
  syncBrowserPush,
} from "@/features/notifications/lib/browser-push";

/** One toast, however often the effect runs. */
const TOAST_ID = "browser-push-resume";

/**
 * Makes the browser's alerts the signed-in account's (`syncBrowserPush`). A
 * browser that wants a click to turn them back on gets a toast with one.
 */
export function BrowserPushSync() {
  const client = useApolloClient();
  const account = useAccountId();
  const { t } = useTranslations();

  const enable = async (refused: RefusedResume, owner: string) => {
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") return;
      await resumeBrowserPush(client, refused, owner);
    } catch (cause) {
      toast.error(mutationErrorMessage(cause, t("notifications.webPushError")));
    }
  };
  const offer = useEffectEvent((refused: RefusedResume, owner: string) => {
    toast(t("notifications.webPushResumeRefused"), {
      id: TOAST_ID,
      duration: Infinity,
      closeButton: true,
      action: {
        label: t("notifications.webPushEnable"),
        onClick: () => void enable(refused, owner),
      },
    });
  });

  useEffect(() => {
    if (account === null) return;
    let cancelled = false;
    void syncBrowserPush(client, account).then((refused) => {
      if (refused && !cancelled) offer(refused, account);
    });
    return () => {
      cancelled = true;
      // The offer is this account's, not the next one's.
      toast.dismiss(TOAST_ID);
    };
  }, [client, account]);

  return null;
}
