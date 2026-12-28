import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ServiceComputePage } from "@/features/services/components/service-compute-page";
import { ServiceDetailHeader } from "@/features/services/components/service-detail-header";
import { useServer } from "@/features/services/hooks/use-server";
import { deriveStatus, toServiceViews } from "@/features/services/lib/status";
import { ServicesDocument } from "@/graphql/definitions";
import { fakeBexApi } from "@/test/fake-bex-api";

/**
 * w3-routine/280: the service read a page holds when a plan is saved is from
 * before the save, and the next one is a poll away. The save's own answer says
 * that its deploy applies the plan, and that a paid plan lifted the Free plan's
 * suspension (w3-routine/283). Real cache, hooks, page and header; the fake API
 * answers the save with the fields it selects, and no second service read comes.
 */

vi.mock("@/features/services/components/scaling-recent-metrics", () => ({
  ScalingRecentMetrics: () => null,
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const FREE = { id: "free", planId: "free", name: "Free", monthlyUsd: "0" };
const STARTER = {
  id: "starter",
  planId: "0.5c-512mb",
  name: "Starter",
  monthlyUsd: "4.90",
};
const waiting = {
  undeployedChanges: true,
  undeployedChangesApplying: false,
  undeployedChangesReason: "saved",
};

/** A Free service one of its plan's allowances suspended. */
const heldFor = (billingSuspension: string) => ({
  suspended: "suspended",
  suspenders: ["billing"],
  billingSuspension,
  phase: "Hibernated",
});

/** The service header over the same cached service, as the layout draws it. */
function Header() {
  const { service } = useServer("srv-1", { poll: false });
  return service ? (
    <div data-testid="header">
      <ServiceDetailHeader service={service} pending={null} />
    </div>
  ) : null;
}

function renderCompute(before: Record<string, unknown>) {
  const service = {
    __typename: "Service",
    id: "srv-1",
    name: "web",
    type: "web_service",
    suspended: "not_suspended",
    phase: "Running",
    revision: "rev-1",
    plan: "free",
    runningPlan: "free",
    replicas: 1,
    ...before,
  };
  const { client, names } = fakeBexApi({
    Server: { server: service },
    Services: { services: [service] },
    InstanceTypes: {
      instanceTypes: [FREE, STARTER].map((it) => ({
        __typename: "InstanceType",
        cpu: "500m",
        memory: "512Mi",
        usdPerMinute: "0",
        available: true,
        ...it,
      })),
    },
    AutoscalingConfig: {},
    UpdateServicePlan: {
      updateServicePlan: {
        __typename: "Service",
        id: "srv-1",
        plan: "starter",
        latestDeployId: "dep-1",
        suspended: "not_suspended",
        suspenders: [],
        billingSuspension: null,
        ...waiting,
        undeployedChangesApplying: true,
      },
    },
  });
  const root = createRootRoute();
  const compute = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/compute",
    component: () => (
      <>
        <Header />
        <ServiceComputePage serviceId="srv-1" />
      </>
    ),
  });
  const router = createRouter({
    routeTree: root.addChildren([compute]),
    history: createMemoryHistory({
      initialEntries: ["/services/srv-1/compute"],
    }),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  return { client, names };
}

async function savePlan() {
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  fireEvent.click(await screen.findByRole("radio", { name: /Starter/ }));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Update compute",
    }),
  );
  return screen.findByTestId("compute-plan-pending-deploy");
}

describe("Compute page from a plan save's answer on (w3-routine/280)", () => {
  it.each([
    ["with a saved change already waiting", waiting],
    [
      "on a service suspended for its Free instance hours",
      heldFor("free_tier_usage_exceeded"),
    ],
    [
      "after a first deploy that failed once its instances started",
      { phase: "Failed", revision: "" },
    ],
    [
      "after a first deploy that was canceled once its instances started",
      { phase: "Canceled", revision: "" },
    ],
  ])("asks for no other deploy %s", async (_name, before) => {
    const { names } = renderCompute(before);

    expect(await savePlan()).toHaveTextContent(
      "Currently running Free. Starter takes effect when the current deploy finishes.",
    );
    expect(document.body).not.toHaveTextContent(
      /next deploy|Deploy the saved compute plan/,
    );
    expect(screen.getByTestId("header")).toHaveTextContent(
      "Saved changes go live when the current deploy finishes.",
    );
    expect(names().filter((name) => name === "Server")).toHaveLength(1);
  });
});

describe("Service status from a plan save's answer on (w3-routine/283)", () => {
  it.each([
    [
      "spent instance hours",
      "free_tier_usage_exceeded",
      "Free usage limit reached",
    ],
    ["high egress", "free_tier_high_egress", "Service suspended"],
  ])(
    "drops the suspension for %s and promises no wake",
    async (_name, billingSuspension, notice) => {
      const { client, names } = renderCompute(heldFor(billingSuspension));
      const list = { query: ServicesDocument, variables: { ownerId: "tea-1" } };
      await client.query(list);
      const listed = () =>
        toServiceViews(client.readQuery(list)?.services).map(
          (row) => deriveStatus(row).key,
        );
      expect(listed()).toEqual(["suspended"]);
      const header = await screen.findByTestId("header");
      expect(header).toHaveTextContent(notice);
      expect(
        within(header).getByRole("link", { name: "Upgrade compute plan" }),
      ).toBeInTheDocument();

      await savePlan();

      expect(header).not.toHaveTextContent(
        /Free usage limit reached|suspended|Upgrade compute plan/i,
      );
      expect(header).not.toHaveTextContent(/Sleeping|wakes on the next/);
      expect(within(header).getByText("Pending")).toBeInTheDocument();
      expect(listed()).toEqual(["pending"]);
      expect(names().filter((name) => name === "Server")).toHaveLength(1);
    },
  );
});
