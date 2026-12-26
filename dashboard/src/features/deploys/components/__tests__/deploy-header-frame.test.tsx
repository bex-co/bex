import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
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
import { useGoneBuilds } from "../../hooks/use-gone-builds";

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

const cachedService = {
  type: "web_service" as string | null,
  imagePath: null as string | null,
};
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: {
      id,
      type: cachedService.type,
      imagePath: cachedService.imagePath,
    },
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
    runtimeChanged: null,
    settingsAvailable: null,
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
    const ready = screen.getByRole("heading", { level: 1 });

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
    const ready = screen.getByRole("heading", { level: 1 });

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

// w1/179: a digest-pinned reference (a restart's, or one the service pins)
// wraps the Image fact to five lines on a phone, where the frame reserved one
// line, so the page grew by 57 px at 390 px when it replaced its frame. The
// frame now lays the cached reference and digest out in the ready value's
// boxes, invisibly.
const HEX = "7f0e1a2b3c4d5e6f".repeat(4);
const PINNED = `traefik/whoami@sha256:${HEX}`;
// w1/187: a tagged reference too wide to share its line with the digest chip
// at 390 px puts the chip and its 44 px touch target on a second line, which
// the one-line bar did not reserve either.
const TAGGED = "docker.io/traefik/whoami:latest";

/** The ready header's Image fact value, under its "Image" label. */
function readyImageValue() {
  const label = screen.getByText("Image", { selector: "dt" });
  return label.nextElementSibling as HTMLElement;
}

const imageOf = (frame: Element) =>
  frame.querySelector<HTMLElement>('[data-skeleton-item="deploy-image"]');

describe("DeployHeaderFrame's Image fact (w1/179)", () => {
  it.each([
    ["a digest-pinned reference", PINNED],
    ["a tagged reference whose digest chip wraps (w1/187)", TAGGED],
  ])("lays %s out in the ready value's boxes", (_, image) => {
    const deploy = deployView({
      commitId: "",
      commitMessage: "",
      image,
      imageSha: `sha256:${HEX}`,
    });
    const frame = renderFrame([deploy]);
    render(<DeployHeader deploy={deploy} />);
    const ready = readyImageValue();

    const value = imageOf(frame)!;
    expect(value).not.toBeNull();
    // The whole reference and the short digest, as the ready value reads.
    expect(value.textContent).toBe(`${image}sha256:${HEX.slice(0, 12)}`);
    expect(value.textContent).toBe(ready.textContent);
    // At the ready value's type and wrapping, breaking where it breaks.
    for (const name of ready.classList) expect(value).toHaveClass(name);
    const boxes = value.firstElementChild!;
    for (const name of ready.firstElementChild!.classList)
      expect(boxes).toHaveClass(name);
    expect(boxes).toHaveClass("invisible");
    expect(value.querySelectorAll("wbr")).toHaveLength(
      ready.querySelectorAll("wbr").length,
    );
    // The copy button's slot at its size, growing with the touch rule as
    // the button does; nothing in the frame can be clicked.
    const button = screen.getByRole("button", { name: "Copy image digest" });
    expect(button).toHaveClass("size-8");
    const spacer = value.querySelector('[data-skeleton-item="copy"]');
    expect(spacer).toHaveClass("size-8");
    expect(spacer).toHaveAttribute("data-touch-spacer");
    expect(value.querySelector("a, button")).toBeNull();
    // Under its bar.
    expect(
      value.querySelector(':scope > [data-slot="skeleton"]'),
    ).not.toBeNull();
    expect(frame.querySelector(".w-72")).toBeNull();
  });

  // The registry's mark sits in the reference's first line and narrows it.
  it("keeps the registry's mark at the reference's start", () => {
    const deploy = deployView({
      image: `ghcr.io/acme/team/web@sha256:${HEX}`,
      imageSha: "",
    });
    const frame = renderFrame([deploy]);
    render(<DeployHeader deploy={deploy} />);
    const ready = readyImageValue();

    const value = imageOf(frame)!;
    expect(value.textContent).toBe(ready.textContent);
    const mark = (root: Element) =>
      root.querySelector("svg")?.getAttribute("class");
    expect(mark(value)).toBe(mark(ready));
    expect(mark(value)).toContain("size-3.5");
    expect(value.querySelector('[data-skeleton-item="copy"]')).toBeNull();
  });

  it("keeps the one-line bar where the cached deploy shows no image", () => {
    const frame = renderFrame([deployView()]);
    expect(imageOf(frame)).toBeNull();
    expect(frame.querySelector(".w-72")).not.toBeNull();
  });

  it("keeps the one-line bar on a cold cache", () => {
    const frame = renderFrame([deployView({ image: PINNED })], {
      deployId: "dep-cold",
    });
    expect(imageOf(frame)).toBeNull();
    expect(frame.querySelector(".w-72")).not.toBeNull();
  });
});

