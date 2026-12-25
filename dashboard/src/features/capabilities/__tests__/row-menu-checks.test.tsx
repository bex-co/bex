// A resource list's rows ask what they may do only while a row's menu (or a
// service row's Suspend dialog) is open (w22/135). Each answer spends a token
// of the caller's and the workspace's 500-a-minute budget, and every capability
// renewal (a 25 s poll, a return to the tab) asks again, so an idle 40-row
// list asked 96 times a minute. These tests drive the REAL CapabilitiesProvider
// and projections; the Suspend dialog's own renewal is confirm-through-refresh.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";

vi.unmock("@/features/capabilities/hooks/use-capabilities");

const apolloQuery = vi.fn();
// One stable client, as in the app: projections refetch when it changes.
const client = { query: apolloQuery };
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => client,
  useMutation: () => [vi.fn(), { loading: false }],
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-test" }),
}));
vi.mock("sonner", () => ({
  toast: { error: vi.fn(), success: vi.fn(), warning: vi.fn() },
}));
vi.mock("@tanstack/react-router", async () => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    Link: PlainLink,
    useNavigate: () => vi.fn(),
    useRouter: () => ({ state: { location: { pathname: "/" } } }),
  };
});
vi.mock("@/features/projects/components/move-resource-menu", () => ({
  MoveResourceMenu: () => null,
}));

import {
  DatabaseActionsDocument,
  KeyValueActionsDocument,
  ServerActionsDocument,
  ViewerCapabilitiesDocument,
} from "@/graphql/definitions";
import { CapabilitiesProvider } from "@/features/capabilities/context/capabilities-provider";
import { resetAccessGenerationForTests } from "@/features/capabilities/lib/access-generation";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { ServiceRowActions } from "@/features/services/components/service-row-actions";
import { DatabaseRowActions } from "@/features/databases/components/database-row-actions";
import { KeyValueRowActions } from "@/features/keyvalue/components/key-value-row-actions";
import type { ServiceView } from "@/features/services/types";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";

const PROJECTIONS = new Map<unknown, string>([
  [ServerActionsDocument, "serverActions"],
  [DatabaseActionsDocument, "databaseActions"],
  [KeyValueActionsDocument, "keyValueActions"],
]);
const CAPABILITIES = [
  "can_view",
  "can_view_logs",
  "can_operate",
  "can_create",
  "can_view_sensitive",
  "can_manage_keys",
  "can_manage",
  "can_manage_billing",
];
const ADMIN_ONLY = "This action is limited to admins.";

let lifecycleAnswer: { outcome: string; reason: string | null };
let asked: { field: string; id: string }[];
let polls: number;

