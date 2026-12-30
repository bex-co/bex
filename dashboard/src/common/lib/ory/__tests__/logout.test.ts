import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { endBrowserSession } from "../logout";
import { useReauthDraft } from "@/common/hooks/use-reauth-draft";
import {
  rememberOAuthContinue,
  takeOAuthContinue,
} from "@/features/onboarding/lib/password-setup";
import { SQL_HISTORY_PREFIX } from "@/features/databases/lib/sql";
import { newEnvGroupWith } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { handedFor } from "@/test/handed-env-group";
import {
  getPersistedWorkspaceId,
  persistWorkspaceId,
  WORKSPACE_SHAPE_KEY,
} from "@/features/workspaces/lib/selection";
import { memoryStorage } from "@/test/mocks/storage";
import { dismissTwoFactorSetup } from "@/features/workspaces/lib/two-factor-setup-dismissal";
import {
  reportLoginRefusal,
  workspaceLoginBlock,
} from "@/features/workspaces/lib/workspace-login-block";

const {
  createBrowserLogoutFlow,
  toSession,
  clearStore,
  invalidateSessionCache,
  reportSignOut,
} = vi.hoisted(() => ({
  createBrowserLogoutFlow: vi.fn(),
  toSession: vi.fn(),
  clearStore: vi.fn(),
  invalidateSessionCache: vi.fn(),
  reportSignOut: vi.fn(),
}));

vi.mock("@/common/lib/ory/report-sign-out", () => ({ reportSignOut }));

vi.mock("@/common/lib/ory/frontend", () => ({
  createFrontendApi: () => ({ createBrowserLogoutFlow, toSession }),
}));

vi.mock("@/common/apollo/client", () => ({
  getClient: () => ({ clearStore }),
}));

vi.mock("@/common/server-fn/session", () => ({
  invalidateSessionCache,
}));

