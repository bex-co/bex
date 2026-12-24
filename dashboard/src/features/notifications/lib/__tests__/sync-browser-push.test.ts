import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ApolloClient } from "@apollo/client";
import {
  dropBrowserPush,
  releaseBrowserPush,
  subscribeBrowserPush,
  syncBrowserPush,
  unsubscribeBrowserPush,
} from "@/features/notifications/lib/browser-push";
import {
  NotificationWebPushSubscriptionsDocument,
  RegisterNotificationWebPushSubscriptionDocument,
} from "@/graphql/definitions";
import { memoryStorage } from "@/test/mocks/storage";

const VAPID = "BNpgAAAA";

/** The browser's one subscription, and what bex-api was told of it. */
let live: { unsubscribe: () => Promise<boolean> } | null;
/** The accounts-side rows: browser ids registered for the signed-in account. */
let listed: string[];
let subscribe: ReturnType<typeof vi.fn>;
const mutate = vi.fn();
const query = vi.fn();
const client = { mutate, query } as unknown as ApolloClient;

function permit(permission: NotificationPermission) {
  vi.stubGlobal("Notification", { permission });
}

const registered = () =>
  mutate.mock.calls.filter(
    ([options]) =>
      options.mutation === RegisterNotificationWebPushSubscriptionDocument,
  );

/** The sign-out of `logout.ts`, as far as push goes. */
async function signOut() {
  releaseBrowserPush();
  await dropBrowserPush();
}

/** A page load, which starts with no memory of the one before. */
async function reload() {
  const kept = live;
  live = null;
  const holder = localStorage.getItem("bex.webpush.account");
  await dropBrowserPush();
  live = kept;
  if (holder) localStorage.setItem("bex.webpush.account", holder);
}

beforeEach(async () => {
  live = null;
  listed = [];
  vi.stubGlobal("localStorage", memoryStorage());
  vi.stubGlobal("PushManager", function PushManager() {});
  permit("granted");
  subscribe = vi.fn(async () => {
    live = {
      unsubscribe: async () => {
        live = null;
        return true;
      },
    };
    return {
      ...live,
      toJSON: () => ({
        endpoint: "https://push.example/ep",
        keys: { p256dh: "p", auth: "a" },
      }),
    };
  });
  const registration = {
    pushManager: { getSubscription: async () => live, subscribe },
  };
  Object.defineProperty(navigator, "serviceWorker", {
    configurable: true,
    value: {
      getRegistration: async () => registration,
      // Still installing: only the ready registration can subscribe.
      register: async () => ({}),
      ready: Promise.resolve(registration),
    },
  });
  mutate.mockReset().mockResolvedValue({});
  query.mockReset().mockImplementation(async ({ query: document }) => ({
    data:
      document === NotificationWebPushSubscriptionsDocument
        ? {
            notificationWebPushSubscriptions: listed.map((browserId) => ({
              browserId,
            })),
          }
        : { webPushAvailable: true, webPushVapidPublicKey: VAPID },
  }));
  await dropBrowserPush();
});

afterEach(() => {
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "serviceWorker");
});

describe("syncBrowserPush", () => {
  it("resumes alerts when the account that turned them on signs in again", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    const { browserId } = registered()[0][0].variables;
    await signOut();
    expect(live).toBeNull();
    mutate.mockClear();

    await expect(syncBrowserPush(client, "usr-a")).resolves.toBeNull();

    expect(live).not.toBeNull();
    // Under the same browser id, which counts toward the member's limit.
    expect(registered()[0][0].variables.browserId).toBe(browserId);
  });

  it("starts nothing for an account that never turned alerts on, or turned them off", async () => {
    await syncBrowserPush(client, "usr-b");
    expect(subscribe).not.toHaveBeenCalled();

    await subscribeBrowserPush(client, VAPID, "usr-a");
    await unsubscribeBrowserPush(client, "usr-a");
    await signOut();
    subscribe.mockClear();
    await syncBrowserPush(client, "usr-a");
    expect(subscribe).not.toHaveBeenCalled();
  });

  it("drops another account's subscription after an expired session, and resumes it for its own", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");

    await syncBrowserPush(client, "usr-b");
    expect(live).toBeNull();

    await syncBrowserPush(client, "usr-a");
    expect(live).not.toBeNull();
  });

  it("leaves the account's own subscription alone, asking the server nothing", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    await reload();
    subscribe.mockClear();

    await syncBrowserPush(client, "usr-a");

    expect(live).not.toBeNull();
    expect(subscribe).not.toHaveBeenCalled();
    expect(query).not.toHaveBeenCalled();
  });

  it("asks the server whose a subscription with no kept holder is", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    localStorage.removeItem("bex.webpush.account");
    localStorage.removeItem("bex.webpush.on:usr-a");
    listed = [localStorage.getItem("bex.webpush.browserId")!];

    await syncBrowserPush(client, "usr-a");
    expect(live).not.toBeNull();
    // Adopted: it now resumes after a sign-out like any other.
    await signOut();
    await syncBrowserPush(client, "usr-a");
    expect(live).not.toBeNull();

    localStorage.removeItem("bex.webpush.account");
    listed = [];
    await syncBrowserPush(client, "usr-b");
    expect(live).toBeNull();
  });

  it("registers again after a sign-out that failed once it had unregistered", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    releaseBrowserPush();
    await reload();
    mutate.mockClear();

    await syncBrowserPush(client, "usr-a");

    expect(registered()).toHaveLength(1);
  });

  it("offers a click once where the browser refuses to resume without one", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    await signOut();
    subscribe.mockRejectedValue(new DOMException("no", "NotAllowedError"));

    await expect(syncBrowserPush(client, "usr-a")).resolves.toEqual({
      vapidPublicKey: VAPID,
    });

    await reload();
    await expect(syncBrowserPush(client, "usr-a")).resolves.toBeNull();
  });

  it("does not raise the browser's permission prompt by itself", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    await signOut();
    subscribe.mockClear();
    permit("default");

    await expect(syncBrowserPush(client, "usr-a")).resolves.toEqual({
      vapidPublicKey: VAPID,
    });
    expect(subscribe).not.toHaveBeenCalled();
  });

  it("tries again at the next page load after a failure", async () => {
    await subscribeBrowserPush(client, VAPID, "usr-a");
    await signOut();
    mutate.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    await expect(syncBrowserPush(client, "usr-a")).resolves.toBeNull();
    // A subscription the server did not take is not left behind.
    expect(live).toBeNull();

    await reload();
    await syncBrowserPush(client, "usr-a");
    expect(live).not.toBeNull();
  });
});