function answer(query: unknown) {
  if (query === ViewerCapabilitiesDocument) {
    polls++;
    return {
      data: {
        viewerCapabilities: {
          role: "DEVELOPER",
          grants: CAPABILITIES.map((action) => ({
            action,
            outcome: "allowed",
            reason: null,
          })),
        },
      },
    };
  }
  const field = PROJECTIONS.get(query);
  if (!field) throw new Error("unexpected query");
  return {
    data: {
      [field]: ["suspend", "resume"].map((action) => ({
        __typename: "ActionDecision",
        action,
        ...lifecycleAnswer,
        precondition: null,
      })),
    },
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
  lifecycleAnswer = { outcome: "allowed", reason: null };
  asked = [];
  polls = 0;
  apolloQuery
    .mockReset()
    .mockImplementation(
      (opts: { query: unknown; variables: { id?: string } }) => {
        const field = PROJECTIONS.get(opts.query);
        if (field) asked.push({ field, id: opts.variables.id ?? "" });
        return new Promise((resolve) =>
          queueMicrotask(() => resolve(answer(opts.query))),
        );
      },
    );
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

async function flush() {
  for (let i = 0; i < 5; i++) {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
  }
}

async function wait(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
  await flush();
}

function service(n: number): ServiceView {
  return {
    id: `srv-${n}`,
    name: `web-${n}`,
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: null,
    createdAt: null,
    replicas: 1,
    revision: "r1",
  } as ServiceView;
}

function database(n: number): DatabaseView {
  return {
    id: `dpg-${n}`,
    name: `db-${n}`,
    status: "available",
    plan: "free",
    version: "18",
    diskSizeGB: 1,
    createdAt: null,
    public: false,
    suspended: "not_suspended",
  };
}

function keyValue(n: number): KeyValueView {
  return {
    id: `red-${n}`,
    name: `kv-${n}`,
    status: "available",
    plan: "starter",
    version: "8",
    createdAt: null,
    externalHost: null,
    public: false,
    suspended: false,
  };
}

/** 40 mixed rows, as a large project's resource table draws them. */
function renderList() {
  const range = (count: number) => Array.from({ length: count }, (_, n) => n);
  render(
    <CapabilitiesProvider>
      {range(14).map((n) => (
        <ServiceRowActions
          key={`srv-${n}`}
          service={service(n)}
          pending={null}
          onRun={vi.fn()}
        />
      ))}
      {range(13).map((n) => (
        <DatabaseRowActions key={`dpg-${n}`} database={database(n)} />
      ))}
      {range(13).map((n) => (
        <KeyValueRowActions key={`red-${n}`} keyValue={keyValue(n)} />
      ))}
    </CapabilitiesProvider>,
  );
}

const ROWS = [
  { kind: "service", field: "serverActions", id: "srv-3", name: "web-3" },
  { kind: "Postgres", field: "databaseActions", id: "dpg-3", name: "db-3" },
  { kind: "Key Value", field: "keyValueActions", id: "red-3", name: "kv-3" },
] as const;

async function openMenu(name: string) {
  fireEvent.keyDown(
    screen.getByRole("button", { name: `Actions for ${name}` }),
    { key: "Enter" },
  );
  await flush();
}

async function closeMenu() {
  fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });
  await flush();
  expect(screen.queryByRole("menu")).toBeNull();
}

describe("an idle resource list (w22/135)", () => {
  it("asks no row's actions on mount, over five minutes of polls, or on a return to the tab", async () => {
    renderList();
    await flush();
    expect(polls).toBeGreaterThan(0);
    expect(asked).toEqual([]);

    const before = polls;
    await wait(5 * 60_000);
    // The shared capability poll kept renewing; no row followed it.
    expect(polls).toBeGreaterThanOrEqual(before + 10);
    expect(asked).toEqual([]);

    const beforeReturn = polls;
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      window.dispatchEvent(new Event("focus"));
    });
    await flush();
    expect(polls).toBeGreaterThan(beforeReturn);
    expect(asked).toEqual([]);
  });

  it.each(ROWS)(
    "asks a $kind row's actions once its menu opens, renews them while it is open, and stops once it closes",
    async ({ field, id, name }) => {
      renderList();
      await flush();

      await openMenu(name);
      expect(asked).toEqual([{ field, id }]);
      expect(screen.getByRole("menuitem", { name: "Suspend" })).toBeEnabled();
      expect(
        screen.getByRole("menuitem", { name: "Suspend" }),
      ).not.toHaveAttribute("aria-disabled");

      await wait(RESOURCE_POLL_INTERVAL_MS);
      expect(asked).toEqual([
        { field, id },
        { field, id },
      ]);

      await closeMenu();
      await wait(5 * 60_000);
      expect(asked).toHaveLength(2);
    },
  );

  it.each(ROWS)(
    "still tells a Developer in a protected environment that a $kind row's Suspend is limited to admins",
    async ({ name }) => {
      lifecycleAnswer = {
        outcome: "denied",
        reason: "protected_environment_admin_required",
      };
      renderList();
      await flush();

      await openMenu(name);
      const suspend = screen.getByRole("menuitem", { name: "Suspend" });
      expect(suspend).toHaveAttribute("aria-disabled", "true");
      fireEvent.focus(suspend);
      await flush();
      expect(screen.getByRole("tooltip")).toHaveTextContent(ADMIN_ONLY);
    },
  );
});
