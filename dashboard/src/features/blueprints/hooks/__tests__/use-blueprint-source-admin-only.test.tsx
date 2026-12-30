import type { ReactNode } from "react";
import { ApolloProvider } from "@apollo/client/react";
import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { placementServer } from "@/test/mocks/placement-server";
import type {
  BlueprintResource,
  BlueprintView,
} from "@/features/blueprints/types";
import { useBlueprintSourceAdminOnly } from "../use-blueprint-source-admin-only";

let canManage = false;
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ loaded: true, canManage }),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-test" }),
}));

let server: ReturnType<typeof placementServer>;
beforeEach(() => {
  canManage = false;
  server = placementServer();
  server.project("shop");
  server.environment("production", "shop", {
    protectedStatus: "protected",
    serviceIds: ["srv-prod"],
    envGroupIds: ["evg-prod"],
  });
  server.environment("staging", "shop", { serviceIds: ["srv-staging"] });
  const group = (id: string, ...serviceLinks: string[]) => {
    server.envGroups[id] = { name: id, environmentId: null, serviceLinks };
  };
  group("evg-prod");
  group("evg-linked", "srv-staging", "srv-prod");
  group("evg-staging", "srv-staging", "srv-deleted");
  group("evg-unlinked");
});

const group = (id: string): BlueprintResource => ({
  id,
  name: id,
  type: "environment_group",
});

async function adminOnly(...resources: BlueprintResource[]) {
  const client = server.client();
  const { result } = renderHook(
    () => useBlueprintSourceAdminOnly({ resources } as BlueprintView),
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
      ),
    },
  );
  await waitFor(() => expect(server.log).not.toHaveLength(0));
  await new Promise((resolve) => setTimeout(resolve, 20));
  return result.current;
}

const reads = () => server.log.map(({ op }) => op).sort();

describe("useBlueprintSourceAdminOnly", () => {
  it("counts a managed group in a protected environment or linked to a service in one", async () => {
    expect(await adminOnly(group("evg-prod"))).toBe(true);
    expect(await adminOnly(group("evg-linked"))).toBe(true);
    expect(await adminOnly(group("evg-unlinked"), group("evg-linked"))).toBe(
      true,
    );
    expect(await adminOnly(group("evg-staging"))).toBe(false);
    expect(await adminOnly(group("evg-unlinked"))).toBe(false);
  });

  it("reads the links only for a non-Admin whose Blueprint manages a group", async () => {
    await adminOnly(group("evg-linked"));
    expect(reads()).toEqual(["EnvGroupScopeIndex", "EnvGroups"]);

    server.log.length = 0;
    await adminOnly({ id: "srv-staging", name: "api", type: "web_service" });
    expect(reads()).toEqual(["EnvGroupScopeIndex"]);

    server.log.length = 0;
    canManage = true;
    expect(await adminOnly(group("evg-linked"))).toBe(false);
    expect(reads()).toEqual(["EnvGroupScopeIndex"]);
  });
});
