import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ApolloClient } from "@apollo/client";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  dropBrowserPush,
  releaseBrowserPush,
  resumeBrowserPush,
  subscribeBrowserPush,
  syncBrowserPush,
  unsubscribeBrowserPush,
} from "@/features/notifications/lib/browser-push";
import {
  NotificationWebPushSubscriptionsDocument,
  RegisterNotificationWebPushSubscriptionDocument,
} from "@/graphql/definitions";
import type { SignIn } from "@/common/hooks/use-account-id";
import i18n from "@/i18n/init";
import { memoryStorage } from "@/test/mocks/storage";

const VAPID = "BNpgAAAA";

/** The browser's one subscription, and what bex-api was told of it. */
let live: { unsubscribe: () => Promise<boolean> } | null;
/** Reads the alerts the browser still shows. */
let getNotifications: ReturnType<typeof vi.fn>;
/** The server's rows for the signed-in account: the workspaces this browser is
 *  registered in, the default one under "". */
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
/** The workspaces bex-api was asked to register the browser in. */
const registeredIn = () =>
  registered()
    .map(([options]) => options.variables.ownerId)
    .sort();

const A: SignIn = { account: "usr-a", session: "sess-1" };
/** The same person's next sign-in. */
const A_AGAIN: SignIn = { account: "usr-a", session: "sess-2" };
const B: SignIn = { account: "usr-b", session: "sess-b" };

const enable = (workspace: string, signIn = A) =>
  subscribeBrowserPush(client, VAPID, signIn, [workspace]);

/** bex-api refuses or misses `workspace`'s registrations, and takes others. */
function failFor(workspace: string, error: Error) {
  mutate.mockImplementation(async ({ variables }) => {
    if (variables.ownerId === workspace) throw error;
    return {};
  });
}

/** The sign-out of `logout.ts`, as far as push goes. */
async function signOut() {
  releaseBrowserPush();
  await dropBrowserPush();
}

/** A page load, which starts with no memory of the one before. */
async function reload() {
  const kept = { live, storage: localStorage };
  live = null;
  vi.stubGlobal("localStorage", memoryStorage());
  await dropBrowserPush();
  vi.stubGlobal("localStorage", kept.storage);
  live = kept.live;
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
  getNotifications = vi.fn(async () => []);
  const registration = {
    pushManager: { getSubscription: async () => live, subscribe },
    getNotifications,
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
  query
    .mockReset()
    .mockImplementation(async ({ query: document, variables }) => ({
      data:
        document === NotificationWebPushSubscriptionsDocument
          ? {
              notificationWebPushSubscriptions: listed.includes(
                variables.ownerId ?? "",
              )
                ? [{ browserId: localStorage.getItem("bex.webpush.browserId") }]
                : [],
            }
          : { webPushAvailable: true, webPushVapidPublicKey: VAPID },
    }));
  await dropBrowserPush();
});

afterEach(async () => {
  await i18n.changeLanguage("en");
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "serviceWorker");
});

