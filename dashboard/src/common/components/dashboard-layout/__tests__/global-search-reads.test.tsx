import { act, fireEvent, render, screen } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { describe, expect, it, vi } from "vitest";
import { ServicesDocument } from "@/graphql/definitions";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import { GlobalSearchDialog } from "../global-search-dialog";

// w39/m8: the search shows the cached lists at once and reads each once more as
// it opens, so a status is as of opening it; then it reads nothing (w36/m1148).
// Real hooks over a real Apollo client and a fake bex-api that records reads.

vi.mock("@tanstack/react-router", async () => ({
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));
vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext("tea-1"),
);
vi.mock("@/features/capabilities/hooks/use-workspace-admin", () => ({
  useWorkspaceAdmin: () => true,
}));
vi.mock("@/config/use-growthbook", () => ({
  useAgentsFeatureEnabled: () => true,
}));
vi.mock("../use-router-nav-available", () => ({
  useRouterNavAvailable: () => true,
}));

const project = {
  __typename: "Project",
  id: "prj-1",
  name: "shop",
  serviceIds: ["srv-1"],
};

function answers(): Record<string, Answers> {
  return {
    Services: {
      services: [
        {
          __typename: "Service",
          id: "srv-1",
          name: "api",
          type: "web_service",
          suspended: "not_suspended",
          phase: "Running",
        },
      ],
    },
    Databases: { databases: [] },
    KeyValues: { keyValues: [] },
    Projects: { projects: [project] },
    EnvGroups: { envGroups: [] },
    Blueprints: { blueprints: [] },
    BuildSources: { buildSources: [] },
    SandboxGroups: { sandboxGroups: [] },
    WebhookEndpoints: { webhookEndpoints: [] },
    Documents: { documents: [] },
    EnvGroupScopeIndex: {
      projects: [project],
      workspaceEnvironments: [
        {
          __typename: "Environment",
          id: "evm-1",
          name: "Production",
          projectId: "prj-1",
          serviceIds: ["srv-1"],
        },
      ],
    },
  };
}

const LISTS = [
  "Blueprints",
  "BuildSources",
  "Databases",
  "EnvGroupScopeIndex",
  "EnvGroups",
  "KeyValues",
  "SandboxGroups",
  "Services",
  "WebhookEndpoints",
];

describe("GlobalSearchDialog's reads (w39/m8)", () => {
  it("reads each list once per opening over the cached rows, and none while open", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const data = answers();
      const api = fakeBexApi(data);
      const dialog = (open: boolean) => (
        <ApolloProvider client={api.client}>
          <GlobalSearchDialog open={open} onOpenChange={vi.fn()} />
        </ApolloProvider>
      );
      const { rerender } = render(dialog(true));
      await settle();
      const search = () =>
        fireEvent.change(screen.getByRole("combobox"), {
          target: { value: "api" },
        });
      search();
      const row = () => screen.getByRole("option", { name: /^api / });
      expect(row()).toHaveTextContent("shop / Production");
      expect(row()).toHaveTextContent("Running");
      // With nothing cached, the projects are also read on their own, and the
      // documents once for good: only a release changes them (w4/m1211).
      expect(api.names().sort()).toEqual(
        [...LISTS, "Documents", "Projects"].sort(),
      );

      rerender(dialog(false));
      await settle();
      // Suspended elsewhere meanwhile.
      const services = data.Services as { services: { suspended: string }[] };
      services.services[0].suspended = "suspended";
      let from = api.asked.length;
      rerender(dialog(true));
      search();
      // The cached row is there before the answer, with no Loading row.
      expect(row()).toHaveTextContent("Running");
      expect(screen.queryByText("Loading…")).toBeNull();
      await settle();
      expect(row()).toHaveTextContent("Suspended");
      expect(api.names().slice(from).sort()).toEqual(LISTS);

      from = api.asked.length;
      await act(() => vi.advanceTimersByTimeAsync(10 * 60_000));
      expect(api.names().slice(from)).toEqual([]);

      // A page's own later read reaches the open search through the cache.
      services.services[0].suspended = "not_suspended";
      await act(async () => {
        await api.client.query({
          query: ServicesDocument,
          variables: { ownerId: "tea-1" },
          fetchPolicy: "network-only",
        });
      });
      await settle();
      expect(row()).toHaveTextContent("Running");
      expect(api.names().slice(from)).toEqual(["Services"]);
    } finally {
      vi.useRealTimers();
    }
  });
});
