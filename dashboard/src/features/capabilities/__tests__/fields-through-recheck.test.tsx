// The shared permission check runs every 25 s, and each projection asks again
// after it. A field someone is typing in must not notice (w3-routine/285): a
// browser takes the cursor from a field that is disabled, for however short a
// time. Nor may connection strings someone is copying (w3-routine/292): a
// return to the tab asks again from the start. These tests drive the REAL
// CapabilitiesProvider, projection and gate hooks under the two editors, the
// datastores' Connect menus and their Info cards.

import type { ReactElement } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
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
import { ConnectionInfoPanel as DatabaseConnections } from "@/features/databases/components/connection-info-panel";
import { DatabaseHeaderActions } from "@/features/databases/components/database-header";
import { EnvGroupEditors } from "@/features/env-groups/components/env-group-editors";
import { ConnectionInfoPanel as KeyValueConnections } from "@/features/keyvalue/components/connection-info-panel";
import { KeyValueHeaderActions } from "@/features/keyvalue/components/key-value-header";
import { ServiceNetworkingPanel } from "@/features/services/components/service-networking-panel";

const PROJECTIONS: Record<string, { field: string; actions: string[] }> = {
  ServerActions: { field: "serverActions", actions: ["update_ip_allow_list"] },
  EnvGroupActions: {
    field: "envGroupActions",
    actions: ["view_env_vars", "update_env_vars"],
  },
  DatabaseActions: {
    field: "databaseActions",
    actions: ["view_connection_info"],
  },
  KeyValueActions: {
    field: "keyValueActions",
    actions: ["view_connection_info"],
  },
};

const INTERNAL_URL = "scheme://user:s3cret@internal";
const EXTERNAL_URL = "scheme://user:s3cret@external";
const CONNECTION_INFO: Record<string, string> = {
  DatabaseConnectionInfo: "databaseConnectionInfo",
  KeyValueConnectionInfo: "keyValueConnectionInfo",
};

let client: ApolloClient;
/** What the resource's own check answers. */
let outcome: "allowed" | "denied";
/** The workspace permissions the shared check refuses. */
let roleLacks: string[];
/**
 * Re-checks wait here for `settle` while `hold` is set: the resource's own, or
 * the shared one with "role".
 */
let hold: boolean | "role";
let held: { answer: () => void; fail: () => void }[];
/** How many times a datastore's connection strings were read. */
let reads: number;