describe("syncBrowserPush", () => {
  it("resumes alerts when the account that turned them on signs in again", async () => {
    await enable("tea-b");
    const { browserId } = registered()[0][0].variables;
    await signOut();
    expect(live).toBeNull();
    mutate.mockClear();

    await expect(syncBrowserPush(client, A)).resolves.toBeNull();

    expect(live).not.toBeNull();
    // Under the same browser id, which counts toward the member's limit.
    expect(registered()[0][0].variables.browserId).toBe(browserId);
  });

  it("resumes every workspace alerts were on for, and no other", async () => {
    await enable("tea-a");
    await enable("tea-b");
    await enable("tea-c");
    await unsubscribeBrowserPush(client, "usr-a", "tea-c");
    // The subscription still serves the other two.
    expect(live).not.toBeNull();
    await signOut();
    mutate.mockClear();

    await syncBrowserPush(client, A);

    expect(registeredIn()).toEqual(["tea-a", "tea-b"]);
  });

  it("drops the subscription with the last workspace turned off", async () => {
    await enable("tea-a");
    await enable("tea-b");
    await unsubscribeBrowserPush(client, "usr-a", "tea-a");
    expect(live).not.toBeNull();
    await unsubscribeBrowserPush(client, "usr-a", "tea-b");
    expect(live).toBeNull();
  });

  it("registers only the workspace turned on, unless the subscription is new", async () => {
    await enable("tea-a");
    await enable("tea-b");
    expect(registeredIn()).toEqual(["tea-a", "tea-b"]);
    mutate.mockClear();

    // The server's key was rotated: the browser wants a new subscription.
    subscribe.mockRejectedValueOnce(
      new DOMException("no", "InvalidStateError"),
    );
    await enable("tea-c");
    expect(registeredIn()).toEqual(["tea-a", "tea-b", "tea-c"]);
  });

  it("leaves other workspaces' alerts on when turning one on fails", async () => {
    await enable("tea-a");
    failFor("tea-b", new TypeError("Failed to fetch"));
    await expect(enable("tea-b")).rejects.toThrow("Failed to fetch");
    expect(live).not.toBeNull();

    await signOut();
    mutate.mockReset().mockResolvedValue({});
    await syncBrowserPush(client, A);
    expect(registeredIn()).toEqual(["tea-a"]);
  });

  it("retries a workspace the resume missed at the next page load", async () => {
    await enable("tea-a");
    await enable("tea-b");
    await signOut();
    failFor("tea-b", new TypeError("Failed to fetch"));
    await syncBrowserPush(client, A);
    expect(live).not.toBeNull();

    mutate.mockReset().mockResolvedValue({});
    await reload();
    await syncBrowserPush(client, A);
    expect(registeredIn()).toEqual(["tea-b"]);

    mutate.mockClear();
    await reload();
    await syncBrowserPush(client, A);
    expect(mutate).not.toHaveBeenCalled();
  });

  it("registers every chosen workspace when one is turned on after a failed sign-out", async () => {
    await enable("tea-a");
    releaseBrowserPush();
    mutate.mockClear();
    await enable("tea-b");
    expect(registeredIn()).toEqual(["tea-a", "tea-b"]);
  });

  it("keeps the choice when the click that resumes it fails", async () => {
    await enable("tea-a");
    await enable("tea-b");
    await signOut();
    permit("default");
    const refused = await syncBrowserPush(client, A);
    permit("granted");
    mutate.mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(resumeBrowserPush(client, refused!, A)).rejects.toThrow();

    mutate.mockReset().mockResolvedValue({});
    await reload();
    await syncBrowserPush(client, A);
    expect(registeredIn()).toEqual(["tea-a", "tea-b"]);
  });

  it("forgets a workspace the account has left", async () => {
    await enable("tea-a");
    await enable("tea-b");
    await signOut();
    failFor(
      "tea-b",
      new CombinedGraphQLErrors({
        errors: [{ message: "forbidden", extensions: { code: "FORBIDDEN" } }],
      }),
    );
    await syncBrowserPush(client, A);

    mutate.mockReset().mockResolvedValue({});
    await signOut();
    await syncBrowserPush(client, A);
    expect(registeredIn()).toEqual(["tea-a"]);
  });

  it("resumes a choice made before it named workspaces in the default one", async () => {
    localStorage.setItem("bex.webpush.on:usr-a", "1");
    await syncBrowserPush(client, A);
    expect(registered().map(([o]) => o.variables.ownerId)).toEqual([null]);

    // Turned off in the default workspace by its id, it leaves nothing on,
    // and says so only once bex-api has confirmed which workspace that was.
    query.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await expect(
      unsubscribeBrowserPush(client, "usr-a", "tea-a"),
    ).rejects.toThrow();
    listed = [];
    await unsubscribeBrowserPush(client, "usr-a", "tea-a");
    expect(live).toBeNull();
    await signOut();
    subscribe.mockClear();
    await syncBrowserPush(client, A);
    expect(subscribe).not.toHaveBeenCalled();
  });

  it("starts nothing for an account that never turned alerts on, or turned them off", async () => {
    await syncBrowserPush(client, B);
    expect(subscribe).not.toHaveBeenCalled();

    await enable("tea-b");
    await unsubscribeBrowserPush(client, "usr-a", "tea-b");
    await signOut();
    subscribe.mockClear();
    await syncBrowserPush(client, A);
    expect(subscribe).not.toHaveBeenCalled();
  });

  it("drops another account's subscription after an expired session, and resumes it for its own", async () => {
    await enable("tea-b");

    mutate.mockClear();
    await syncBrowserPush(client, B);
    expect(live).toBeNull();
    expect(mutate).not.toHaveBeenCalled();

    await syncBrowserPush(client, A);
    expect(live).not.toBeNull();
  });

  it("closes the alerts another account left on screen, and leaves the account its own", async () => {
    const alert = { close: vi.fn() };
    getNotifications.mockResolvedValue([alert]);
    await enable("tea-b");

    await syncBrowserPush(client, A_AGAIN);
    expect(alert.close).not.toHaveBeenCalled();

    await syncBrowserPush(client, B);
    expect(alert.close).toHaveBeenCalledOnce();
  });

  it("resumes the account's own alerts when another's cannot be read", async () => {
    await enable("tea-b", B);
    await signOut();
    await enable("tea-a");
    getNotifications.mockRejectedValue(new DOMException("no"));
    mutate.mockClear();

    await syncBrowserPush(client, B);
    expect(registeredIn()).toEqual(["tea-b"]);
  });

  it("registers every chosen workspace again under the account's next session, once", async () => {
    await enable("tea-a");
    await enable("tea-b");
    const drop = vi.spyOn(live!, "unsubscribe");
    await reload();
    mutate.mockClear();

    await syncBrowserPush(client, A_AGAIN);
    expect(registeredIn()).toEqual(["tea-a", "tea-b"]);
    // The browser's subscription itself carries on.
    expect(drop).not.toHaveBeenCalled();

    mutate.mockClear();
    await reload();
    await syncBrowserPush(client, A_AGAIN);
    expect(mutate).not.toHaveBeenCalled();
  });

  it("registers again when the session changes without a page load", async () => {
    await syncBrowserPush(client, A);
    await enable("tea-a");
    mutate.mockClear();
    await syncBrowserPush(client, A);
    expect(mutate).not.toHaveBeenCalled();
    await syncBrowserPush(client, A_AGAIN);
    expect(registeredIn()).toEqual(["tea-a"]);
  });

  /** Each registration as "<workspace> <language>". */
  const registeredWith = () =>
    registered()
      .map(([{ variables }]) => `${variables.ownerId} ${variables.language}`)
      .sort();

  it("registers every chosen workspace again in another language, once", async () => {
    await enable("tea-a");
    await enable("tea-b");
    expect(registeredWith()).toEqual(["tea-a en", "tea-b en"]);
    await syncBrowserPush(client, A);
    mutate.mockClear();

    // In the page, from the account menu.
    await i18n.changeLanguage("ja");
    await syncBrowserPush(client, A);
    await syncBrowserPush(client, A);
    expect(registeredWith()).toEqual(["tea-a ja", "tea-b ja"]);
    expect(live).not.toBeNull();

    mutate.mockClear();
    await reload();
    await syncBrowserPush(client, A);
    expect(mutate).not.toHaveBeenCalled();
  });

  it("leaves bex-api with the last of two languages, whichever answer is late", async () => {
    await enable("tea-a");
    await reload();
    mutate.mockClear();
    let answer = () => {};
    mutate.mockImplementationOnce(
      () => new Promise((resolve) => (answer = () => resolve({}))),
    );
    await i18n.changeLanguage("de");
    const first = syncBrowserPush(client, A);
    await vi.waitFor(() => expect(registeredWith()).toEqual(["tea-a de"]));
    await i18n.changeLanguage("ja");
    const second = syncBrowserPush(client, A);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(registered()).toHaveLength(1);
    answer();
    await Promise.all([first, second]);
    expect(registered().map(([o]) => o.variables.language)).toEqual([
      "de",
      "ja",
    ]);

    mutate.mockClear();
    await reload();
    await syncBrowserPush(client, A);
    expect(mutate).not.toHaveBeenCalled();
  });

  it("registers a browser from before languages were only for one that is not English", async () => {
    await enable("tea-a");
    localStorage.removeItem("bex.webpush.language");
    await reload();
    mutate.mockClear();
    await syncBrowserPush(client, A);
    expect(mutate).not.toHaveBeenCalled();

    await reload();
    await i18n.changeLanguage("ja");
    await syncBrowserPush(client, A);
    expect(registeredWith()).toEqual(["tea-a ja"]);
  });

  it("registers a subscription kept from before sessions were, once", async () => {
    await enable("tea-a");
    localStorage.removeItem("bex.webpush.session");
    await reload();
    mutate.mockClear();
    await syncBrowserPush(client, A);
    expect(registeredIn()).toEqual(["tea-a"]);
    await reload();
    await syncBrowserPush(client, A);
    expect(registered()).toHaveLength(1);
  });

  it("retries a workspace the next session's registration missed", async () => {
    await enable("tea-a");
    await enable("tea-b");
    await reload();
    failFor("tea-b", new TypeError("Failed to fetch"));
    await syncBrowserPush(client, A_AGAIN);

    mutate.mockReset().mockResolvedValue({});
    await reload();
    await syncBrowserPush(client, A_AGAIN);
    expect(registeredIn()).toEqual(["tea-b"]);
  });

  it("registers every chosen workspace when one is turned on before the next session was", async () => {
    await enable("tea-a");
    mutate.mockClear();
    await enable("tea-b", A_AGAIN);
    expect(registeredIn()).toEqual(["tea-a", "tea-b"]);
  });

  it("leaves the account's own subscription alone, asking the server nothing", async () => {
    await enable("tea-b");
    await reload();
    subscribe.mockClear();

    await syncBrowserPush(client, A);

    expect(live).not.toBeNull();
    expect(subscribe).not.toHaveBeenCalled();
    expect(query).not.toHaveBeenCalled();
  });

  it("asks the server whose a subscription with no kept holder is", async () => {
    await enable("tea-b");
    localStorage.removeItem("bex.webpush.account");
    localStorage.removeItem("bex.webpush.on:usr-a");
    listed = [""];

    await syncBrowserPush(client, A);
    expect(live).not.toBeNull();
    // Adopted: it now resumes after a sign-out like any other.
    await signOut();
    await syncBrowserPush(client, A);
    expect(live).not.toBeNull();

    localStorage.removeItem("bex.webpush.account");
    listed = [];
    await syncBrowserPush(client, B);
    expect(live).toBeNull();
  });

  it("registers again after a sign-out that failed once it had unregistered", async () => {
    await enable("tea-b");
    releaseBrowserPush();
    await reload();
    mutate.mockClear();

    await syncBrowserPush(client, A);

    expect(registered()).toHaveLength(1);
  });

  it("offers a click once where the browser refuses to resume without one", async () => {
    await enable("tea-b");
    await signOut();
    subscribe.mockRejectedValue(new DOMException("no", "NotAllowedError"));

    await expect(syncBrowserPush(client, A)).resolves.toEqual({
      vapidPublicKey: VAPID,
      workspaces: ["tea-b"],
    });

    await reload();
    await expect(syncBrowserPush(client, A)).resolves.toBeNull();
  });

  it("does not raise the browser's permission prompt by itself", async () => {
    await enable("tea-b");
    await signOut();
    subscribe.mockClear();
    permit("default");

    await expect(syncBrowserPush(client, A)).resolves.toEqual({
      vapidPublicKey: VAPID,
      workspaces: ["tea-b"],
    });
    expect(subscribe).not.toHaveBeenCalled();
  });

  it("tries again at the next page load after a failure", async () => {
    await enable("tea-b");
    await signOut();
    mutate.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    await expect(syncBrowserPush(client, A)).resolves.toBeNull();
    // A subscription the server did not take is not left behind.
    expect(live).toBeNull();

    await reload();
    await syncBrowserPush(client, A);
    expect(live).not.toBeNull();
  });
});
