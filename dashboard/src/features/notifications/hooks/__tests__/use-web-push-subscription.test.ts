import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";

const mutate = vi.fn();
const query = vi.fn();
const client = { query, mutate };
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => client,
}));

import { memoryStorage } from "@/test/mocks/storage";
import { dropBrowserPush } from "@/features/notifications/lib/browser-push";
import { useWebPushSubscription } from "@/features/notifications/hooks/use-web-push-subscription";
import { codedGraphQLError } from "@/test/mocks/apollo";

const vapid =
  "BNpgAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA";

function mockNotification(permission: NotificationPermission) {
  vi.stubGlobal("Notification", {
    permission,
    requestPermission: vi
      .fn()
      .mockResolvedValue(permission === "denied" ? "denied" : "granted"),
  });
}

function installPushEnv(opts: {
  permission: NotificationPermission;
  supported?: boolean;
  subscription?: {
    endpoint: string;
    keys: { p256dh: string; auth: string };
  } | null;
}) {
  const supported = opts.supported ?? true;
  const subscription = opts.subscription
    ? {
        unsubscribe: vi.fn().mockResolvedValue(true),
        toJSON: () => opts.subscription,
      }
    : null;
  const subscribe = vi.fn().mockResolvedValue({
    toJSON: () => ({
      endpoint: "https://push.example/ep",
      keys: { p256dh: "p256", auth: "auth" },
    }),
    unsubscribe: vi.fn().mockResolvedValue(true),
  });
  const pushManager = {
    getSubscription: vi.fn().mockResolvedValue(subscription),
    subscribe,
  };
  const registration = { pushManager };
  if (supported) {
    Object.defineProperty(navigator, "serviceWorker", {
      configurable: true,
      value: {
        getRegistration: vi.fn().mockResolvedValue(registration),
        register: vi.fn().mockResolvedValue(registration),
        ready: Promise.resolve(registration),
      },
    });
    vi.stubGlobal("PushManager", function PushManager() {});
    mockNotification(opts.permission);
  } else {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(window, "PushManager");
  }
  return { subscribe, pushManager };
}

const ownBrowserId = "wp-own";

function serverListsBrowsers(...browserIds: string[]) {
  query.mockResolvedValue({
    data: {
      notificationWebPushSubscriptions: browserIds.map((browserId) => ({
        browserId,
      })),
    },
  });
}

beforeEach(async () => {
  await dropBrowserPush();
  query.mockReset();
  serverListsBrowsers(ownBrowserId);
  mutate.mockReset();
  mutate.mockResolvedValue({});
  vi.unstubAllGlobals();
  vi.stubGlobal("localStorage", memoryStorage());
  window.localStorage.setItem("bex.webpush.browserId", ownBrowserId);
  window.localStorage.setItem("bex.webpush.account", "usr-test");
  window.localStorage.setItem("bex.webpush.session", "sess-test");
  window.localStorage.setItem("bex.webpush.on:usr-test", '["tea-b"]');
});

describe("useWebPushSubscription", () => {
  it("reports unsupported when PushManager is missing", async () => {
    installPushEnv({ permission: "default", supported: false });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("unsupported"));
  });

  it("reports unconfigured when the server has no VAPID key", async () => {
    installPushEnv({ permission: "default" });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", "", true),
    );
    await waitFor(() => expect(result.current.status).toBe("unconfigured"));
  });

  it("reports denied when the permission is already denied", async () => {
    installPushEnv({ permission: "denied" });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("denied"));
  });

  const left = {
    endpoint: "https://push.example/ep",
    keys: { p256dh: "p256", auth: "auth" },
  };

  it("reads as off when the subscription serves other workspaces only", async () => {
    installPushEnv({ permission: "granted", subscription: left });
    serverListsBrowsers("wp-another-browser");
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("prompt"));
    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({ variables: { ownerId: "tea-b" } }),
    );
  });

  it.each([
    ["tea-b", "subscribed"],
    ["tea-c", "prompt"],
  ])(
    "goes by what the browser remembers of %s when the server cannot say",
    async (workspace, status) => {
      installPushEnv({ permission: "granted", subscription: left });
      query.mockRejectedValue(new TypeError("Failed to fetch"));
      const { result } = renderHook(() =>
        useWebPushSubscription(workspace, vapid, true),
      );
      await waitFor(() => expect(result.current.status).toBe(status));
    },
  );

  it("registers a subscription with a wp- browser id", async () => {
    window.localStorage.clear();
    installPushEnv({ permission: "default" });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("prompt"));
    await act(async () => {
      await result.current.subscribe();
    });
    expect(mutate).toHaveBeenCalled();
    expect(mutate.mock.calls[0][0].variables).toMatchObject({
      ownerId: "tea-b",
      browserId: expect.stringMatching(/^wp-/),
    });
    expect(result.current.status).toBe("subscribed");
  });

  it("unsubscribes the browser and the server row", async () => {
    installPushEnv({
      permission: "granted",
      subscription: {
        endpoint: "https://push.example/ep",
        keys: { p256dh: "p256", auth: "auth" },
      },
    });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("subscribed"));
    await act(async () => {
      await result.current.unsubscribe();
    });
    expect(mutate.mock.calls[0][0].variables).toEqual({
      ownerId: "tea-b",
      browserId: ownBrowserId,
    });
    expect(result.current.status).toBe("prompt");
  });

  it("keeps the browser subscription when the server unregister fails", async () => {
    const subscription = {
      endpoint: "https://push.example/ep",
      keys: { p256dh: "p256", auth: "auth" },
    };
    const { pushManager } = installPushEnv({
      permission: "granted",
      subscription,
    });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("subscribed"));
    const browserSub = await pushManager.getSubscription();
    mutate.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await act(async () => {
      await result.current.unsubscribe();
    });
    expect(result.current.status).toBe("error");
    expect(result.current.failedAction).toBe("unsubscribe");
    expect(browserSub.unsubscribe).not.toHaveBeenCalled();
  });

  it("names a failed subscribe so it can be retried", async () => {
    installPushEnv({ permission: "default" });
    const { result } = renderHook(() =>
      useWebPushSubscription("tea-b", vapid, true),
    );
    await waitFor(() => expect(result.current.status).toBe("prompt"));
    mutate.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await act(async () => {
      await result.current.subscribe();
    });
    expect(result.current.status).toBe("error");
    expect(result.current.errorKey).toBe("notifications.webPushError");
    expect(result.current.failedAction).toBe("subscribe");

    mutate.mockRejectedValueOnce(codedGraphQLError("WRITE_OUTCOME_UNKNOWN"));
    await act(async () => {
      await result.current.subscribe();
    });
    expect(result.current.errorKey).toBe("common.outcomeUnknown");
    expect(result.current.failedAction).toBe("subscribe");
  });
});
