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
  const refuses = () => Promise.reject(new DOMException("no"));
  const never = () => new Promise(() => {});

  it("does nothing in a browser without push or without a registration", async () => {
    getRegistration.mockResolvedValue(undefined);
    await dropBrowserPush();
    getRegistration.mockClear();
    Reflect.deleteProperty(navigator, "serviceWorker");
    await dropBrowserPush();
    expect(getRegistration).not.toHaveBeenCalled();
  });

  it("closes the shown alerts, whatever becomes of the subscription", async () => {
    for (const getSubscription of [
      async () => ({ unsubscribe: async () => true }),
      async () => ({ unsubscribe: refuses }),
      async () => null,
      refuses,
    ]) {
      const shown = [{ close: vi.fn() }, { close: vi.fn() }];
      getRegistration.mockResolvedValue({
        pushManager: { getSubscription },
        getNotifications: async () => shown,
      });
      await expect(dropBrowserPush()).resolves.toBeUndefined();
      for (const { close } of shown) expect(close).toHaveBeenCalledOnce();
    }
  });

  it("drops the subscription when the shown alerts cannot be read", async () => {
    const unsubscribe = vi.fn();
    getRegistration.mockResolvedValue({
      pushManager: { getSubscription: async () => ({ unsubscribe }) },
      getNotifications: refuses,
    });
    await expect(dropBrowserPush()).resolves.toBeUndefined();
    expect(unsubscribe).toHaveBeenCalledOnce();
  });

  it("does not hold a sign-out when the browser never answers", async () => {
    vi.useFakeTimers();
    const pushManager = { getSubscription: async () => null };
    for (const registration of [
      never(),
      Promise.resolve({ pushManager, getNotifications: never }),
    ]) {
      getRegistration.mockReturnValue(registration);
      const dropped = dropBrowserPush();
      await vi.advanceTimersByTimeAsync(DROP_BROWSER_PUSH_TIMEOUT_MS);
      await expect(dropped).resolves.toBeUndefined();
    }
  });
});
