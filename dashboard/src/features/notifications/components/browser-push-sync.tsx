import { useEffect, useEffectEvent, useRef } from "react";
import { useApolloClient } from "@apollo/client/react";
import { toast } from "sonner";
import { type SignIn, useSignIn } from "@/common/hooks/use-account-id";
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
 * Makes the browser's alerts the signed-in account's, in the dashboard's
 * language (`syncBrowserPush`). A browser that wants a click to turn them back
 * on gets a toast with one.
 */
export function BrowserPushSync() {
  const client = useApolloClient();
  const signIn = useSignIn();
  const account = signIn?.account;
  const { t, i18n } = useTranslations();

  const enable = async (refused: RefusedResume, owner: SignIn) => {
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") return;
      await resumeBrowserPush(client, refused, owner);
    } catch (cause) {
      toast.error(mutationErrorMessage(cause, t("notifications.webPushError")));
    }
  };
  // The account an offer can be shown to: none once this is unmounted.
  const shownTo = useRef<string | undefined>(undefined);
  const offer = useEffectEvent((refused: RefusedResume, owner: SignIn) => {
    if (owner.account !== shownTo.current) return;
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
    if (signIn === null) return;
    // Another session or language does not take back this one's answer: the
    // browser says only once that it wants a click.
    void syncBrowserPush(client, signIn).then((refused) => {
      if (refused) offer(refused, signIn);
    });
  }, [client, signIn, i18n.language]);

  // The offer is this account's, whatever its session, and not the next one's.
  useEffect(() => {
    shownTo.current = account;
    return () => {
      shownTo.current = undefined;
      toast.dismiss(TOAST_ID);
    };
  }, [account]);

  return null;
}
