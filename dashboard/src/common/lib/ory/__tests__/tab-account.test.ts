import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import {
  announceSignOut,
  forgetTabAccount,
  holdTabToAccount,
  installTabAccountSync,
  resetTabAccountForTests,
} from "../tab-account";
import { resetAuthRedirect } from "@/common/apollo/auth-redirect";
import { fetchSession, type SessionState } from "@/common/server-fn/session";
import { newEnvGroupWith } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { handedFor } from "@/test/handed-env-group";
import { SQL_HISTORY_PREFIX } from "@/features/databases/lib/sql";
import {
  readPendingDisplayName,
  rememberPendingDisplayName,
} from "@/features/workspaces/lib/pending-display-name";
import {
  clearLoginBlocks,
  reportLoginRefusal,
  workspaceLoginBlock,
} from "@/features/workspaces/lib/workspace-login-block";
import {
  persistWorkspaceId,
  WORKSPACE_SHAPE_KEY,
} from "@/features/workspaces/lib/selection";
import { rememberUpgradeClone } from "@/features/databases/lib/version-upgrade";
import {
  rememberOAuthContinue,
  takeOAuthContinue,
} from "@/features/onboarding/lib/password-setup";
import { memoryStorage } from "@/test/mocks/storage";

vi.mock("@/common/apollo/auth-redirect", () => ({
  resetAuthRedirect: vi.fn(),
}));
vi.mock("@/common/server-fn/session", () => ({
  fetchSession: vi.fn(),
  invalidateSessionCache: vi.fn(),
}));

const DRAFT_KEY = "bex:reauth-draft:env:srv-1";
const HISTORY_KEY = `${SQL_HISTORY_PREFIX}dpg-1`;

function signedIn(account: string): Session {
  return { id: `ses-${account}`, identity: { id: account } } as Session;
}

/** `path` as an absolute URL on the tab's own origin. */
const here = (path: string) => `${window.location.origin}${path}`;

/** Long enough for a BroadcastChannel message to reach every listener. */
const delivered = () => new Promise((resolve) => setTimeout(resolve, 50));

/** Whether `promise` is still pending once messages have been delivered. */
async function stillHeld(promise: Promise<void>): Promise<boolean> {
  const outcome = await Promise.race([
    promise.then(() => "rendered"),
    delivered().then(() => "held"),
  ]);
  return outcome === "held";
}

/** The document goes, or shows: on a page load, or as Back returns it. */
function page(type: "pagehide" | "pageshow", persisted: boolean): void {
  window.dispatchEvent(Object.assign(new Event(type), { persisted }));
}

const covered = () => document.documentElement.style.opacity === "0";

