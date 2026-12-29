import { useCallback, useEffect, useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { type SignIn, useSignIn } from "@/common/hooks/use-account-id";
import {
  browserPushSubscription,
  browserSupportsPush,
  choseBrowserPush,
  preloadBrowserPush,
  serverListsThisBrowser,
  subscribeBrowserPush,
  syncBrowserPush,
  unsubscribeBrowserPush,
} from "@/features/notifications/lib/browser-push";
import { failedWriteKey } from "@/common/lib/graphql-error";

export type WebPushStatus =
  | "unsupported"
  | "unconfigured"
  | "denied"
  | "prompt"
  | "subscribed"
  | "busy"
  | "error";

async function probeWebPushStatus(
  client: ApolloClient,
  signIn: SignIn,
  workspace: string,
  vapidPublicKey: string,
  serverAvailable: boolean,
): Promise<WebPushStatus> {
  if (!browserSupportsPush()) return "unsupported";
  if (!serverAvailable || !vapidPublicKey) return "unconfigured";
  if (Notification.permission === "denied") return "denied";
  preloadBrowserPush();
  // A sign-in may still be resuming alerts, or dropping another account's.
  await syncBrowserPush(client, signIn);
  if (!(await browserPushSubscription())) return "prompt";
  // The browser's subscription may serve other workspaces only, or another
  // account. When the server cannot say, what this browser remembers stands,
  // so that alerts can still be turned off.
  const on =
    (await serverListsThisBrowser(client, workspace)) ??
    choseBrowserPush(signIn.account, workspace);
  return on ? "subscribed" : "prompt";
}

export type WebPushAction = "subscribe" | "unsubscribe";

/** This browser's alerts from `workspace`. Give a component one workspace for
 *  its lifetime (a `key`), so an action started for one never lands on another. */
export function useWebPushSubscription(
  workspace: string | null,
  vapidPublicKey: string,
  serverAvailable: boolean,
) {
  const client = useApolloClient();
  const signIn = useSignIn();
  const [status, setStatus] = useState<WebPushStatus>("busy");
  const [lastAction, setLastAction] = useState<WebPushAction>("subscribe");
  // What an "error" status says: the action failed, or got no answer in time.
  const [errorKey, setErrorKey] = useState<
    "notifications.webPushError" | "common.outcomeUnknown"
  >("notifications.webPushError");
  useEffect(() => {
    if (signIn === null || workspace === null) return;
    let cancelled = false;
    void probeWebPushStatus(
      client,
      signIn,
      workspace,
      vapidPublicKey,
      serverAvailable,
    ).then((next) => {
      if (!cancelled) setStatus(next);
    });
    return () => {
      cancelled = true;
    };
  }, [client, signIn, workspace, serverAvailable, vapidPublicKey]);

  const subscribe = useCallback(async () => {
    if (!browserSupportsPush() || !vapidPublicKey) return false;
    if (signIn === null || workspace === null) return false;
    setLastAction("subscribe");
    setStatus("busy");
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") {
        setStatus(permission === "denied" ? "denied" : "prompt");
        return false;
      }
      await subscribeBrowserPush(client, vapidPublicKey, signIn, [workspace]);
      setStatus("subscribed");
      return true;
    } catch (err) {
      setErrorKey(failedWriteKey(err, "notifications.webPushError"));
      setStatus("error");
      return false;
    }
  }, [client, vapidPublicKey, signIn, workspace]);

  const unsubscribe = useCallback(async () => {
    if (signIn === null || workspace === null) return false;
    setLastAction("unsubscribe");
    setStatus("busy");
    try {
      await unsubscribeBrowserPush(client, signIn.account, workspace);
      setStatus("prompt");
      return true;
    } catch (err) {
      setErrorKey(failedWriteKey(err, "notifications.webPushError"));
      setStatus("error");
      return false;
    }
  }, [client, signIn, workspace]);

  // The action an "error" status came from, so the panel can offer it again.
  const failedAction = status === "error" ? lastAction : null;
  return { status, errorKey, failedAction, subscribe, unsubscribe };
}
