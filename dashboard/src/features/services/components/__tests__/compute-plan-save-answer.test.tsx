import { describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { toast } from "sonner";
import {
  Outlet,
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
 * answers the save with the fields it selects. The save opens its deploy, as on
 * Render (w7/m1098), under the same header; Back shows the Compute page again.
 */

vi.mock("@/features/services/components/scaling-recent-metrics", () => ({
  ScalingRecentMetrics: () => null,
}));
vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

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

function renderCompute(
  before: Record<string, unknown>,
  deployId: string | null = "dep-1",
  waits = false,
) {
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
        latestDeployId: deployId,
        latestDeployWaits: waits,
        suspended: "not_suspended",
        suspenders: [],
        billingSuspension: null,
        ...waiting,
        undeployedChangesApplying: true,
      },
    },
  });
  const root = createRootRoute({
    component: () => (
      <>
        <Header />
        <Outlet />
      </>
    ),
  });
  const compute = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/compute",
    component: () => <ServiceComputePage serviceId="srv-1" />,
  });
  const deploy = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/deploys/$deployId",
    component: () => <div>deploy {deploy.useParams().deployId}</div>,
  });
  const events = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/events",
  });
  const router = createRouter({
    routeTree: root.addChildren([compute, deploy, events]),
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
  return { client, names, router };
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
    const { names, router } = renderCompute(before);

    await savePlan();
    expect(await screen.findByText("deploy dep-1")).toBeInTheDocument();
    expect(names().filter((name) => name === "Server")).toHaveLength(1);
    act(() => router.history.back());
    expect(
      await screen.findByTestId("compute-plan-pending-deploy"),
    ).toHaveTextContent(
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

it("stays on Compute, its editor closed, after a plan save that started no deploy", async () => {
  const { router } = renderCompute({}, null);
  await savePlan();
  expect(
    await screen.findByTestId("compute-plan-pending-deploy"),
  ).toBeInTheDocument();
  expect(screen.queryByRole("radiogroup")).toBeNull();
  expect(router.state.location.pathname).toBe("/services/srv-1/compute");
});

it("stays on Compute and links Events when the plan's deploy waits for another (w7/m1098)", async () => {
  const info = vi.mocked(toast.info);
  vi.mocked(toast.success).mockClear();
  const { router } = renderCompute({}, "dep-2", true);
  await savePlan();
  await waitFor(() =>
    expect(info).toHaveBeenCalledWith(
      "Deploy will start after the current deploy completes.",
      {
        action: {
          label: "View service events.",
          onClick: expect.any(Function),
        },
      },
    ),
  );
  expect(toast.success).not.toHaveBeenCalled();
  expect(screen.queryByRole("radiogroup")).toBeNull();
  expect(router.state.location.pathname).toBe("/services/srv-1/compute");

  const { action } = info.mock.calls[0][1] as unknown as {
    action: { onClick: () => void };
  };
  act(() => action.onClick());
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/services/srv-1/events"),
  );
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
      await screen.findByText("deploy dep-1");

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
