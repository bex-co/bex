import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import {
  announceSignOut,
  forgetTabAccount,
  holdTabToAccount,
  installTabAccountSync,
  resetTabAccountForTests,
} from "../tab-account";
import { newEnvGroupWith } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { handedFor } from "@/test/handed-env-group";
import { SQL_HISTORY_PREFIX } from "@/features/databases/lib/sql";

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

describe("a tab's account", () => {
  let reload: ReturnType<typeof vi.fn<(href: string) => void>>;
  /** Another tab of the same browser. */
  let otherTab: BroadcastChannel;
  let heard: unknown[];

  beforeEach(() => {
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
    sessionStorage.setItem("bex.ory-flow.login", "flow-1");

    otherTab.postMessage({ account: null });

    await vi.waitFor(() =>
      expect(reload).toHaveBeenCalledWith(here("/services/srv-1?tab=logs")),
    );
    expect(sessionStorage.getItem(DRAFT_KEY)).toBeNull();
    expect(sessionStorage.getItem(HISTORY_KEY)).toBeNull();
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

  it("reloads once, however many changes it hears of", async () => {
    await holdTabToAccount(signedIn("usr-a"), "/services/srv-1");

    otherTab.postMessage({ account: null });
    otherTab.postMessage({ account: "usr-b" });
    await vi.waitFor(() => expect(reload).toHaveBeenCalled());
    void holdTabToAccount(signedIn("usr-c"), "/");
    await delivered();

    expect(reload).toHaveBeenCalledOnce();
  });
});
