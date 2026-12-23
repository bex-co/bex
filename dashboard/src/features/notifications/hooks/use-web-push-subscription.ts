import { useCallback, useEffect, useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient, useMutation } from "@apollo/client/react";
import {
  browserPushSubscription,
  browserSupportsPush,
} from "@/features/notifications/lib/browser-push";
import {
  NotificationWebPushSubscriptionsDocument,
  RegisterNotificationWebPushSubscriptionDocument,
  UnregisterNotificationWebPushSubscriptionDocument,
} from "@/graphql/definitions";

const browserIdKey = "bex.webpush.browserId";

export type WebPushStatus =
  | "unsupported"
  | "unconfigured"
  | "denied"
  | "prompt"
  | "subscribed"
  | "busy"
  | "error";

function readBrowserId(): string {
  let id = window.localStorage.getItem(browserIdKey);
  if (id && /^[A-Za-z0-9][A-Za-z0-9._:-]{0,199}$/.test(id)) {
    return id;
  }
  id = `wp-${crypto.randomUUID()}`;
  window.localStorage.setItem(browserIdKey, id);
  return id;
}

function urlBase64ToUint8Array(value: string): Uint8Array {
  const padding = "=".repeat((4 - (value.length % 4)) % 4);
  const raw = atob((value + padding).replace(/-/g, "+").replace(/_/g, "/"));
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

/**
 * Whether the browser's subscription is the signed-in account's. One another
 * account left here is not, and reads as off. When the server cannot say, the
 * browser's own answer stands, so that it can still be turned off.
 */
async function ownsSubscription(client: ApolloClient): Promise<boolean> {
  try {
    const { data } = await client.query({
      query: NotificationWebPushSubscriptionsDocument,
      fetchPolicy: "network-only",
    });
    const rows = data?.notificationWebPushSubscriptions;
    if (!rows) return true;
    const browserId = readBrowserId();
    return rows.some((row) => row?.browserId === browserId);
  } catch {
    return true;
  }
}

async function probeWebPushStatus(
  client: ApolloClient,
  vapidPublicKey: string,
  serverAvailable: boolean,
): Promise<WebPushStatus> {
  if (!browserSupportsPush()) return "unsupported";
  if (!serverAvailable || !vapidPublicKey) return "unconfigured";
  if (Notification.permission === "denied") return "denied";
  if (!(await browserPushSubscription())) return "prompt";
  return (await ownsSubscription(client)) ? "subscribed" : "prompt";
}

export type WebPushAction = "subscribe" | "unsubscribe";

export function useWebPushSubscription(
  vapidPublicKey: string,
  serverAvailable: boolean,
) {
  const client = useApolloClient();
  const [status, setStatus] = useState<WebPushStatus>("busy");
  const [lastAction, setLastAction] = useState<WebPushAction>("subscribe");
  const [register] = useMutation(
    RegisterNotificationWebPushSubscriptionDocument,
  );
  const [unregister] = useMutation(
    UnregisterNotificationWebPushSubscriptionDocument,
  );

  useEffect(() => {
    let cancelled = false;
    void probeWebPushStatus(client, vapidPublicKey, serverAvailable).then(
      (next) => {
        if (!cancelled) setStatus(next);
      },
    );
    return () => {
      cancelled = true;
    };
  }, [client, serverAvailable, vapidPublicKey]);

  const subscribe = useCallback(async () => {
    if (!browserSupportsPush() || !vapidPublicKey) return false;
    setLastAction("subscribe");
    setStatus("busy");
    try {
      const permission = await Notification.requestPermission();
      if (permission !== "granted") {
        setStatus(permission === "denied" ? "denied" : "prompt");
        return false;
      }
      const registration =
        await navigator.serviceWorker.register("/push-sw.js");
      const key = urlBase64ToUint8Array(vapidPublicKey);
      const applicationServerKey = new ArrayBuffer(key.byteLength);
      new Uint8Array(applicationServerKey).set(key);
      const sub = await registration.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey,
      });
      const json = sub.toJSON();
      if (!json.endpoint || !json.keys?.p256dh || !json.keys.auth) {
        setStatus("error");
        return false;
      }
      await register({
        variables: {
          browserId: readBrowserId(),
          endpoint: json.endpoint,
          p256dh: json.keys.p256dh,
          auth: json.keys.auth,
        },
      });
      setStatus("subscribed");
      return true;
    } catch {
      setStatus("error");
      return false;
    }
  }, [register, vapidPublicKey]);

  const unsubscribe = useCallback(async () => {
    setLastAction("unsubscribe");
    setStatus("busy");
    try {
      // Server first: if it fails (e.g. a dropped connection) the browser
      // subscription is still intact and a retry finishes the job, instead of
      // leaving the server delivering to a subscription the browser dropped.
      await unregister({ variables: { browserId: readBrowserId() } });
      const sub = await browserPushSubscription();
      await sub?.unsubscribe();
      setStatus("prompt");
      return true;
    } catch {
      setStatus("error");
      return false;
    }
  }, [unregister]);

  // The action an "error" status came from, so the panel can offer it again.
  const failedAction = status === "error" ? lastAction : null;
  return { status, failedAction, subscribe, unsubscribe };
}
