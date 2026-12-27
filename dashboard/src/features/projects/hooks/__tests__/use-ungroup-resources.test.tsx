import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { ApolloProvider } from "@apollo/client/react";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { useUngroupResources } from "@/features/projects/hooks/use-ungroup-resources";
import type { ResourceRow } from "@/features/projects/types";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { placementServer } from "@/test/mocks/placement-server";

// Render's Move to the workspace (w1/m685): the real hook and Apollo cache
// over a small server with bex-api's placement rules.
const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
}));
vi.mock("sonner", () => ({ toast }));
const invalidate = vi.hoisted(() => vi.fn(async () => undefined));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouter: () => ({ invalidate }),
}));
// The selected workspace; null before one is chosen.
const selected = vi.hoisted(() => ({ id: "tea-test" as string | null }));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  const context = mockWorkspaceContext();
  return {
    useWorkspace: () => ({
      ...context.useWorkspace(),
      currentWorkspaceId: selected.id,
    }),
  };
});

const row = (kind: ResourceRow["kind"], id: string) =>
  ({
    kind,
    id,
    name: id,
    ...(kind === "sandboxgroup"
      ? { sandboxGroup: { environmentId: "production" } }
      : {}),
  }) as ResourceRow;

const shop = { id: "shop", name: "shop" };
let server: ReturnType<typeof placementServer>;

beforeEach(() => {
  selected.id = "tea-test";
  for (const mock of Object.values(toast)) mock.mockReset();
  invalidate.mockClear();
  server = placementServer();
  server.project("shop", { serviceIds: ["loose"] });
  server.environment("production", "shop", {
    serviceIds: ["web", "api"],
    databaseIds: ["db"],
    keyValueIds: ["kv"],
    envGroupIds: ["evg"],
  });
  server.environment("staging", "shop", { serviceIds: ["canary"] });
  server.envGroups.evg = {
    name: "secrets",
    environmentId: "production",
    serviceLinks: ["web"],
  };
  server.sandboxGroups.agents = "production";
});

async function renderUngroup() {
  const client = server.client();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  const hook = renderHook(
    () => ({
      ...useUngroupResources(),
      // The project page's own environments, which must show the result.
      environments: useEnvironments("shop", { poll: false }).environments,
    }),
    { wrapper },
  );
  await waitFor(() => expect(hook.result.current.environments).toHaveLength(2));
  const ungroup = async (...rows: ResourceRow[]) => {
    let left: ResourceRow[] = [];
    await act(async () => {
      left = await hook.result.current.ungroup(shop, rows);
    });
    return left.map((r) => r.id);
  };
  return { hook, ungroup };
}

describe("useUngroupResources", () => {
  it("takes every kind out of its environment and project, and nothing else", async () => {
    const { hook, ungroup } = await renderUngroup();
    const all = [
      row("service", "web"),
      row("database", "db"),
      row("keyvalue", "kv"),
      row("sandboxgroup", "agents"),
    ];
    expect(await ungroup(...all)).toEqual(["web", "db", "kv", "agents"]);

    expect(server.projects.shop).toMatchObject({
      serviceIds: ["loose", "api", "canary"],
      databaseIds: [],
      keyValueIds: [],
    });
    expect(server.environments.staging.serviceIds).toEqual(["canary"]);
    expect(server.sandboxGroups.agents).toBeNull();
    // The env group stays: it leaves from its own page, as on Render (w1/177).
    expect(server.envGroups.evg.environmentId).toBe("production");
    // The section shows it, and the page's project is read again.
    await waitFor(() =>
      expect(hook.result.current.environments[0]).toMatchObject({
        serviceIds: ["api"],
        databaseIds: [],
        keyValueIds: [],
        envGroupIds: ["evg"],
      }),
    );
    expect(server.log.map(({ op }) => op)).not.toContain("MoveEnvGroup");
    expect(invalidate).toHaveBeenCalledOnce();
    // "Moved 4 services out of shop.", into no environment.
    expect(toast.success).toHaveBeenCalledOnce();
    expect(toast.success.mock.calls[0][0].props).toStrictEqual({
      rows: all,
      project: shop,
    });
    expect(hook.result.current.ungrouping).toBe(false);
  });

  it("keeps the members another session added to the project meanwhile", async () => {
    const { ungroup } = await renderUngroup();
    server.projects.shop.serviceIds.push("placed-by-them");
    await ungroup(row("service", "web"));
    expect(server.projects.shop.serviceIds).toContain("placed-by-them");
  });

  it("returns only what left, and says why the rest stayed", async () => {
    const { ungroup } = await renderUngroup();
    server.intercept = (op) =>
      op === "SetProjectServices"
        ? { error: codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED") }
        : undefined;
    expect(
      await ungroup(
        row("service", "web"),
        row("service", "api"),
        row("database", "db"),
      ),
    ).toEqual(["db"]);
    // One reason, said once for the two services.
    expect(toast.error.mock.calls).toEqual([
      [
        "Only an admin can create resources in a protected environment or move them into or out of it.",
      ],
    ]);
  });

  it("writes nothing when it cannot read the project's members", async () => {
    const { hook, ungroup } = await renderUngroup();
    server.intercept = (op) =>
      op === "EnvGroupScopeIndex"
        ? { error: new Error("Failed to fetch") }
        : undefined;
    expect(await ungroup(row("service", "web"))).toEqual([]);
    expect(server.writes()).toEqual([]);
    expect(toast.error).toHaveBeenCalledWith(
      "Couldn't move service. Please try again in a bit. Sorry!",
    );
    expect(hook.result.current.ungrouping).toBe(false);
  });

  // The API refuses a blank ownerId (w7/114), where it once read one as the
  // caller's default workspace.
  it("sends no ownerId for a sandbox group before a workspace is selected", async () => {
    selected.id = null;
    const { ungroup } = await renderUngroup();
    expect(await ungroup(row("sandboxgroup", "agents"))).toEqual(["agents"]);
    const sent = server.log.filter(
      ({ op }) => op === "SetSandboxGroupEnvironment",
    );
    expect(sent).toHaveLength(1);
    expect(sent[0].vars.ownerId).toBeUndefined();
  });

  it.each([
    ["SetProjectServices", row("service", "web")],
    ["SetSandboxGroupEnvironment", row("sandboxgroup", "agents")],
  ])(
    "counts a %s whose answer was lost, once it reads that it landed",
    async (write, resource) => {
      const { ungroup } = await renderUngroup();
      server.intercept = (op) => (op === write ? { lost: true } : undefined);
      expect(await ungroup(resource)).toEqual([resource.id]);
      expect(toast.error).not.toHaveBeenCalled();
    },
  );
});