// w1/237: the ready header holds the room of the Deployed and Source times
// (ReservedLocalDateTime), which takes more lines on a phone than the frame's
// one-line bars, so the frame lays the cached deploy's facts out in it too,
// rather than the page pushing the log down when it lands.
describe("DeployHeaderFrame's Deployed and Source facts (w1/237)", () => {
  const roomOf = (frame: Element, fact: string) =>
    frame.querySelector<HTMLElement>(`[data-skeleton-item="deploy-${fact}"]`);
  const readyValue = (label: string) =>
    screen.getByText(label, { selector: "dt" }).nextElementSibling!;

  it("lays the cached times out in the ready facts' room, under a bar", () => {
    const deploy = deployView({ commitCreatedAt: "2026-07-13T23:58:00Z" });
    const frame = renderFrame([deploy]);
    render(<DeployHeader deploy={deploy} />);
    for (const [fact, label] of [
      ["deployed", "Deployed"],
      ["source", "Source"],
    ]) {
      const room = roomOf(frame, fact)!;
      expect(room).not.toBeNull();
      const ready = readyValue(label);
      for (const name of ready.classList) expect(room).toHaveClass(name);
      const laidOut = room.querySelector(":scope > .invisible")!;
      expect(laidOut.textContent).toBe(ready.textContent);
      expect(laidOut.innerHTML).toContain("grid break-keep tabular-nums");
      expect(
        room.querySelector(':scope > [data-slot="skeleton"]'),
      ).not.toBeNull();
    }
    // Nothing in the frame can be followed.
    expect(roomOf(frame, "source")!.querySelector("a")).toBeNull();
  });

  it("keeps the one-line bars on a cold cache", () => {
    const frame = renderFrame([deployView()], { deployId: "dep-cold" });
    expect(roomOf(frame, "deployed")).toBeNull();
    expect(roomOf(frame, "source")).toBeNull();
    expect(frame.querySelector(".w-40")).not.toBeNull();
    expect(frame.querySelector(".w-16")).not.toBeNull();
  });
});

// w1/238: a static site lists its deploys on its Events feed (it has no
// Deploys tab), whose events name a deploy but write no Deploy. On production
// a deploy opened from there drew the one-line bar and no Rollback, so a
// wrapping title pushed the page down 104 px at 390 px. The feed's build read
// (useGoneBuilds) caches each deploy as the frame reads it.
describe("DeployHeaderFrame for a deploy opened from the Events feed (w1/238)", () => {
  /** What the Events feed reads about its service's deploys, the server
   *  answering with every field a deploy has: the cache keeps only those the
   *  feed's read selects. */
  function FeedRead() {
    useGoneBuilds("srv-1");
    return null;
  }

  function renderFromFeed(deploy: DeployView, rollback = false) {
    const operations: string[] = [];
    const client = new ApolloClient({
      cache: new InMemoryCache(apolloCacheConfig),
      link: new ApolloLink(
        (operation) =>
          new Observable<ApolloLink.Result>((observer) => {
            operations.push(operation.operationName ?? "");
            observer.next({
              data: { deploys: [{ __typename: "Deploy", ...deploy }] },
            });
            observer.complete();
          }),
      ),
    });
    const { container } = render(
      <ApolloProvider client={client}>
        <FeedRead />
        <DeployHeaderFrame
          deployId={deploy.id}
          serviceType="static_site"
          rollback={rollback}
        />
      </ApolloProvider>,
    );
    return { frame: container, operations };
  }

  it("lays out the title and Rollback the feed's read cached", async () => {
    const deploy = deployView();
    const { frame, operations } = renderFromFeed(deploy);
    render(<DeployHeader deploy={deploy} />);
    const ready = screen.getByRole("heading", { level: 1 });

    await waitFor(() => expect(titleOf(frame)).not.toBeNull());
    expect(operations).toEqual(["DeployBuildAvailability"]);
    expect(
      titleOf(frame)!.querySelector(":scope > .invisible")?.textContent,
    ).toBe(ready.textContent);
    for (const name of ready.classList)
      expect(titleOf(frame)).toHaveClass(name);
    expect(
      frame.querySelector('[data-skeleton-item="actions"]')?.textContent,
    ).toBe("Rollback");
    // And the Deployed and Source facts' room (w1/237).
    expect(
      frame.querySelector('[data-skeleton-item="deploy-deployed"]'),
    ).not.toBeNull();
    expect(
      frame.querySelector('[data-skeleton-item="deploy-source"]'),
    ).not.toBeNull();
  });

  it("lays out the title on the Confirm Rollback page, with no controls", async () => {
    const { frame } = renderFromFeed(deployView(), true);
    await waitFor(() => expect(titleOf(frame)).not.toBeNull());
    expect(
      titleOf(frame)!.querySelector(":scope > .invisible")?.textContent,
    ).toBe(SUBJECT);
    expect(frame.querySelector('[data-skeleton-item="actions"]')).toBeNull();
  });
});

describe("DeployDetailSkeleton (w1/172)", () => {
  beforeEach(() => {
    cachedService.type = "web_service";
    cachedService.imagePath = null;
  });

  it("lays the cached deploy's title and its Rollback out in the route's frame", async () => {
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

  // w4/826: a static site's deploy shows Build logs alone and a prebuilt
  // image's Application logs alone, with no type menu, as Render's does; the
  // frame holds no slot for one either.
  it.each([
    ["a repo-backed web service", "web_service", null, ["type", "search"]],
    ["a static site", "static_site", null, ["search"]],
    ["a prebuilt image's web service", "web_service", "nginx:1.27", ["search"]],
  ])(
    "holds a type menu slot only where the deploy has two log types: %s",
    async (_, type, imagePath, controls) => {
      cachedService.type = type;
      cachedService.imagePath = imagePath;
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
      const logs = await waitFor(() => {
        const region = container.querySelector(
          '[data-skeleton-region="deploy-logs"]',
        );
        expect(region).not.toBeNull();
        return region!;
      });
      // The toolbar's own controls ahead of the options and maximize pair.
      const toolbar = logs.firstElementChild!;
      expect(
        toolbar.querySelectorAll(":scope > [data-slot=skeleton]"),
      ).toHaveLength(controls.length);
    },
  );
});