function answerOf(name: string) {
  if (name === "ViewerCapabilities")
    return {
      viewerCapabilities: {
        __typename: "ViewerCapabilities",
        role: "ADMIN",
        grants: CAPABILITY_ACTIONS.map((action) => ({
          __typename: "CapabilityGrant",
          action,
          outcome: roleLacks.includes(action) ? "denied" : "allowed",
          reason: null,
        })),
      },
    };
  if (name in CONNECTION_INFO)
    return {
      [CONNECTION_INFO[name]]: {
        __typename: CONNECTION_INFO[name],
        password: "s3cret",
        internalConnectionString: INTERNAL_URL,
        externalConnectionString: EXTERNAL_URL,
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
  roleLacks = [];
  hold = false;
  held = [];
  reads = 0;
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
          const isRole = name === "ViewerCapabilities";
          if (name in CONNECTION_INFO) reads++;
          if (hold === "role" ? isRole : hold && name in PROJECTIONS)
            held.push({
              answer,
              fail: () => observer.error(new Error("permission service down")),
            });
          else if (isRole || name in PROJECTIONS || name in CONNECTION_INFO)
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

/** The browser tab is shown again, which asks for the permissions afresh. */
async function returnToTab() {
  await act(async () => void window.dispatchEvent(new Event("focus")));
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
    await returnToTab();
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

const POSTGRES = { id: "dpg-first", public: true };
const KEY_VALUE = {
  id: "red-first",
  public: true,
  status: "available",
  suspended: false,
};

describe.each([
  [
    "a Postgres's",
    "External Database URL",
    () => <DatabaseHeaderActions database={POSTGRES} />,
  ],
  [
    "a Key Value's",
    "External Redis URL",
    () => <KeyValueHeaderActions keyValue={KEY_VALUE} />,
  ],
] as const)("%s Connect menu left open on External", (_, row, header) => {
  const connect = () => screen.getByRole("button", { name: "Connect" });

  /** Opened and read once, then switched to External. */
  async function openExternal() {
    await renderPage(header());
    fireEvent.click(connect());
    await advance(0);
    fireEvent.mouseDown(screen.getByRole("tab", { name: "External" }));
    const menu = screen.getByRole("dialog");
    const expectAsLeft = (read = 1) => {
      // The same menu, never closed and opened again.
      expect(menu).toBeInTheDocument();
      expect(
        within(menu).getByRole("tab", { name: "External" }),
      ).toHaveAttribute("aria-selected", "true");
      expect(within(menu).getByRole("group", { name: row })).toHaveTextContent(
        EXTERNAL_URL,
      );
      expect(reads).toBe(read);
    };
    expectAsLeft();
    return { menu, expectAsLeft };
  }

  function expectClosed() {
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.body).not.toHaveTextContent("s3cret");
  }

  it("stays through returns to the tab that change nothing", async () => {
    const { expectAsLeft } = await openExternal();
    for (let i = 0; i < 2; i++) {
      await returnToTab();
      expectAsLeft();
    }
    // Nor does the 25 s poll touch it.
    await advance(RESOURCE_POLL_INTERVAL_MS);
    expectAsLeft();
  });

  // The two checks behind the button: the caller's role in the workspace, and
  // the datastore's own answer (Admins alone in a protected environment).
  describe.each([
    ["role's", "role"],
    ["datastore's own", true],
  ] as const)("while the %s check", (_, check) => {
    it("is slow", async () => {
      const { expectAsLeft } = await openExternal();
      hold = check;
      await returnToTab();
      expect(held).toHaveLength(1);
      expectAsLeft();
      await advance(CAPABILITY_FRESHNESS_MS);
      expectAsLeft();
      await settle("answer");
      expectAsLeft();
    });

    it("has failed, though a closed menu waits for the next answer", async () => {
      const { menu, expectAsLeft } = await openExternal();
      hold = check;
      await returnToTab();
      await settle("fail");
      expectAsLeft();

      fireEvent.keyDown(menu, { key: "Escape" });
      await advance(0);
      expectClosed();
      expect(connect()).toBeDisabled();
      await returnToTab();
      expect(connect()).toBeEnabled();
      expectClosed();
      expect(reads).toBe(1);
    });

    it("refuses: then it closes, and stays closed", async () => {
      await openExternal();
      if (check === "role") roleLacks = ["can_view_sensitive"];
      else outcome = "denied";
      await returnToTab();
      expectClosed();
      expect(connect()).toBeDisabled();

      roleLacks = [];
      outcome = "allowed";
      await returnToTab();
      expect(connect()).toBeEnabled();
      expectClosed();
      expect(reads).toBe(1);
    });
  });

  it("reads again when the role changed and may still read them", async () => {
    const { expectAsLeft } = await openExternal();
    roleLacks = ["can_manage"];
    await returnToTab();
    expectAsLeft(2);
  });

  // An Admin made a Developer keeps the role's say, not a protected
  // environment's: nothing is asked of bex-api that it would refuse.
  it("waits for the datastore's own check before it reads for a changed role", async () => {
    const { menu } = await openExternal();
    roleLacks = ["can_manage"];
    outcome = "denied";
    hold = true;
    await returnToTab();
    expect(menu).toBeInTheDocument();
    expect(menu).not.toHaveTextContent("s3cret");
    expect(reads).toBe(1);

    await settle("answer");
    expectClosed();
    expect(reads).toBe(1);
  });
});

describe.each([
  [
    "a Postgres's",
    () => (
      <DatabaseConnections id={POSTGRES.id} isPublic poolerEnabled={false} />
    ),
  ],
  [
    "a Key Value's",
    () => (
      <KeyValueConnections
        id={KEY_VALUE.id}
        name="cache"
        internalAuth
        isPublic
        externalCertificate="publiclyTrusted"
      />
    ),
  ],
] as const)("%s strings revealed on its Info card", (_, card) => {
  const HIDE = { name: /^hide/i };

  async function revealStrings() {
    await renderPage(card());
    fireEvent.click(
      screen.getByRole("button", { name: /reveal connection info/i }),
    );
    await advance(0);
    expect(screen.getByRole("button", HIDE)).toBeEnabled();
  }

  it.each(["answer", "fail"] as const)(
    "stay through a return to the tab whose check comes to: %s",
    async (kind) => {
      await revealStrings();
      hold = "role";
      await returnToTab();
      expect(screen.getByRole("button", HIDE)).toBeEnabled();
      await settle(kind);
      expect(screen.getByRole("button", HIDE)).toBeEnabled();
      expect(reads).toBe(1);
    },
  );

  it("leave the page once the role may not read them", async () => {
    await revealStrings();
    roleLacks = ["can_view_sensitive"];
    await returnToTab();
    expect(screen.queryByRole("button", HIDE)).toBeNull();
    expect(
      screen.getByRole("button", { name: /reveal connection info/i }),
    ).toBeDisabled();
  });
});
