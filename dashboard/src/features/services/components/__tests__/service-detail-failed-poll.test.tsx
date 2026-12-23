import { useEffect, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { fakeBexApi, type Answers } from "@/test/fake-bex-api";
import { ServiceDetailLayout } from "../service-detail-layout";

/**
 * A failed poll of a service leaves its open tab mounted (w39/m1): the layout
 * reads through the real `useServer` and its own poll timer, and the tab holds
 * a typed draft.
 */

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/features/workspaces/hooks/use-adopt-resource-workspace", () => ({
  useAdoptResourceWorkspace: () => false,
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ denied: () => false }),
}));
vi.mock("@/common/hooks/use-missing-resource-context", () => ({
  useMissingServiceContext: () => ({ name: null, projectId: null, type: null }),
}));
vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceType: () => null,
  useCachedServiceSource: () => null,
  useCachedServiceName: () => null,
  useCachedRunsInstances: () => null,
  useCachedServiceShellAccess: () => null,
  useCachedFreeSpinDown: () => false,
  useCachedFreeMetricsCard: () => false,
  useCachedUpgradeDialog: () => false,
  useCachedLatestDeploy: () => null,
}));
vi.mock("@/features/deploys/hooks/use-latest-deploy", () => ({
  useLatestDeploy: () => ({ deploy: null, loading: false, error: undefined }),
}));
// The header's Instances fact (w1/168) reads over Apollo: stub it too.
vi.mock(
  "@/features/deploys/hooks/use-deploy-scaling",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/deploys/hooks/use-deploy-scaling")
    >()),
    useLatestDeployScaling: () => null,
  }),
);
vi.mock("@/features/services/hooks/use-service-lifecycle", () => ({
  useServiceLifecycle: () => ({ pending: null }),
}));
vi.mock("@/features/services/components/service-detail-header", () => ({
  ServiceDetailHeader: () => <p>service shell</p>,
  ServiceDetailHeaderSkeleton: () => <p>service shell skeleton</p>,
}));

const NOTICE = "Couldn't refresh this page. Showing the last loaded details.";
const SERVER = {
  server: {
    __typename: "Service",
    id: "srv-1",
    name: "web",
    type: "web_service",
  },
};

const lifecycle: string[] = [];
function DraftTab() {
  const [draft, setDraft] = useState("");
  useEffect(() => {
    lifecycle.push("mount");
    return () => void lifecycle.push("unmount");
  }, []);
  return (
    <input
      aria-label="draft"
      value={draft}
      onChange={(event) => setDraft(event.target.value)}
    />
  );
}

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const nextPoll = () => tick(RESOURCE_POLL_INTERVAL_MS * 2);

beforeEach(() => {
  vi.useFakeTimers();
  lifecycle.length = 0;
});
afterEach(() => {
  vi.useRealTimers();
});

async function openDraft() {
  const answers: Record<string, Answers | "fail" | "refuse"> = {
    Server: SERVER,
  };
  const { client } = fakeBexApi(answers);
  const root = createRootRoute();
  const detail = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId",
    component: () => <ServiceDetailLayout serviceId="srv-1" />,
  });
  const tab = createRoute({
    getParentRoute: () => detail,
    path: "settings",
    component: DraftTab,
  });
  const router = createRouter({
    routeTree: root.addChildren([detail.addChildren([tab])]),
    history: createMemoryHistory({
      initialEntries: ["/services/srv-1/settings"],
    }),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await tick(100);
  fireEvent.change(screen.getByLabelText("draft"), {
    target: { value: "half a sentence" },
  });
  return answers;
}

describe("a failed poll under an open service tab (w39/m1)", () => {
  it("keeps the typed draft, says it could not refresh, and clears that on the next good poll", async () => {
    const answers = await openDraft();
    expect(screen.queryByText(NOTICE)).toBeNull();

    answers.Server = "fail";
    await nextPoll();
    expect(screen.getByRole("alert")).toHaveTextContent(NOTICE);
    expect(screen.getByLabelText("draft")).toHaveValue("half a sentence");

    answers.Server = SERVER;
    await nextPoll();
    expect(screen.queryByText(NOTICE)).toBeNull();
    expect(screen.getByLabelText("draft")).toHaveValue("half a sentence");
    expect(lifecycle).toEqual(["mount"]);
  });

  it("still replaces the page once the read is refused", async () => {
    const answers = await openDraft();
    answers.Server = "refuse";
    await nextPoll();
    expect(screen.queryByLabelText("draft")).toBeNull();
    expect(
      screen.getByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
  });
});
