import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  DROP_BROWSER_PUSH_TIMEOUT_MS,
  dropBrowserPush,
} from "@/features/notifications/lib/browser-push";

const getRegistration = vi.fn();

beforeEach(() => {
  getRegistration.mockReset();
  vi.stubGlobal("PushManager", function PushManager() {});
  vi.stubGlobal("Notification", {});
  Object.defineProperty(navigator, "serviceWorker", {
    configurable: true,
    value: { getRegistration },
  });
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "serviceWorker");
});

describe("dropBrowserPush", () => {
  it("does nothing in a browser without push or without a subscription", async () => {
    getRegistration.mockResolvedValue(undefined);
    await dropBrowserPush();
    Reflect.deleteProperty(navigator, "serviceWorker");
    await dropBrowserPush();
    expect(getRegistration).toHaveBeenCalledOnce();
  });

  it("does not fail a sign-out when the browser refuses", async () => {
    getRegistration.mockResolvedValue({
      pushManager: {
        getSubscription: async () => ({
          unsubscribe: () => Promise.reject(new DOMException("no")),
        }),
      },
    });
    await expect(dropBrowserPush()).resolves.toBeUndefined();
  });

  it("does not hold a sign-out when the browser never answers", async () => {
    vi.useFakeTimers();
    getRegistration.mockReturnValue(new Promise(() => {}));
    const dropped = dropBrowserPush();
    await vi.advanceTimersByTimeAsync(DROP_BROWSER_PUSH_TIMEOUT_MS);
    await expect(dropped).resolves.toBeUndefined();
  });
});