describe("a tab's account", () => {
  let reload: ReturnType<typeof vi.fn<(href: string) => void>>;
  /** Another tab of the same browser. */
  let otherTab: BroadcastChannel;
  let heard: unknown[];

  beforeEach(() => {
    vi.clearAllMocks();
    resetTabAccountForTests();
    reload = vi.fn<(href: string) => void>();
    installTabAccountSync(reload);
    heard = [];
    otherTab = new BroadcastChannel("bex-account");
    otherTab.onmessage = (event: MessageEvent) => heard.push(event.data);
    window.history.replaceState(null, "", "/services/srv-1?tab=logs#latest");
  });

  afterEach(() => {
    otherTab.close();
    resetTabAccountForTests();
    sessionStorage.clear();
  });

  it("reloads as signed out when another tab signs out, forgetting what it typed", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
    sessionStorage.setItem(DRAFT_KEY, '{"at":0,"value":"typed"}');
    sessionStorage.setItem(HISTORY_KEY, '["select 1"]');
    rememberPendingDisplayName("attempt-1", "usr-a", "Acme");
    sessionStorage.setItem("bex.ory-flow.login", "flow-1");

    otherTab.postMessage({ account: null });

    await vi.waitFor(() =>
      expect(reload).toHaveBeenCalledWith(here("/services/srv-1?tab=logs")),
    );
    expect(sessionStorage.getItem(DRAFT_KEY)).toBeNull();
    expect(sessionStorage.getItem(HISTORY_KEY)).toBeNull();
    expect(readPendingDisplayName("attempt-1", "usr-a")).toBeNull();
    expect(sessionStorage.getItem("bex.ory-flow.login")).toBe("flow-1");
  });

  it("reloads as the other account when another tab signs in as someone else", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    otherTab.postMessage({ account: "usr-b" });

    await vi.waitFor(() =>
      expect(reload).toHaveBeenCalledWith(here("/services/srv-1?tab=logs")),
    );
  });

  it("keeps its page when another tab signs in as the same account", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
    sessionStorage.setItem(DRAFT_KEY, '{"at":0,"value":"typed"}');

    otherTab.postMessage({ account: "usr-a" });
    await delivered();

    expect(reload).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(DRAFT_KEY)).not.toBeNull();
  });

  it("keeps its page while it has shown no account", async () => {
    otherTab.postMessage({ account: null });
    otherTab.postMessage({ account: "usr-b" });
    await delivered();

    expect(reload).not.toHaveBeenCalled();
  });

  it("ignores messages that announce no account", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    otherTab.postMessage("usr-b");
    otherTab.postMessage({ account: 7 });
    otherTab.postMessage({});
    await delivered();

    expect(reload).not.toHaveBeenCalled();
  });

  it("announces the first account it shows to the other tabs, once", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
    await holdTabToAccount(signedIn("usr-a"), "/blueprints");
    await delivered();

    expect(heard).toEqual([{ account: "usr-a" }]);
  });

  it("reloads a navigation's destination before it renders when another account is signed in", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    const navigation = holdTabToAccount(
      signedIn("usr-b"),
      "/blueprints?view=list#top",
    );

    expect(reload).toHaveBeenCalledWith(here("/blueprints?view=list"));
    expect(await stillHeld(navigation)).toBe(true);
  });

  it("reloads its own path on its own origin, whatever that path holds", async () => {
    window.history.replaceState(null, "", "/.//other.example/x?tab=logs#top");
    await holdTabToAccount(signedIn("usr-a"), "/other.example/x");

    otherTab.postMessage({ account: "usr-b" });

    await vi.waitFor(() =>
      expect(reload).toHaveBeenCalledWith(here("//other.example/x?tab=logs")),
    );
  });

  it.each([
    ["//other.example/x", here("//other.example/x")],
    ["/\\other.example/x", here("//other.example/x")],
    ["https://other.example/x", here("/")],
    ["other.example", here("/")],
  ])("reloads the destination %s on its own origin", async (href, expected) => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    void holdTabToAccount(signedIn("usr-b"), href);

    expect(reload).toHaveBeenCalledWith(expected);
  });

  it("keeps its account through a signed-out answer, until another account appears", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    await holdTabToAccount(null, "/services/srv-1");
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
    expect(reload).not.toHaveBeenCalled();

    void holdTabToAccount(signedIn("usr-b"), "/services/srv-1");
    expect(reload).toHaveBeenCalledOnce();
  });

  it("tells the other tabs when this browser signs out, and lets the next account in without a reload", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    announceSignOut();
    await holdTabToAccount(signedIn("usr-b"), "/");
    await delivered();

    expect(heard).toEqual([
      { account: "usr-a" },
      { account: null },
      { account: "usr-b" },
    ]);
    expect(reload).not.toHaveBeenCalled();
  });

  it("lets the account signing in here in without a reload once the tab cleared its state", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    forgetTabAccount();
    await holdTabToAccount(signedIn("usr-b"), "/");

    expect(reload).not.toHaveBeenCalled();
  });

  it("keeps what the same account typed when it signs in again, and drops another's", async () => {
    const kept = (account: string) => JSON.stringify({ account, value: [] });
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
    sessionStorage.setItem(DRAFT_KEY, kept("usr-a"));
    sessionStorage.setItem(HISTORY_KEY, kept("usr-a"));
    const handed = newEnvGroupWith({ envVars: [{ key: "K", value: "v" }] });

    forgetTabAccount();
    await holdTabToAccount(signedIn("usr-a"), "/");
    expect(sessionStorage.getItem(DRAFT_KEY)).not.toBeNull();
    expect(sessionStorage.getItem(HISTORY_KEY)).not.toBeNull();
    expect(handedFor(handed.state)?.envVars).toHaveLength(1);

    forgetTabAccount();
    await holdTabToAccount(signedIn("usr-b"), "/");
    expect(sessionStorage.getItem(DRAFT_KEY)).toBeNull();
    expect(sessionStorage.getItem(HISTORY_KEY)).toBeNull();
    expect(handedFor(handed.state)).toBeNull();
  });

  describe("when a session expires and somebody signs in", () => {
    const CLONES_KEY = "postgres-upgrade-clone-info";

    beforeEach(() => vi.stubGlobal("localStorage", memoryStorage()));
    afterEach(() => {
      vi.unstubAllGlobals();
      document.cookie = `${WORKSPACE_SHAPE_KEY}=; path=/; max-age=0`;
    });

    /** `account` uses the dashboard here, then its session expires. */
    async function used(account: string) {
      await holdTabToAccount(signedIn(account), "/");
      reportLoginRefusal({
        workspaceId: "tea-1",
        organization: null,
        requirement: "twoFactor",
      });
      rememberPendingDisplayName("attempt-1", account, "Acme");
      rememberUpgradeClone(
        { id: "dpg-2", name: "orders-clone" },
        { id: "dpg-1", name: "orders" },
      );
      persistWorkspaceId("tea-1");
      document.cookie = `${WORKSPACE_SHAPE_KEY}=shape; path=/`;
      forgetTabAccount();
    }

    const found = (account: string) => ({
      wall: workspaceLoginBlock("tea-1") !== null,
      name: readPendingDisplayName("attempt-1", account),
      clones: localStorage.getItem(CLONES_KEY) !== null,
      shape: document.cookie.includes(WORKSPACE_SHAPE_KEY),
    });
    const everything = { wall: true, name: "Acme", clones: true, shape: true };
    const nothing = { wall: false, name: null, clones: false, shape: false };

    it("hands the same account back everything it kept", async () => {
      await used("usr-a");
      await holdTabToAccount(signedIn("usr-a"), "/");

      expect(found("usr-a")).toEqual(everything);
    });

    it("hands another account none of it, and the first account none after that", async () => {
      await used("usr-a");
      await holdTabToAccount(signedIn("usr-b"), "/");
      expect(found("usr-b")).toEqual(nothing);

      forgetTabAccount();
      await holdTabToAccount(signedIn("usr-a"), "/");
      expect(found("usr-a")).toEqual(nothing);
    });

    it("does the same in a document loaded since", async () => {
      // The wall is in the document's memory, so it goes with the document.
      await used("usr-a");
      clearLoginBlocks();
      resetTabAccountForTests();
      await holdTabToAccount(signedIn("usr-a"), "/");
      expect(found("usr-a")).toEqual({ ...everything, wall: false });

      resetTabAccountForTests();
      await holdTabToAccount(signedIn("usr-b"), "/");
      expect(found("usr-b")).toEqual(nothing);
    });

    it("asks this tab whose records it holds when the other account came through another tab", async () => {
      await used("usr-a");
      // usr-b signed in elsewhere: the browser's records are its own already.
      localStorage.setItem("bex.lastAccount", "usr-b");
      localStorage.setItem(CLONES_KEY, '{"dpg-9":{"id":"dpg-8","name":"b"}}');

      await holdTabToAccount(signedIn("usr-b"), "/");

      expect(found("usr-b")).toMatchObject({ wall: false, name: null });
      expect(sessionStorage.length).toBe(0);
      expect(localStorage.getItem(CLONES_KEY)).toContain("dpg-9");
    });

    it("keeps records from before the browser named its last account", async () => {
      localStorage.setItem(CLONES_KEY, "{}");
      await holdTabToAccount(signedIn("usr-a"), "/");
      expect(localStorage.getItem(CLONES_KEY)).toBe("{}");
    });

    it.each(["usr-a", "usr-new"])(
      "leaves %s the invite, device code and client sign-in it is in the middle of",
      async (next) => {
        await used("usr-a");
        sessionStorage.setItem("bex.pendingInviteToken", "invite-1");
        sessionStorage.setItem("bex.auth.device-code", "BCDF-GHJK");
        rememberOAuthContinue("https://oauth.bex.co/oauth2/auth?x=1", "ses-1");

        await holdTabToAccount(signedIn(next), "/");

        expect(sessionStorage.getItem("bex.pendingInviteToken")).toBe(
          "invite-1",
        );
        expect(sessionStorage.getItem("bex.auth.device-code")).toBe(
          "BCDF-GHJK",
        );
        expect(takeOAuthContinue("ses-1")).toBeDefined();
      },
    );
  });

  it("reloads once, however many changes it hears of", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    otherTab.postMessage({ account: null });
    otherTab.postMessage({ account: "usr-b" });
    await vi.waitFor(() => expect(reload).toHaveBeenCalled());
    void holdTabToAccount(signedIn("usr-c"), "/");
    await delivered();

    expect(reload).toHaveBeenCalledOnce();
  });

  describe("when Back returns its document", () => {
    const nowSignedIn = (session: Session | null) =>
      vi.mocked(fetchSession).mockResolvedValue({
        session,
        aal2Required: false,
      });
    const kept = JSON.stringify({ account: "usr-a", value: "typed" });

    /** usr-a's page is left, and Back returns it. */
    async function returned() {
      await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
      sessionStorage.setItem(DRAFT_KEY, kept);
      page("pagehide", true);
      expect(covered()).toBe(true);
      page("pageshow", true);
    }

    it("shows it to the account that left it", async () => {
      nowSignedIn(signedIn("usr-a"));
      await returned();

      await vi.waitFor(() => expect(covered()).toBe(false));
      expect(reload).not.toHaveBeenCalled();
      expect(resetAuthRedirect).toHaveBeenCalledOnce();
      expect(sessionStorage.getItem(DRAFT_KEY)).toBe(kept);
    });

    it("loads it afresh, still covered, when nobody is signed in, and keeps what was typed", async () => {
      nowSignedIn(null);
      await returned();

      await vi.waitFor(() =>
        expect(reload).toHaveBeenCalledWith(here("/services/srv-1?tab=logs")),
      );
      expect(covered()).toBe(true);
      expect(sessionStorage.getItem(DRAFT_KEY)).toBe(kept);
    });

    describe("while the check cannot tell", () => {
      const answers = (...states: SessionState[]) => {
        for (const state of states) {
          vi.mocked(fetchSession).mockResolvedValueOnce(state);
        }
      };
      const usrA: SessionState = {
        session: signedIn("usr-a"),
        aal2Required: false,
      };

      beforeEach(() => {
        vi.useFakeTimers();
        vi.mocked(fetchSession).mockReset().mockResolvedValue("unknown");
      });
      afterEach(() => vi.useRealTimers());

      it("keeps it covered and asks again, then shows it as it was", async () => {
        answers("unknown", "unknown", usrA);
        await returned();

        await vi.advanceTimersByTimeAsync(3_000);
        expect(covered()).toBe(true);
        await vi.advanceTimersByTimeAsync(2_000);
        expect(covered()).toBe(false);
        expect(reload).not.toHaveBeenCalled();
      });

      it("asks at once when the network comes back", async () => {
        answers("unknown", usrA);
        await returned();
        await vi.advanceTimersByTimeAsync(100);
        expect(covered()).toBe(true);

        window.dispatchEvent(new Event("online"));
        await vi.advanceTimersByTimeAsync(0);
        expect(covered()).toBe(false);
      });

      it("loads it afresh rather than leave the page blank for good", async () => {
        await returned();
        await vi.advanceTimersByTimeAsync(25_000);
        expect(reload).not.toHaveBeenCalled();

        await vi.advanceTimersByTimeAsync(10_000);
        expect(reload).toHaveBeenCalledOnce();
        expect(covered()).toBe(true);
        expect(sessionStorage.getItem(DRAFT_KEY)).toBe(kept);
      });

      it("stops asking once the document is left again", async () => {
        await returned();
        await vi.advanceTimersByTimeAsync(100);
        page("pagehide", true);
        await vi.advanceTimersByTimeAsync(60_000);

        expect(fetchSession).toHaveBeenCalledOnce();
        expect(reload).not.toHaveBeenCalled();
      });
    });

    it("loads it afresh for another account, though it was already left for one", async () => {
      nowSignedIn(signedIn("usr-b"));
      await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
      void holdTabToAccount(signedIn("usr-b"), "/services/srv-1");
      expect(reload).toHaveBeenCalledOnce();
      await returned();

      await vi.waitFor(() => expect(reload).toHaveBeenCalledTimes(2));
      expect(covered()).toBe(true);
      expect(sessionStorage.getItem(DRAFT_KEY)).toBeNull();
    });

    it("checks neither a page load nor a document that shows no account", async () => {
      page("pagehide", true);
      expect(covered()).toBe(false);
      page("pageshow", true);
      await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");
      page("pageshow", false);

      expect(fetchSession).not.toHaveBeenCalled();
    });
  });
});
