import type { ApolloClient } from "@apollo/client";
import {
  NotificationWebPushSubscriptionsDocument,
  PushNotificationSettingsDocument,
  RegisterNotificationWebPushSubscriptionDocument,
  UnregisterNotificationWebPushSubscriptionDocument,
} from "@/graphql/definitions";

/**
 * This browser's push subscription, and whose alerts it carries
 * (docs/ADR012-auth.md § 8c-2). A browser holds one subscription, which
 * outlives any session, so `localStorage` keeps two facts beside it: the
 * account it was made for, and every account that turned alerts on here. A
 * sign-out drops the subscription and keeps the choice; the same account's
 * next sign-in turns alerts back on, and another account's sign-in drops a
 * subscription that is not its own.
 */

/** Names this browser to bex-api. Kept through a sign-out: a new one each time
 *  would leave rows that count toward the member's 10-browser limit. */
const BROWSER_ID_KEY = "bex.webpush.browserId";
const BROWSER_ID = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,199}$/;
/** The account the current subscription was made for. */
const HOLDER_KEY = "bex.webpush.account";
/** `<prefix><account>`: that account turned alerts on in this browser. */
const CHOICE_PREFIX = "bex.webpush.on:";

/** How long a sign-out waits for the browser to drop its push subscription. */
export const DROP_BROWSER_PUSH_TIMEOUT_MS = 2000;

export function browserSupportsPush(): boolean {
  return (
    typeof window !== "undefined" &&
    "serviceWorker" in navigator &&
    "PushManager" in window &&
    "Notification" in window
  );
}

/** This browser's own push subscription, whichever account turned it on. */
export async function browserPushSubscription(): Promise<PushSubscription | null> {
  const registration =
    await navigator.serviceWorker.getRegistration("/push-sw.js");
  return (await registration?.pushManager.getSubscription()) ?? null;
}

function readLocal(key: string): string | null {
  try {
    return window.localStorage.getItem(key) || null;
  } catch {
    return null;
  }
}

function forgetLocal(key: string): void {
  try {
    window.localStorage.removeItem(key);
  } catch {
    // Storage blocked: nothing was kept.
  }
}

function browserId(): string {
  const kept = window.localStorage.getItem(BROWSER_ID_KEY);
  if (kept && BROWSER_ID.test(kept)) return kept;
  const id = `wp-${crypto.randomUUID()}`;
  window.localStorage.setItem(BROWSER_ID_KEY, id);
  return id;
}

function rememberPush(account: string): void {
  window.localStorage.setItem(HOLDER_KEY, account);
  window.localStorage.setItem(CHOICE_PREFIX + account, "1");
}

function urlBase64ToBuffer(value: string): ArrayBuffer {
  const padding = "=".repeat((4 - (value.length % 4)) % 4);
  const raw = atob((value + padding).replace(/-/g, "+").replace(/_/g, "/"));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out.buffer;
}

/**
 * Whether bex-api lists this browser for the signed-in account, or null when
 * it cannot say.
 */
export async function serverListsThisBrowser(
  client: ApolloClient,
): Promise<boolean | null> {
  try {
    const { data } = await client.query({
      query: NotificationWebPushSubscriptionsDocument,
      fetchPolicy: "network-only",
    });
    const rows = data?.notificationWebPushSubscriptions;
    if (!rows) return null;
    const id = browserId();
    return rows.some((row) => row?.browserId === id);
  } catch {
    return null;
  }
}

/**
 * Subscribe this browser and register it for `account`, which the browser must
 * already permit. A subscription bex-api did not take is dropped again, so
 * none is left that no account owns.
 */
export async function subscribeBrowserPush(
  client: ApolloClient,
  vapidPublicKey: string,
  account: string,
): Promise<void> {
  await navigator.serviceWorker.register("/push-sw.js");
  // `register` answers while the worker is still installing, and Chrome
  // subscribes only through an active one.
  const registration = await navigator.serviceWorker.ready;
  const sub = await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: urlBase64ToBuffer(vapidPublicKey),
  });
  try {
    const { endpoint, keys } = sub.toJSON();
    if (!endpoint || !keys?.p256dh || !keys.auth) {
      throw new Error("the browser gave an incomplete push subscription");
    }
    await client.mutate({
      mutation: RegisterNotificationWebPushSubscriptionDocument,
      variables: {
        browserId: browserId(),
        endpoint,
        p256dh: keys.p256dh,
        auth: keys.auth,
      },
    });
    rememberPush(account);
  } catch (error) {
    await sub.unsubscribe().catch(() => {});
    throw error;
  }
}

