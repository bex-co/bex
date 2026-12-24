import { useCallback, useEffect, useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { useAccountId } from "@/common/hooks/use-account-id";
import {
  browserPushSubscription,
  browserSupportsPush,
  choseBrowserPush,
  serverListsThisBrowser,
  subscribeBrowserPush,
  syncBrowserPush,
  unsubscribeBrowserPush,
} from "@/features/notifications/lib/browser-push";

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
  account: string,
  workspace: string,
  vapidPublicKey: string,
  serverAvailable: boolean,
): Promise<WebPushStatus> {
  if (!browserSupportsPush()) return "unsupported";
  if (!serverAvailable || !vapidPublicKey) return "unconfigured";
  if (Notification.permission === "denied") return "denied";
  // A sign-in may still be resuming alerts, or dropping another account's.
  await syncBrowserPush(client, account);
  if (!(await browserPushSubscription())) return "prompt";
  // The browser's subscription may serve other workspaces only, or another
  // account. When the server cannot say, what this browser remembers stands,
  // so that alerts can still be turned off.
  const on =
    (await serverListsThisBrowser(client, workspace)) ??
    choseBrowserPush(account, workspace);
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
  const account = useAccountId();
  const [status, setStatus] = useState<WebPushStatus>("busy");
  const [lastAction, setLastAction] = useState<WebPushAction>("subscribe");
  useEffect(() => {
    if (account === null || workspace === null) return;
    let cancelled = false;
    void probeWebPushStatus(
      client,
      account,
      workspace,
      vapidPublicKey,
      serverAvailable,
    ).then((next) => {
      if (!cancelled) setStatus(next);
    });
    return () => {
      cancelled = true;
    };
  }, [client, account, workspace, serverAvailable, vapidPublicKey]);

  const subscribe = useCallback(async () => {
    if (!browserSupportsPush() || !vapidPublicKey) return false;
    if (account === null || workspace === null) return false;
    setLastAction("subscribe");
    setStatus("busy");
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") {
        setStatus(permission === "denied" ? "denied" : "prompt");
        return false;
      }
      await subscribeBrowserPush(client, vapidPublicKey, account, [workspace]);
      setStatus("subscribed");
      return true;
    } catch {
      setStatus("error");
      return false;
    }
  }, [client, vapidPublicKey, account, workspace]);

  const unsubscribe = useCallback(async () => {
    if (account === null || workspace === null) return false;
    setLastAction("unsubscribe");
    setStatus("busy");
    try {
      await unsubscribeBrowserPush(client, account, workspace);
      setStatus("prompt");
      return true;
    } catch {
      setStatus("error");
      return false;
    }
  }, [client, account, workspace]);

  // The action an "error" status came from, so the panel can offer it again.
  const failedAction = status === "error" ? lastAction : null;
  return { status, failedAction, subscribe, unsubscribe };
}
