// A page's controls each read their resource's action projection, and share
// one request for it at every permission check (w3-routine/296). These tests
// drive the REAL CapabilitiesProvider and projections under a datastore's
// header and its whole Info page, and count what reaches the network. The
// rules of sharing are in resource-action-freshness.test.tsx.

import { useState } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { act, cleanup, render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { Observable } from "rxjs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.unmock("@/features/capabilities/hooks/use-capabilities");
vi.unmock("@/features/capabilities/hooks/use-admin-only-actions");
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-first" }),
}));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({
    currentWorkspaceId: "tea-first",
    currentWorkspace: { plan: "scale" },
  }),
}));

import { apolloCacheConfig } from "@/common/apollo/cache";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { CapabilitiesProvider } from "@/features/capabilities/context/capabilities-provider";
import { resetAccessGenerationForTests } from "@/features/capabilities/lib/access-generation";
import { CAPABILITY_ACTIONS } from "@/features/capabilities/lib/capability-policy";
import { KeyValueHeaderActions } from "@/features/keyvalue/components/key-value-header";
import { KeyValueDetailProvider } from "@/features/keyvalue/lib/key-value-detail";
import { KeyValueInfoPage } from "@/features/keyvalue/pages/key-value-info-page";
import type { KeyValueView } from "@/features/keyvalue/types";

const KEY_VALUE: KeyValueView = {
  id: "red-first",
  name: "cache",
  status: "available",
  plan: "free",
  version: "8",
  createdAt: null,
  externalHost: null,
  public: false,
  suspended: false,
  internalAuth: false,
};

type Asked = { signal: AbortSignal; answer: () => void };

let client: ApolloClient;
/** The page's own permission checks, in the order they were sent. */
let asked: Asked[];
/** The page's checks wait for a test to answer them. */
let hold: boolean;

beforeEach(() => {
  vi.useFakeTimers({
    toFake: [
      "setTimeout",
      "clearTimeout",
      "setInterval",
      "clearInterval",
      "Date",
    ],
  });
  vi.setSystemTime(1_000_000);
  Object.defineProperty(document, "hidden", {
    configurable: true,
    get: () => false,
  });
  resetAccessGenerationForTests();
  asked = [];
  hold = false;
  client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          const send = (data: ApolloLink.Result["data"]) => {
            observer.next({ data });
            observer.complete();
          };
          if (operation.operationName === "ViewerCapabilities") {
            queueMicrotask(() =>
              send({
                viewerCapabilities: {
                  __typename: "ViewerCapabilities",
                  role: "ADMIN",
                  grants: CAPABILITY_ACTIONS.map((action) => ({
                    __typename: "CapabilityGrant",
                    action,
                    outcome: "allowed",
                    reason: null,
                  })),
                },
              }),
            );
          }
          if (operation.operationName === "KeyValueActions") {
            const answer = () =>
              send({
                keyValueActions: [
                  "view_connection_info",
                  "enable_internal_auth",
                  "update_ip_allow_list",
                  "suspend",
                  "resume",
                  "delete",
                ].map((action) => ({
                  __typename: "ActionDecision",
                  action,
                  outcome: "allowed",
                  reason: null,
                  precondition: null,
                })),
              });
            asked.push({
              signal: operation.getContext().fetchOptions.signal,
              answer,
            });
            if (!hold) queueMicrotask(answer);
          }
          // The cards' other reads stay in flight: no permission waits for them.
        }),
    ),
  });
});

afterEach(() => {
  cleanup();
  client.stop();
  vi.useRealTimers();
});

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
  for (let i = 0; i < 5; i++)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
}

let setHeader: (shown: boolean) => void;

/** The page's header beside its Info page, as the layout route draws them. */
function Page() {
  const [header, show] = useState(true);
  setHeader = show;
  return (
    <CapabilitiesProvider>
      {header ? <KeyValueHeaderActions keyValue={KEY_VALUE} /> : null}
      <KeyValueDetailProvider
        value={{ keyValue: KEY_VALUE, refetch: () => undefined }}
      >
        <KeyValueInfoPage />
      </KeyValueDetailProvider>
    </CapabilitiesProvider>
  );
}

async function openInfo() {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: Page,
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await advance(0);
}

const HEADER = ["Connect"];
const INFO = [
  "Reveal connection info",
  "Enable Internal Authentication",
  "Delete Key Value Instance",
  "Suspend Key Value Instance",
];

function expectControls(names: string[], state: "enabled" | "waiting") {
  for (const name of names) {
    const control = screen.getByRole("button", { name });
    if (state === "enabled") expect(control).toBeEnabled();
    else expect(control).toBeDisabled();
  }
}

describe("a Key Value's Info page", () => {
  it("asks once on load, at a poll and on a return to the tab", async () => {
    await openInfo();
    expect(asked).toHaveLength(1);
    expectControls([...HEADER, ...INFO], "enabled");

    for (const total of [2, 3]) {
      await advance(RESOURCE_POLL_INTERVAL_MS);
      expect(asked).toHaveLength(total);
      expectControls([...HEADER, ...INFO], "enabled");
    }

    // A browser sends both when a tab is shown again.
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      window.dispatchEvent(new Event("focus"));
    });
    await advance(0);
    expect(asked).toHaveLength(4);
    expectControls([...HEADER, ...INFO], "enabled");
  });

  it("still answers the other controls when one leaves while it asks", async () => {
    hold = true;
    await openInfo();
    expectControls([...HEADER, ...INFO], "waiting");

    await act(async () => setHeader(false));
    expect(asked).toHaveLength(1);
    expect(asked[0].signal.aborted).toBe(false);

    await act(async () => asked[0].answer());
    await advance(0);
    expectControls(INFO, "enabled");
    expect(asked).toHaveLength(1);
  });

  it("stops asking once the whole page is left", async () => {
    hold = true;
    await openInfo();
    cleanup();
    expect(asked).toHaveLength(1);
    expect(asked[0].signal.aborted).toBe(true);
  });
});