/** Turn this browser's alerts off for `account`, and leave them off. */
export async function unsubscribeBrowserPush(
  client: ApolloClient,
  account: string | null,
): Promise<void> {
  // Server first: if it fails (e.g. a dropped connection) the browser
  // subscription is still intact and a retry finishes the job, instead of
  // leaving the server delivering to a subscription the browser dropped.
  await client.mutate({
    mutation: UnregisterNotificationWebPushSubscriptionDocument,
    variables: { browserId: browserId() },
  });
  await (await browserPushSubscription())?.unsubscribe();
  forgetLocal(HOLDER_KEY);
  if (account !== null) forgetLocal(CHOICE_PREFIX + account);
}

/** A resume the browser refused without a click, and the key to retry with. */
export interface RefusedResume {
  vapidPublicKey: string;
}

async function matchPushToAccount(
  client: ApolloClient,
  account: string,
): Promise<RefusedResume | null> {
  if (!browserSupportsPush()) return null;
  const sub = await browserPushSubscription();
  if (sub) {
    const holder = readLocal(HOLDER_KEY);
    if (holder === account) return null;
    if (holder === null) {
      // Made before the holder was kept, or by a sign-out that then failed.
      const listed = await serverListsThisBrowser(client);
      if (listed) rememberPush(account);
      if (listed !== false) return null;
    }
    await sub.unsubscribe();
    forgetLocal(HOLDER_KEY);
  }
  if (readLocal(CHOICE_PREFIX + account) === null) return null;
  // Blocked in the browser's own settings: Notifications says so.
  if (Notification.permission === "denied") return null;
  const { data } = await client.query({
    query: PushNotificationSettingsDocument,
    errorPolicy: "all",
  });
  const vapidPublicKey = data?.webPushVapidPublicKey;
  if (!data?.webPushAvailable || !vapidPublicKey) return null;
  if (Notification.permission === "granted") {
    try {
      await subscribeBrowserPush(client, vapidPublicKey, account);
      return null;
    } catch (error) {
      const refused =
        error instanceof DOMException && error.name === "NotAllowedError";
      // Anything else is a failure to retry at the next page load.
      if (!refused) return null;
    }
  }
  // Asked once: the person turns alerts on again, or leaves them off.
  forgetLocal(CHOICE_PREFIX + account);
  return { vapidPublicKey };
}

let matched: { account: string; result: Promise<RefusedResume | null> } | null =
  null;

/**
 * Make this browser's subscription `account`'s own, once per document and
 * sign-in: resume the alerts it turned on here, or drop another account's.
 * Never rejects. Resolves to what a browser that wants a click refused.
 */
export function syncBrowserPush(
  client: ApolloClient,
  account: string,
): Promise<RefusedResume | null> {
  if (matched?.account !== account) {
    matched = {
      account,
      result: matchPushToAccount(client, account).catch(() => null),
    };
  }
  return matched.result;
}

/**
 * The browser id a sign-out unregisters, or null when no account's
 * subscription is here. It forgets the holder, so that if the sign-out then
 * fails, the next page load registers the browser again.
 */
export function releaseBrowserPush(): string | null {
  if (readLocal(HOLDER_KEY) === null) return null;
  forgetLocal(HOLDER_KEY);
  return readLocal(BROWSER_ID_KEY);
}

/**
 * Drop this browser's push subscription at a sign-out, so it shows no more of
 * the account's alerts. It needs no session, so it works however the session
 * ended: where the sign-out's report did not unregister the browser, the push
 * service refuses the endpoint and bex-api prunes its row at the next delivery
 * (docs/runbooks/web-push.md §4).
 *
 * Best effort: it never throws and never holds a sign-out past
 * `DROP_BROWSER_PUSH_TIMEOUT_MS`.
 */
export async function dropBrowserPush(): Promise<void> {
  matched = null;
  if (!browserSupportsPush()) return;
  forgetLocal(HOLDER_KEY);
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    await Promise.race([
      browserPushSubscription().then((sub) => sub?.unsubscribe()),
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, DROP_BROWSER_PUSH_TIMEOUT_MS);
      }),
    ]);
  } catch {
    // The sign-out goes ahead.
  } finally {
    clearTimeout(timer);
  }
}
