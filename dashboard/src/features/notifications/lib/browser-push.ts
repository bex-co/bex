import type { ApolloClient } from "@apollo/client";
import {
  NotificationWebPushSubscriptionsDocument,
  PushNotificationSettingsDocument,
} from "@/graphql/definitions";
import { createDeferredMutation } from "@/common/apollo/deferred-mutation";
import type { SignIn } from "@/common/hooks/use-account-id";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { DEFAULT_LANGUAGE } from "@/i18n";
import i18n from "@/i18n/init";

/**
 * This browser's push subscription, and whose alerts it carries
 * (docs/ADR012-auth.md § 8c-2). A browser holds one subscription, which
 * outlives any session and serves every workspace it is registered in, so
 * `localStorage` keeps two facts beside it: the account it was made for, and
 * the workspaces each account turned alerts on for here. A sign-out drops the
 * subscription and keeps the choice; the same account's next sign-in turns
 * alerts back on in those workspaces, and another account's sign-in drops a
 * subscription that is not its own, with the alerts it still shows.
 *
 * bex-api ends the registrations of a session that is revoked, from here or
 * from another device, so `localStorage` also keeps the session they were made
 * under, and each new session of the account registers them again.
 *
 * bex-api writes a browser's alerts in the language it was registered with, so
 * `localStorage` keeps that one too, and another language of the dashboard
 * registers the browser again as a new session does.
 */

/** Names this browser to bex-api. Kept through a sign-out: a new one each time
 *  would leave rows that count toward the member's 10-browser limit. */
const BROWSER_ID_KEY = "bex.webpush.browserId";
const BROWSER_ID = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,199}$/;
/** The account the current subscription was made for. */
const HOLDER_KEY = "bex.webpush.account";
/** The session the holder's workspaces were last registered under. */
const SESSION_KEY = "bex.webpush.session";
/** The language they were last registered with. */
const LANGUAGE_KEY = "bex.webpush.language";
/** `<prefix><account>`: the workspaces, as a JSON array of ids, that account
 *  turned alerts on for in this browser. */
const CHOICE_PREFIX = "bex.webpush.on:";
/** What an account's choice held before it named workspaces. */
const UNNAMED_CHOICE = "1";
/** The workspace of such a choice: the account's default one, which bex-api
 *  takes when none is named. */
const DEFAULT_WORKSPACE = "";
/** The holder's chosen workspaces still to be registered, as a JSON array. */
const PENDING_KEY = "bex.webpush.pending";

/** How long a sign-out waits for the browser to drop its push subscription. */
export const DROP_BROWSER_PUSH_TIMEOUT_MS = 2000;

const registerSubscription = createDeferredMutation(() =>
  import("@/graphql/documents/RegisterNotificationWebPushSubscriptionDocument").then(
    (m) => m.RegisterNotificationWebPushSubscriptionDocument,
  ),
);
const unregisterSubscription = createDeferredMutation(() =>
  import("@/graphql/documents/UnregisterNotificationWebPushSubscriptionDocument").then(
    (m) => m.UnregisterNotificationWebPushSubscriptionDocument,
  ),
);

/** For a page about to offer turning alerts on or off here. */
export function preloadBrowserPush(): void {
  registerSubscription.preload();
  unregisterSubscription.preload();
}

export function browserSupportsPush(): boolean {
  return (
    typeof window !== "undefined" &&
    "serviceWorker" in navigator &&
    "PushManager" in window &&
    "Notification" in window
  );
}

const pushRegistration = () =>
  navigator.serviceWorker.getRegistration("/push-sw.js");

/** This browser's own push subscription, whichever account turned it on. */
export async function browserPushSubscription(): Promise<PushSubscription | null> {
  const registration = await pushRegistration();
  return (await registration?.pushManager.getSubscription()) ?? null;
}

