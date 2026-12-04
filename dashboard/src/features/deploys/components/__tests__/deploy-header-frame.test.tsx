import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { DeployDetailSkeleton } from "@/common/components/route-skeletons";
import { DeploysDocument } from "@/graphql/definitions";
import { DeployHeader } from "../deploy-header";
import { DeployHeaderFrame } from "../deploy-page-skeletons";
import type { DeployView } from "../../hooks/use-deploy";

// w1/172: the deploy page and its Confirm Rollback page title a deploy by its
// commit's subject, over as many lines as it takes. The frame reserved one
// line, so on production a 150-character subject pushed the page down 78 px
// at 390 px when it landed. The frame now lays out the cached deploy's own
// title, at the ready title's type, beside the controls the ready header
// draws, and keeps one line where the cache has no title.

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));

const cachedService = { type: "web_service" as string | null };
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: { id, type: cachedService.type },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

const SUBJECT =
  "feat(dashboard): a commit subject long enough to wrap onto several lines of the deploy page's title on a phone, and onto two at 1440 px";

function deployView(over: Partial<DeployView> = {}): DeployView {
  return {
    id: "dep-1",
    status: "deactivated",
    trigger: "api",
    image: "",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: true,
    commitId: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678",
    commitMessage: `${SUBJECT}\n\nThe body never titles the page.`,
    commitCreatedAt: null,
    createdAt: "2026-07-14T00:00:00Z",
    updatedAt: "2026-07-14T00:01:00Z",
    startedAt: "2026-07-14T00:00:01Z",
    finishedAt: "2026-07-14T00:01:00Z",
    preDeployStatus: "",
    initialDeployHookStatus: "",
    initialDeployHookFinishedAt: null,
    failureReason: "",
    cancelReason: "",
    stallReason: "",
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    ...over,
  };
}

/** An Apollo cache holding the deploys as the Deploys list wrote them. */
function apollo(deploys: DeployView[]) {
  const cache = new InMemoryCache(apolloCacheConfig);
  cache.writeQuery({
    query: DeploysDocument,
    variables: { serviceId: "srv-1", limit: 20 },
    data: {
      deploys: deploys.map((deploy) => ({ __typename: "Deploy", ...deploy })),
    } as never,
  });
  const client = new ApolloClient({ cache, link: ApolloLink.empty() });
  return ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
}

function renderFrame(
  deploys: DeployView[],
  props: { deployId?: string; serviceType?: string; rollback?: boolean } = {},
) {
  return render(
    <DeployHeaderFrame
      deployId={props.deployId ?? "dep-1"}
      serviceType={props.serviceType ?? "web_service"}
      rollback={props.rollback}
    />,
    { wrapper: apollo(deploys) },
  ).container;
}

const titleOf = (frame: Element) =>
  frame.querySelector('[data-skeleton-item="deploy-title"]');

describe("DeployHeaderFrame (w1/172)", () => {
  it("lays the cached title out in the ready title's type, under its bar", () => {
    const deploy = deployView();
    const frame = renderFrame([deploy]);
    render(<DeployHeader deploy={deploy} />);
    const ready = screen.getByRole("heading", { level: 2 });

    const title = titleOf(frame)!;
    expect(title).not.toBeNull();
    expect(title.querySelector(":scope > .invisible")?.textContent).toBe(
      ready.textContent,
    );
    expect(ready.textContent).toBe(SUBJECT);
    for (const name of ready.classList) expect(title).toHaveClass(name);
    expect(title).toHaveClass("relative");
    expect(
      title.querySelector(':scope > [data-slot="skeleton"]'),
    ).not.toBeNull();
    // Its id row stays under it, as the ready one does.
    expect(title.nextElementSibling).toHaveClass("h-8");
  });

  // The ready header has no id row under an image-backed deploy's title. The
  // frame keeps its room: a tall Image fact (w1/187) settles into it rather
  // than pushing the log down.
  it("titles an image-backed deploy by its id in monospace, keeping the id row's room", () => {
    const deploy = deployView({ commitId: "", commitMessage: "" });
    const frame = renderFrame([deploy]);
    render(<DeployHeader deploy={deploy} />);
    const ready = screen.getByRole("heading", { level: 2 });

    const title = titleOf(frame)!;
    expect(title.querySelector(":scope > .invisible")?.textContent).toBe(
      "dep-1",
    );
    expect(ready).toHaveClass("font-mono");
    for (const name of ready.classList) expect(title).toHaveClass(name);
    expect(ready.nextElementSibling).toBeNull();
    expect(title.nextElementSibling).toHaveClass("h-8");
  });

  it("reserves one line where the cache holds no title", () => {
    const frame = renderFrame([deployView()], { deployId: "dep-cold" });
    expect(titleOf(frame)).toBeNull();
    const line = frame.querySelector(".h-7");
    expect(line?.querySelector('[data-slot="skeleton"]')).not.toBeNull();
    expect(line?.nextElementSibling).toHaveClass("h-8");
    expect(frame.querySelector('[data-skeleton-item="actions"]')).toBeNull();
  });

  // The ready header draws DeployActions beside the title, which narrows the
  // line it wraps in: the frame reserves the same control.
  it.each([
    ["a previous deploy", {}, "web_service", false, ["Rollback"]],
    [
      "an open deploy",
      { status: "build_in_progress" },
      "web_service",
      false,
      ["Cancel"],
    ],
    ["the live deploy", { status: "live" }, "web_service", false, []],
    ["a cron job's deploy", {}, "cron_job", false, []],
    [
      "a deploy whose build is gone",
      { buildAvailable: false },
      "web_service",
      false,
      [],
    ],
    ["the Confirm Rollback page's deploy", {}, "web_service", true, []],
  ] as const)(
    "beside %s reserves its controls",
    (_, over, serviceType, rollback, labels) => {
      const frame = renderFrame([deployView(over)], { serviceType, rollback });
      const boxes = [
        ...frame.querySelectorAll(
          '[data-skeleton-item="actions"] [data-touch-spacer] > .invisible',
        ),
      ];
      expect(boxes.map((box) => box.textContent)).toEqual(labels);
      expect(titleOf(frame)).not.toBeNull();
    },
  );
});

describe("DeployDetailSkeleton (w1/172)", () => {
  it("lays the cached deploy's title and its Rollback out in the route's frame", async () => {
    cachedService.type = "web_service";
    const root = createRootRoute();
    const page = createRoute({
      getParentRoute: () => root,
      path: "/services/$serviceId/deploys/$deployId",
      component: DeployDetailSkeleton,
    });
    const router = createRouter({
      routeTree: root.addChildren([page]),
      history: createMemoryHistory({
        initialEntries: ["/services/srv-1/deploys/dep-1"],
      }),
      context: { client: {} as never, session: null },
    });
    const { container } = render(<RouterProvider router={router} />, {
      wrapper: apollo([deployView()]),
    });
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="deploy-detail"]'),
      ).not.toBeNull(),
    );
    const header = container.querySelector(
      '[data-skeleton-region="deploy-header"]',
    )!;
    expect(
      titleOf(header)?.querySelector(":scope > .invisible")?.textContent,
    ).toBe(SUBJECT);
    expect(
      header.querySelector('[data-skeleton-item="actions"]')?.textContent,
    ).toBe("Rollback");
  });
});
