// The shared permission check runs every 25 s, and each projection asks again
// after it. A field someone is typing in must not notice (w3-routine/285): a
// browser takes the cursor from a field that is disabled, for however short a
// time. These tests drive the REAL CapabilitiesProvider, projection and gate
// hooks under the two editors, and read every value `disabled` ever took.

import type { ReactElement } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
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
import {
  CAPABILITY_ACTIONS,
  CAPABILITY_FRESHNESS_MS,
} from "@/features/capabilities/lib/capability-policy";
import { EnvGroupEditors } from "@/features/env-groups/components/env-group-editors";
import { ServiceNetworkingPanel } from "@/features/services/components/service-networking-panel";

const PROJECTIONS: Record<string, { field: string; actions: string[] }> = {
  ServerActions: { field: "serverActions", actions: ["update_ip_allow_list"] },
  EnvGroupActions: {
    field: "envGroupActions",
    actions: ["view_env_vars", "update_env_vars"],
  },
};

let client: ApolloClient;
let outcome: "allowed" | "denied";
/** Re-checks wait here for `settle` while `hold` is set. */
let hold: boolean;
let held: { answer: () => void; fail: () => void }[];

function answerOf(name: string) {
  if (name === "ViewerCapabilities")
    return {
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
    };
  const { field, actions } = PROJECTIONS[name];
  return {
    [field]: actions.map((action) => ({
      __typename: "ActionDecision",
      action,
      outcome,
      reason:
        outcome === "denied" ? "protected_environment_admin_required" : null,
      precondition: null,
    })),
  };
}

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
  outcome = "allowed";
  hold = false;
  held = [];
  client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          const name = operation.operationName ?? "";
          // The answer is what the server says when it answers, not when asked.
          const answer = () => {
            observer.next({ data: answerOf(name) });
            observer.complete();
          };
          if (hold && name in PROJECTIONS)
            held.push({
              answer,
              fail: () => observer.error(new Error("permission service down")),
            });
          else if (name in PROJECTIONS || name === "ViewerCapabilities")
            queueMicrotask(answer);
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

async function settle(kind: "answer" | "fail") {
  hold = false;
  await act(async () => held.splice(0).forEach((check) => check[kind]()));
  await advance(0);
}

async function renderPage(page: ReactElement) {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <CapabilitiesProvider>{page}</CapabilitiesProvider>,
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

/** A rule being written: its description has the cursor, and Add is ready. */
async function openRules() {
  await renderPage(
    <ServiceNetworkingPanel
      serviceId="srv-first"
      serviceType="web_service"
      currentAllowList={[{ cidrBlock: "0.0.0.0/0", description: "everywhere" }]}
    />,
  );
  fireEvent.change(screen.getByRole("textbox", { name: "New CIDR block" }), {
    target: { value: "10.0.0.0/8" },
  });
  return {
    field: screen.getByRole("textbox", { name: "New rule description" }),
    button: "Add allowlist entry",
  };
}

/** A new variable's value being written: it has the cursor, and Save is ready. */
async function openVariables() {
  await renderPage(
    <EnvGroupEditors
      group={{
        id: "evg-first",
        name: "shared",
        ownerId: "tea-first",
        environmentId: null,
        createdAt: null,
        updatedAt: null,
        revision: "1",
        availability: null,
        serviceLinks: [],
        envVarKeys: [],
        secretFileNames: [],
      }}
      loading={false}
      error={undefined}
      refetch={vi.fn()}
      autoDeploy={false}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Add variable" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Key" }), {
    target: { value: "TOKEN" },
  });
  return {
    field: screen.getByRole("textbox", { name: "Value for TOKEN" }),
    button: "Save only",
  };
}

describe.each([
  ["a rule's description", openRules],
  ["a variable's value", openVariables],
] as const)("typing %s through a permission re-check", (_, open) => {
  async function startTyping() {
    const { field, button } = await open();
    const disabled: boolean[] = [];
    new MutationObserver(() =>
      disabled.push(field.hasAttribute("disabled")),
    ).observe(field, { attributes: true, attributeFilter: ["disabled"] });
    act(() => field.focus());
    fireEvent.change(field, { target: { value: "typed" } });
    return {
      field,
      control: () => screen.getByRole("button", { name: button }),
      /** Types on, and expects the field to take it and never to have left. */
      expectTyping: (text: string) => {
        fireEvent.change(field, { target: { value: text } });
        expect(field).toHaveValue(text);
        expect(field).toBeEnabled();
        expect(field).toHaveFocus();
        expect(field).toBeInTheDocument();
        expect(disabled).toEqual([]);
      },
    };
  }

  it("is not seen when the answer is the same", async () => {
    const { control, expectTyping } = await startTyping();
    for (const text of ["typed once", "typed twice"]) {
      hold = true;
      await advance(RESOURCE_POLL_INTERVAL_MS);
      expect(held).toHaveLength(1);
      expectTyping(`${text}, asking`);
      expect(control()).toBeEnabled();
      await settle("answer");
      expectTyping(text);
      expect(control()).toBeEnabled();
    }
  });

  it("holds only the buttons once a slow one outlives the last answer", async () => {
    const { control, expectTyping } = await startTyping();
    hold = true;
    await advance(CAPABILITY_FRESHNESS_MS);
    expect(held).toHaveLength(1);
    expectTyping("typed while it is slow");
    expect(control()).toBeDisabled();
    await settle("answer");
    expectTyping("typed after it");
    expect(control()).toBeEnabled();
  });

  it("holds only the buttons when it fails", async () => {
    const { control, expectTyping } = await startTyping();
    hold = true;
    await advance(RESOURCE_POLL_INTERVAL_MS);
    await settle("fail");
    expectTyping("typed after the failure");
    expect(control()).toBeDisabled();
  });

  it("holds only the buttons while the page's return asks again", async () => {
    const { control, expectTyping } = await startTyping();
    hold = true;
    await act(async () => void window.dispatchEvent(new Event("focus")));
    await advance(0);
    expectTyping("typed on return");
    expect(control()).toBeDisabled();
    await settle("answer");
    expectTyping("typed after it");
    expect(control()).toBeEnabled();
  });

  it("turns the field off once it is refused, and keeps it off", async () => {
    const { field, control } = await startTyping();
    outcome = "denied";
    await advance(RESOURCE_POLL_INTERVAL_MS);
    expect(field).toBeDisabled();
    expect(field).toHaveValue("typed");
    expect(control()).toBeDisabled();

    // A slow re-check of a refusal offers nothing.
    hold = true;
    await advance(CAPABILITY_FRESHNESS_MS);
    expect(held.length).toBeGreaterThan(0);
    expect(field).toBeDisabled();
  });
});
