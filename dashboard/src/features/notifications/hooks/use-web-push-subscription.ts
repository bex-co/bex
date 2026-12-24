import { useCallback, useEffect, useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { useAccountId } from "@/common/hooks/use-account-id";
import {
  browserPushSubscription,
  browserSupportsPush,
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
  account: string | null,
  vapidPublicKey: string,
  serverAvailable: boolean,
): Promise<WebPushStatus> {
  if (!browserSupportsPush()) return "unsupported";
  if (!serverAvailable || !vapidPublicKey) return "unconfigured";
  if (Notification.permission === "denied") return "denied";
  // A sign-in may still be resuming alerts, or dropping another account's.
  if (account !== null) await syncBrowserPush(client, account);
  if (!(await browserPushSubscription())) return "prompt";
  // One another account left here reads as off. When the server cannot say,
  // the browser's own answer stands, so that it can still be turned off.
  return (await serverListsThisBrowser(client)) === false
    ? "prompt"
    : "subscribed";
}

export type WebPushAction = "subscribe" | "unsubscribe";

export function useWebPushSubscription(
  vapidPublicKey: string,
  serverAvailable: boolean,
) {
  const client = useApolloClient();
  const account = useAccountId();
  const [status, setStatus] = useState<WebPushStatus>("busy");
  const [lastAction, setLastAction] = useState<WebPushAction>("subscribe");
  useEffect(() => {
    let cancelled = false;
    void probeWebPushStatus(
      client,
      account,
      vapidPublicKey,
      serverAvailable,
    ).then((next) => {
      if (!cancelled) setStatus(next);
    });
    return () => {
      cancelled = true;
    };
  }, [client, account, serverAvailable, vapidPublicKey]);

  const subscribe = useCallback(async () => {
    if (!browserSupportsPush() || !vapidPublicKey || account === null) {
      return false;
    }
    setLastAction("subscribe");
    setStatus("busy");
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") {
        setStatus(permission === "denied" ? "denied" : "prompt");
        return false;
      }
      await subscribeBrowserPush(client, vapidPublicKey, account);
      setStatus("subscribed");
      return true;
    } catch {
      setStatus("error");
      return false;
    }
  }, [client, vapidPublicKey, account]);

  const unsubscribe = useCallback(async () => {
    setLastAction("unsubscribe");
    setStatus("busy");
    try {
      await unsubscribeBrowserPush(client, account);
      setStatus("prompt");
      return true;
    } catch {
      setStatus("error");
      return false;
    }
  }, [client, account]);

  // The action an "error" status came from, so the panel can offer it again.
  const failedAction = status === "error" ? lastAction : null;
  return { status, failedAction, subscribe, unsubscribe };
}
