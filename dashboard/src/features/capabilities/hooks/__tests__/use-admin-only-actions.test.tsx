import { describe, expect, it, vi, beforeEach } from "vitest";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { renderHook } from "@testing-library/react";
import {
  DatabaseActionsDocument,
  EnvGroupActionsDocument,
} from "@/graphql/definitions";
import { toResourceSnapshot } from "@/features/capabilities/lib/resource-actions";
import type { ResourceActionsState } from "@/features/capabilities/hooks/use-resource-actions";

vi.unmock("@/features/capabilities/hooks/use-admin-only-actions");

const projection = vi.hoisted(() => ({
  state: null as unknown,
  asked: [] as unknown[][],
  client: null as unknown,
}));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => projection.client,
}));
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useAdminOnlyProjection: (...args: unknown[]) => {
    projection.asked.push(args);
    return projection.state;
  },
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-test" }),
}));

const { useAdminOnlyActions, useAdminOnlyGates } =
  await import("@/features/capabilities/hooks/use-admin-only-actions");

function ready(
  id: string,
  rows: { action: string; outcome: string; reason: string | null }[],
): ResourceActionsState {
  return {
    status: "ready",
    snapshot: toResourceSnapshot(
      "tea-test",
      id,
      rows.map((row) => ({ ...row, precondition: null })),
    ),
    refresh: async () => undefined,
  };
}

let client: ApolloClient;

beforeEach(() => {
  projection.asked = [];
  client = new ApolloClient({
    cache: new InMemoryCache(),
    link: ApolloLink.empty(),
  });
  projection.client = client;
});

// w4/m594: each control a protected environment keeps to Admins reads the
// resource's own projection, so the reason it shows is bex-api's decision.
describe("useAdminOnlyActions", () => {
  it("names the admin-only reason a protected Developer is refused with", () => {
    projection.state = ready("evg-1", [
      {
        action: "update_env_vars",
        outcome: "denied",
        reason: "protected_environment_admin_required",
      },
      { action: "view_env_vars", outcome: "allowed", reason: null },
    ]);
    const { result } = renderHook(() =>
      useAdminOnlyActions("envGroup", "evg-1", "linked"),
    );
    expect(projection.asked).toContainEqual(["envGroup", "evg-1", "linked"]);
    expect(result.current("update_env_vars")).toBe(
      "This action is limited to admins.",
    );
    expect(result.current("view_env_vars")).toBeUndefined();
  });

  it("names a Viewer's role reason", () => {
    projection.state = ready("dpg-1", [
      {
        action: "view_connection_info",
        outcome: "denied",
        reason: "insufficient_permission",
      },
    ]);
    const { result } = renderHook(() =>
      useAdminOnlyActions("database", "dpg-1"),
    );
    expect(result.current("view_connection_info")).toBe(
      "Your role can’t perform this action. Ask a workspace admin.",
    );
  });

  it("fails closed while checking, for a row it never got, and for another resource", () => {
    projection.state = { status: "checking", refresh: async () => undefined };
    const checking = renderHook(() => useAdminOnlyActions("keyValue", "red-1"));
    expect(checking.result.current("update_ip_allow_list")).toBe(
      "Checking whether you can perform this action…",
    );

    projection.state = ready("red-2", [
      { action: "update_ip_allow_list", outcome: "allowed", reason: null },
    ]);
    const other = renderHook(() => useAdminOnlyActions("keyValue", "red-1"));
    expect(other.result.current("update_ip_allow_list")).toBe(
      "The server could not confirm this action right now. Try again.",
    );
  });

  // w4/724: a service's delete reads its own serverActions row.
  it("reads a service's delete decision", () => {
    projection.state = ready("srv-1", [
      {
        action: "delete",
        outcome: "denied",
        reason: "protected_environment_admin_required",
      },
    ]);
    const { result } = renderHook(() =>
      useAdminOnlyActions("service", "srv-1"),
    );
    expect(projection.asked).toContainEqual(["service", "srv-1", undefined]);
    expect(result.current("delete")).toBe("This action is limited to admins.");
  });

  it("refuses nothing without a resource", () => {
    projection.state = { status: "checking", refresh: async () => undefined };
    const { result } = renderHook(() => useAdminOnlyActions("envGroup", null));
    expect(result.current("delete")).toBeUndefined();
  });

  // w35/m823: persistent disk actions read the service's serverActions rows.
  it("reads a service's disk action decisions for a Developer in a protected environment", () => {
    projection.state = ready("srv-1", [
      {
        action: "add_disk",
        outcome: "denied",
        reason: "protected_environment_admin_required",
      },
      { action: "update_disk", outcome: "allowed", reason: null },
      {
        action: "delete_disk",
        outcome: "denied",
        reason: "protected_environment_admin_required",
      },
      {
        action: "restore_disk_snapshot",
        outcome: "denied",
        reason: "protected_environment_admin_required",
      },
    ]);
    const { result } = renderHook(() =>
      useAdminOnlyActions("service", "srv-1"),
    );
    expect(result.current("add_disk")).toBe(
      "This action is limited to admins.",
    );
    expect(result.current("update_disk")).toBeUndefined();
    expect(result.current("delete_disk")).toBe(
      "This action is limited to admins.",
    );
    expect(result.current("restore_disk_snapshot")).toBe(
      "This action is limited to admins.",
    );
  });
});

