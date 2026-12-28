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
import { useServer } from "@/features/services/hooks/use-server";
import { undeployedChangesHintKey } from "@/features/services/lib/status";
import { fakeBexApi } from "@/test/fake-bex-api";

/**
 * w3-routine/280: the service read a page holds when a plan is saved is from
 * before the save, and the next one is a poll away. The save's own answer says
 * that its deploy applies the plan. Real cache, hooks and page; the fake API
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

/** The sentence the service header shows of the same cached service. */
function HeaderHint() {
  const { service } = useServer("srv-1", { poll: false });
  return service?.undeployedChanges ? (
    <p data-testid="header-hint">{undeployedChangesHintKey(service)}</p>
  ) : null;
}

function renderCompute(before: Record<string, unknown>) {
  const { client, names } = fakeBexApi({
    Server: {
      server: {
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
      },
    },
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
        <HeaderHint />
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
  return names;
}

describe("Compute page from a plan save's answer on (w3-routine/280)", () => {
  it.each([
    ["with a saved change already waiting", waiting],
    [
      "on a service suspended for its Free instance hours",
      {
        suspended: "suspended",
        suspenders: ["billing"],
        billingSuspension: "free_tier_usage_exceeded",
        phase: "Hibernated",
      },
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
    const names = renderCompute(before);
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    fireEvent.click(await screen.findByRole("radio", { name: /Starter/ }));
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    fireEvent.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Update compute",
      }),
    );

    expect(
      await screen.findByTestId("compute-plan-pending-deploy"),
    ).toHaveTextContent(
      "Currently running Free. Starter takes effect when the current deploy finishes.",
    );
    expect(document.body).not.toHaveTextContent(
      /next deploy|Deploy the saved compute plan/,
    );
    expect(screen.getByTestId("header-hint")).toHaveTextContent(
      "services.undeployedChangesApplyingHint",
    );
    expect(names().filter((name) => name === "Server")).toHaveLength(1);
  });
});