describe("endBrowserSession", () => {
  beforeEach(() => {
    createBrowserLogoutFlow.mockReset();
    toSession.mockReset();
    clearStore.mockReset();
    invalidateSessionCache.mockReset();
    reportSignOut.mockReset();
    reportSignOut.mockResolvedValue(undefined);
    vi.stubGlobal("fetch", vi.fn());
  });

  // The next person at this browser must not see this account's alerts.
  it("drops the browser's push subscription and closes its alerts, also when the session is already gone", async () => {
    const unsubscribe = vi.fn().mockResolvedValue(true);
    const close = vi.fn();
    vi.stubGlobal("PushManager", function PushManager() {});
    vi.stubGlobal("Notification", {});
    Object.defineProperty(navigator, "serviceWorker", {
      configurable: true,
      value: {
        getRegistration: async () => ({
          pushManager: { getSubscription: async () => ({ unsubscribe }) },
          getNotifications: async () => [{ close }],
        }),
      },
    });
    try {
      createBrowserLogoutFlow.mockRejectedValue({
        response: new Response(null, { status: 401 }),
      });
      await endBrowserSession();
      expect(unsubscribe).toHaveBeenCalledOnce();
      expect(close).toHaveBeenCalledOnce();

      // A sign-out that failed leaves the account, and its alerts, in place.
      createBrowserLogoutFlow.mockRejectedValue(new TypeError("offline"));
      await expect(endBrowserSession()).rejects.toThrow("offline");
      expect(unsubscribe).toHaveBeenCalledOnce();
      expect(close).toHaveBeenCalledOnce();
    } finally {
      Reflect.deleteProperty(navigator, "serviceWorker");
      vi.unstubAllGlobals();
    }
  });

  it("reports the sign-out to bex-api before ending the Kratos session", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }));
    clearStore.mockResolvedValue(undefined);

    await endBrowserSession();

    expect(reportSignOut).toHaveBeenCalledOnce();
    expect(reportSignOut.mock.invocationCallOrder[0]).toBeLessThan(
      createBrowserLogoutFlow.mock.invocationCallOrder[0],
    );
    expect(clearStore).toHaveBeenCalledOnce();
  });

  // w1/219: the dialog's "Sign out and sign in again" leads to a sign-in in
  // this same page; a refusal recorded for the old sign-in must not wall it.
  it("forgets the login refusals recorded for this sign-in", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }));
    clearStore.mockResolvedValue(undefined);
    reportLoginRefusal({
      workspaceId: "tea-acme",
      organization: null,
      requirement: "googleLogin",
    });

    await endBrowserSession();

    expect(workspaceLoginBlock("tea-acme")).toBeNull();
  });

  // w1/259: Render's sign-out forgets that the 2FA setup reminder was
  // dismissed, so the next account here is reminded afresh.
  it("forgets the dismissed 2FA setup reminder", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }));
    clearStore.mockResolvedValue(undefined);
    dismissTwoFactorSetup();
    expect(localStorage.getItem("bex-required-2fa-dismissed")).toBe("1");

    await endBrowserSession();

    expect(localStorage.getItem("bex-required-2fa-dismissed")).toBeNull();
  });

  it("forgets what this account typed in the tab and keeps the rest", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }));
    clearStore.mockResolvedValue(undefined);
    const { result } = renderHook(() =>
      useReauthDraft<{ API_KEY: string }>("env:srv-1"),
    );
    result.current.save({ API_KEY: "typed-but-unsaved" });
    sessionStorage.setItem(`${SQL_HISTORY_PREFIX}dpg-1`, '["select 1"]');
    sessionStorage.setItem("bex.ory-flow.login", "flow-1");
    rememberOAuthContinue(
      "https://oauth.bex.co/oauth2/auth?login_verifier=v",
      "ses-1",
    );

    await endBrowserSession();

    expect(takeOAuthContinue("ses-1")).toBeUndefined();
    expect(result.current.consumeRestored()).toBeNull();
    expect(sessionStorage.getItem(`${SQL_HISTORY_PREFIX}dpg-1`)).toBeNull();
    expect(sessionStorage.getItem("bex.ory-flow.login")).toBe("flow-1");
  });

  // sign-out-storage.test.ts lists every key a sign-out may leave.
  it("forgets the keys that name the account or its resources, and keeps its preferences", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    createBrowserLogoutFlow.mockRejectedValue({
      response: new Response(null, { status: 401 }),
    });
    const account = {
      local: [
        "bex.telemetry.session",
        "bex.webpush.pending",
        "bex-agent-session-panes",
        "bex-project-environment-filters",
        "postgres-upgrade-clone-info",
      ],
      session: [
        "bex.telemetry.checkout",
        "bex.workspaceCreation.displayName.attempt-1",
      ],
    };
    for (const key of account.local) localStorage.setItem(key, "1");
    for (const key of account.session) sessionStorage.setItem(key, "1");
    localStorage.setItem("bex-user-settings", "1");
    localStorage.setItem("bex.webpush.on:usr-a", "1");

    await endBrowserSession();

    expect(account.local.filter((key) => localStorage.getItem(key))).toEqual(
      [],
    );
    expect(
      account.session.filter((key) => sessionStorage.getItem(key)),
    ).toEqual([]);
    expect(localStorage.getItem("bex-user-settings")).toBe("1");
    expect(localStorage.getItem("bex.webpush.on:usr-a")).toBe("1");
  });

  it("forgets handed variables and the workspace's shape, and keeps the selection", async () => {
    createBrowserLogoutFlow.mockRejectedValue({
      response: new Response(null, { status: 401 }),
    });
    const handed = newEnvGroupWith({ envVars: [{ key: "K", value: "v" }] });
    persistWorkspaceId("tea-1");
    document.cookie = `${WORKSPACE_SHAPE_KEY}=shape; path=/`;

    await endBrowserSession();

    expect(handedFor(handed.state)).toBeNull();
    expect(document.cookie).not.toContain(WORKSPACE_SHAPE_KEY);
    expect(getPersistedWorkspaceId()).toBe("tea-1");
  });

  it("tells the browser's other tabs that no account is signed in", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }));
    clearStore.mockResolvedValue(undefined);
    const otherTab = new BroadcastChannel("bex-account");
    const heard: unknown[] = [];
    otherTab.onmessage = (event: MessageEvent) => heard.push(event.data);

    try {
      await endBrowserSession();
      await vi.waitFor(() => expect(heard).toEqual([{ account: null }]));
    } finally {
      otherTab.close();
    }
  });

  it("fetches the Kratos logout URL then drops cached session data", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 204 }));
    clearStore.mockResolvedValue(undefined);

    await endBrowserSession();

    expect(createBrowserLogoutFlow).toHaveBeenCalledWith({
      returnTo: `${window.location.origin}/`,
    });
    expect(fetch).toHaveBeenCalledWith(
      "https://auth.example/logout?token=abc",
      {
        credentials: "include",
      },
    );
    expect(invalidateSessionCache).toHaveBeenCalledOnce();
    expect(clearStore).toHaveBeenCalledOnce();
  });

  it("does not clear caches when the provider logout request fails with 5xx", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 500 }));
    // Session still alive — this is a real provider failure, keep the retry UI.
    toSession.mockResolvedValue({ id: "session-1" });

    await expect(endBrowserSession()).rejects.toThrow(
      "logout request failed: 500",
    );

    expect(invalidateSessionCache).not.toHaveBeenCalled();
    expect(clearStore).not.toHaveBeenCalled();
  });

  it("treats a 401 from createBrowserLogoutFlow as already signed out", async () => {
    createBrowserLogoutFlow.mockRejectedValue({
      response: new Response(null, { status: 401 }),
    });
    clearStore.mockResolvedValue(undefined);

    await endBrowserSession();

    expect(fetch).not.toHaveBeenCalled();
    expect(invalidateSessionCache).toHaveBeenCalledOnce();
    expect(clearStore).toHaveBeenCalledOnce();
  });

  it("treats a 401 from the logout URL fetch as already signed out", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockResolvedValue(new Response(null, { status: 401 }));
    clearStore.mockResolvedValue(undefined);

    await endBrowserSession();

    expect(invalidateSessionCache).toHaveBeenCalledOnce();
    expect(clearStore).toHaveBeenCalledOnce();
  });

  it("confirms via whoami when the logout fetch fails on the return_to redirect", async () => {
    // Kratos deletes the session then 303s to return_to (the dashboard
    // origin); fetch's CORS mode rejects that redirect even though the
    // logout succeeded. whoami 401 proves the session is gone.
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    vi.mocked(fetch).mockRejectedValue(new TypeError("Failed to fetch"));
    toSession.mockRejectedValue({
      response: new Response(null, { status: 401 }),
    });
    clearStore.mockResolvedValue(undefined);

    await endBrowserSession();

    expect(toSession).toHaveBeenCalledOnce();
    expect(invalidateSessionCache).toHaveBeenCalledOnce();
    expect(clearStore).toHaveBeenCalledOnce();
  });

  it("rethrows when the logout fetch fails and the session is still alive", async () => {
    createBrowserLogoutFlow.mockResolvedValue({
      logout_url: "https://auth.example/logout?token=abc",
    });
    const networkError = new TypeError("Failed to fetch");
    vi.mocked(fetch).mockRejectedValue(networkError);
    toSession.mockResolvedValue({ id: "session-1" });

    await expect(endBrowserSession()).rejects.toThrow(networkError);

    expect(invalidateSessionCache).not.toHaveBeenCalled();
    expect(clearStore).not.toHaveBeenCalled();
  });
});