// w6/448, w3-routine/285: Render's no-permission card, and a text field turned
// off, stand on a settled refusal alone.
describe("useAdminOnlyGates", () => {
  const ADMIN_ONLY = "This action is limited to admins.";
  const CHECKING = "Checking whether you can perform this action…";
  const UNAVAILABLE =
    "The server could not confirm this action right now. Try again.";
  const row = (outcome: string, reason: string | null = null) => ({
    __typename: "ActionDecision" as const,
    action: "manage_credentials",
    outcome,
    reason,
    precondition: null,
  });
  const DENIED = row("denied", "protected_environment_admin_required");
  /** What the page's earlier check of the same database left in the cache. */
  const remember = (id: string, decision: typeof DENIED) =>
    client.writeQuery({
      query: DatabaseActionsDocument,
      variables: { id, ownerId: "tea-test" },
      data: { databaseActions: [decision] },
    });
  const gate = () =>
    renderHook(() =>
      useAdminOnlyGates("database", "dpg-1", true),
    ).result.current("manage_credentials");
  const unsettled = (status: "checking" | "unavailable") => ({
    status,
    refresh: async () => undefined,
  });

  it("is refused by a denied decision, and allowed by an allowed one", () => {
    projection.state = ready("dpg-1", [DENIED]);
    expect(gate()).toEqual({ reason: ADMIN_ONLY, refused: true });
    expect(projection.asked).toContainEqual(["database", "dpg-1", true]);

    projection.state = ready("dpg-1", [row("allowed")]);
    expect(gate()).toEqual({ reason: undefined, refused: false });
  });

  it("holds without refusing while the first check runs, or could not decide", () => {
    projection.state = unsettled("checking");
    expect(gate()).toEqual({ reason: CHECKING, refused: false });

    projection.state = ready("dpg-1", [row("unavailable")]);
    expect(gate()).toEqual({ reason: UNAVAILABLE, refused: false });
  });

  it("keeps the last answer's refusal through a re-check, and only a refusal", () => {
    projection.state = unsettled("checking");
    remember("dpg-1", DENIED);
    expect(gate()).toEqual({ reason: ADMIN_ONLY, refused: true });

    // Nothing is enabled from the cache.
    remember("dpg-1", row("allowed"));
    expect(gate()).toEqual({ reason: CHECKING, refused: false });
  });

  it("reads the last answer of the resource's own kind", () => {
    projection.state = unsettled("checking");
    client.writeQuery({
      query: EnvGroupActionsDocument,
      variables: { id: "evg-1", ownerId: "tea-test" },
      data: {
        envGroupActions: [
          { ...DENIED, action: "update_env_vars" },
          { ...row("allowed"), action: "view_env_vars" },
        ],
      },
    });
    const { result } = renderHook(() => useAdminOnlyGates("envGroup", "evg-1"));
    expect(result.current("update_env_vars")).toEqual({
      reason: ADMIN_ONLY,
      refused: true,
    });
    expect(result.current("view_env_vars")).toEqual({
      reason: CHECKING,
      refused: false,
    });
  });

  it("takes no other database's answer, nor the last one once a check failed", () => {
    projection.state = unsettled("checking");
    remember("dpg-2", DENIED);
    expect(gate().refused).toBe(false);

    remember("dpg-1", DENIED);
    projection.state = unsettled("unavailable");
    expect(gate()).toEqual({ reason: UNAVAILABLE, refused: false });
  });
});