async function closeShownAlerts(): Promise<void> {
  const registration = await pushRegistration();
  const shown = (await registration?.getNotifications()) ?? [];
  for (const alert of shown) alert.close();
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

/** Whether the current subscription was registered under this very sign-in, in
 *  the dashboard's language. One that named no language gets the default. */
const registeredUnder = ({ account, session }: SignIn) =>
  readLocal(HOLDER_KEY) === account &&
  readLocal(SESSION_KEY) === session &&
  (readLocal(LANGUAGE_KEY) ?? DEFAULT_LANGUAGE) === i18n.language;

/** Forget whose the subscription is, and what was still to be registered for
 *  them: without a holder, every chosen workspace is registered again. */
function forgetHolder(): void {
  forgetLocal(HOLDER_KEY);
  forgetLocal(SESSION_KEY);
  forgetLocal(LANGUAGE_KEY);
  forgetLocal(PENDING_KEY);
}

function browserId(): string {
  const kept = window.localStorage.getItem(BROWSER_ID_KEY);
  if (kept && BROWSER_ID.test(kept)) return kept;
  const id = `wp-${crypto.randomUUID()}`;
  window.localStorage.setItem(BROWSER_ID_KEY, id);
  return id;
}

function readWorkspaces(key: string): string[] {
  const kept = readLocal(key);
  if (kept === null) return [];
  if (kept === UNNAMED_CHOICE) return [DEFAULT_WORKSPACE];
  try {
    const ids: unknown = JSON.parse(kept);
    return Array.isArray(ids) ? ids.filter((id) => typeof id === "string") : [];
  } catch {
    return [];
  }
}

function keepWorkspaces(key: string, workspaces: readonly string[]): void {
  if (workspaces.length === 0) forgetLocal(key);
  else window.localStorage.setItem(key, JSON.stringify(workspaces));
}

/** The workspaces `account` turned alerts on for in this browser. */
const chosenWorkspaces = (account: string) =>
  readWorkspaces(CHOICE_PREFIX + account);
const chooseWorkspaces = (account: string, workspaces: readonly string[]) =>
  keepWorkspaces(CHOICE_PREFIX + account, workspaces);

/** Whether `account` turned alerts on here for `workspace`, as far as this
 *  browser knows: an unnamed choice could be for any of them. */
export function choseBrowserPush(account: string, workspace: string): boolean {
  const chosen = chosenWorkspaces(account);
  return chosen.includes(workspace) || chosen.includes(DEFAULT_WORKSPACE);
}

function urlBase64ToBuffer(value: string): ArrayBuffer {
  const padding = "=".repeat((4 - (value.length % 4)) % 4);
  const raw = atob((value + padding).replace(/-/g, "+").replace(/_/g, "/"));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out.buffer;
}

/**
 * Whether bex-api lists this browser for the signed-in account in `workspace`,
 * or null when it cannot say.
 */
export async function serverListsThisBrowser(
  client: ApolloClient,
  workspace: string,
): Promise<boolean | null> {
  try {
    const { data } = await client.query({
      query: NotificationWebPushSubscriptionsDocument,
      variables: { ownerId: workspace || null },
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

/** This browser's subscription for `vapidPublicKey`, and whether it is new. */
async function ensureSubscription(
  vapidPublicKey: string,
): Promise<{ sub: PushSubscription; created: boolean }> {
  await navigator.serviceWorker.register("/push-sw.js");
  // `register` answers while the worker is still installing, and Chrome
  // subscribes only through an active one.
  const { pushManager } = await navigator.serviceWorker.ready;
  const options = {
    userVisibleOnly: true,
    applicationServerKey: urlBase64ToBuffer(vapidPublicKey),
  };
  const existing = await pushManager.getSubscription();
  try {
    return {
      sub: await pushManager.subscribe(options),
      created: existing === null,
    };
  } catch (error) {
    // The server's key was rotated since `existing` was made.
    const rotated =
      error instanceof DOMException && error.name === "InvalidStateError";
    if (!existing || !rotated) throw error;
    await existing.unsubscribe();
    return { sub: await pushManager.subscribe(options), created: true };
  }
}

async function registerBrowser(
  client: ApolloClient,
  sub: PushSubscription,
  workspace: string,
  language: string,
): Promise<void> {
  const { endpoint, keys } = sub.toJSON();
  if (!endpoint || !keys?.p256dh || !keys.auth) {
    throw new Error("the browser gave an incomplete push subscription");
  }
  await registerSubscription.send(client, {
    variables: {
      ownerId: workspace || null,
      browserId: browserId(),
      endpoint,
      p256dh: keys.p256dh,
      auth: keys.auth,
      language,
    },
  });
}

/**
 * Turn this browser's alerts on for the signed-in account in `workspaces`; the
 * browser must already permit them. A subscription that is new, or was not
 * registered under this session and in this language, is registered in every
 * workspace the account chose before too. A chosen workspace bex-api did not
 * take is tried again at the next page load, and one the account has left is
 * forgotten. Throws when none of `workspaces` took the browser; a new
 * subscription that no workspace took is dropped again.
 */
export async function subscribeBrowserPush(
  client: ApolloClient,
  vapidPublicKey: string,
  signIn: SignIn,
  workspaces: readonly string[],
): Promise<void> {
  const { sub, created } = await ensureSubscription(vapidPublicKey);
  const { account, session } = signIn;
  const { language } = i18n;
  const held = !created && registeredUnder(signIn);
  const wanted = [
    ...new Set([...workspaces, ...(held ? [] : chosenWorkspaces(account))]),
  ];
  const failures = new Map<string, unknown>();
  await Promise.all(
    wanted.map((workspace) =>
      registerBrowser(client, sub, workspace, language).catch(
        (error: unknown) => {
          failures.set(workspace, error);
        },
      ),
    ),
  );
  const turnedOn = workspaces.some((workspace) => !failures.has(workspace));
  const chosen = [
    ...new Set([...chosenWorkspaces(account), ...(turnedOn ? workspaces : [])]),
  ].filter((workspace) => !isForbiddenError(failures.get(workspace)));
  if (created && failures.size === wanted.length) {
    await sub.unsubscribe().catch(() => {});
  } else {
    const before = held ? readWorkspaces(PENDING_KEY) : [];
    keepWorkspaces(
      PENDING_KEY,
      chosen.filter(
        (workspace) =>
          failures.has(workspace) ||
          (before.includes(workspace) && !wanted.includes(workspace)),
      ),
    );
    window.localStorage.setItem(HOLDER_KEY, account);
    window.localStorage.setItem(SESSION_KEY, session);
    window.localStorage.setItem(LANGUAGE_KEY, language);
  }
  chooseWorkspaces(account, chosen);
  if (!turnedOn) throw failures.get(workspaces[0]);
}

/**
 * Turn this browser's alerts off for `account` in `workspace`, and leave them
 * off. The subscription goes with the last workspace that used it.
 */
export async function unsubscribeBrowserPush(
  client: ApolloClient,
  account: string,
  workspace: string,
): Promise<void> {
  // Server first: if it fails (e.g. a dropped connection) the browser
  // subscription is still intact and a retry finishes the job, instead of
  // leaving the server delivering to a subscription the browser dropped.
  await unregisterSubscription.send(client, {
    variables: { ownerId: workspace, browserId: browserId() },
  });
  let others = chosenWorkspaces(account).filter((id) => id !== workspace);
  if (others.includes(DEFAULT_WORKSPACE)) {
    // An unnamed choice was for this workspace if its registration is gone now.
    const listed = await serverListsThisBrowser(client, DEFAULT_WORKSPACE);
    if (listed === null) throw new Error("bex-api did not list this browser");
    if (!listed) others = others.filter((id) => id !== DEFAULT_WORKSPACE);
  }
  if (others.length === 0) {
    await (await browserPushSubscription())?.unsubscribe();
    forgetHolder();
  }
  chooseWorkspaces(account, others);
}

/** A resume the browser refused without a click, and what to retry it with. */
export interface RefusedResume {
  vapidPublicKey: string;
  workspaces: string[];
}

/** Resume, on a click, what the browser refused to resume without one. */
export async function resumeBrowserPush(
  client: ApolloClient,
  { vapidPublicKey, workspaces }: RefusedResume,
  signIn: SignIn,
): Promise<void> {
  // Chosen again first, so that a failure is retried at the next page load.
  chooseWorkspaces(signIn.account, workspaces);
  await subscribeBrowserPush(client, vapidPublicKey, signIn, workspaces);
}

async function matchPushToSignIn(
  client: ApolloClient,
  signIn: SignIn,
): Promise<RefusedResume | null> {
  if (!browserSupportsPush()) return null;
  const { account } = signIn;
  const workspaces = chosenWorkspaces(account);
  let missing = workspaces;
  const sub = await browserPushSubscription();
  if (sub) {
    const holder = readLocal(HOLDER_KEY);
    if (registeredUnder(signIn)) {
      const pending = readWorkspaces(PENDING_KEY);
      missing = workspaces.filter((workspace) => pending.includes(workspace));
      if (missing.length === 0) return null;
    }
    if (holder === null && workspaces.length === 0) {
      // Made before the holder was kept, when no workspace was named either.
      const listed = await serverListsThisBrowser(client, DEFAULT_WORKSPACE);
      if (listed) {
        window.localStorage.setItem(HOLDER_KEY, account);
        chooseWorkspaces(account, [DEFAULT_WORKSPACE]);
      }
      if (listed !== false) return null;
    }
    if (holder !== account) {
      // Another account's, or left by a sign-out that then failed. The alerts
      // it still shows go with it, as they do at a sign-out.
      await sub.unsubscribe();
      await closeShownAlerts().catch(() => {});
      forgetHolder();
    }
  }
  if (workspaces.length === 0) return null;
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
      await subscribeBrowserPush(client, vapidPublicKey, signIn, missing);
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
  registerSubscription.preload();
  return { vapidPublicKey, workspaces };
}

let matched: {
  session: string;
  language: string;
  result: Promise<RefusedResume | null>;
} | null = null;

/**
 * Make this browser's subscription the signed-in account's own, once per
 * document, session and language: resume the alerts it turned on here, register
 * them under a new session or in a new language, or drop another account's.
 * Never rejects. Resolves to what a browser that wants a click refused.
 */
export function syncBrowserPush(
  client: ApolloClient,
  signIn: SignIn,
): Promise<RefusedResume | null> {
  const { language } = i18n;
  if (matched?.session !== signIn.session || matched.language !== language) {
    // After the one before, so that the last language is the one bex-api keeps.
    const before = matched?.result ?? Promise.resolve(null);
    matched = {
      session: signIn.session,
      language,
      result: before
        .then(() => matchPushToSignIn(client, signIn))
        .catch(() => null),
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
  forgetHolder();
  return readLocal(BROWSER_ID_KEY);
}

/**
 * Drop this browser's push subscription at a sign-out and close the alerts
 * already shown, so it shows none of the account's. It needs no session, so it
 * works however the session ended: where the sign-out's report did not
 * unregister the browser, the push service refuses the endpoint and bex-api
 * prunes its row at the next delivery (docs/runbooks/web-push.md §4).
 *
 * Best effort: it never throws and never holds a sign-out past
 * `DROP_BROWSER_PUSH_TIMEOUT_MS`.
 */
export async function dropBrowserPush(): Promise<void> {
  matched = null;
  forgetHolder();
  if (!browserSupportsPush()) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([
    Promise.allSettled([
      browserPushSubscription().then((sub) => sub?.unsubscribe()),
      closeShownAlerts(),
    ]),
    new Promise<void>((resolve) => {
      timer = setTimeout(resolve, DROP_BROWSER_PUSH_TIMEOUT_MS);
    }),
  ]);
  clearTimeout(timer);
}
