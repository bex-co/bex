import { beforeAll, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
  type RouteComponent,
} from "@tanstack/react-router";
import {
  heldLink,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";
import {
  WorkspaceContext,
  type WorkspaceContextValue,
} from "@/features/workspaces/context/context";
import type { WorkspaceView } from "@/features/workspaces/types";
import { SandboxGroupsDocument } from "@/graphql/definitions";
import { Route as SandboxGroupRoute } from "../sandbox-groups_.$sandboxGroupId";

// w1/245: at 390 px the frame's 192 px name bar and 224 px id bar took two
// lines, while a short-named group's ready header takes one, so the page
// moved up 32 px when the group landed. The frame now lays out the ready
// header's two items in their own boxes, the id from the URL and the name and
// Default from the list's cache, so it wraps where the ready header does.
// jsdom has no layout: the header's line count follows from its boxes and the
// words laid out in them, which these tests compare. The route's own loader,
// frame and component run, with every read held until the test releases it.

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

const WORKSPACE = "tea-aaaaaaaaaaaaaaaaaaaa";
const ID = "sbg-a0000000000000000001";

function group(name: string, isDefault: boolean) {
  return {
    __typename: "SandboxGroup" as const,
    id: ID,
    name,
    region: "oregon",
    dataCenter: {
      __typename: "DataCenter" as const,
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    isDefault,
    environmentId: null,
    concurrencyLimit: 20,
    ownerId: WORKSPACE,
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-01T10:00:00Z",
  };
}

const workspace = {
  id: WORKSPACE,
  name: "workspace",
  slug: "workspace",
  plan: "hobby",
  role: "admin",
} as WorkspaceView;

const workspaces: WorkspaceContextValue = {
  workspaces: [workspace],
  currentWorkspaceId: WORKSPACE,
  currentWorkspace: workspace,
  setCurrentWorkspaceId: () => {},
  loading: false,
  error: undefined,
  refetch: () => Promise.resolve(),
};

// Wait for Vite to load the route UI before measuring a held data read.
beforeAll(async () => {
  await SandboxGroupRoute.options.pendingComponent?.preload?.();
});

/** A click from the Sandbox Groups list to the group's `page`, with its reads
 *  held; `fromList` puts the list's read in the cache, as the list leaves it. */
async function openHeld(
  served: ReturnType<typeof group>,
  { fromList, page = "" }: { fromList: boolean; page?: string },
) {
  const held = heldLink();
  const client = scriptedClient(
    { SandboxGroup: () => ({ sandboxGroup: served }) },
    [held.link],
  );
  if (fromList) {
    client.client.writeQuery({
      query: SandboxGroupsDocument,
      variables: { ownerId: WORKSPACE },
      data: { sandboxGroups: [served] },
    });
  }

  const rootRoute = createRootRoute();
  const listRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/sandbox-groups",
    component: () => <div>list</div>,
  }) as unknown as AnyRoute;
  const layoutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/sandbox-groups/$sandboxGroupId",
    component: SandboxGroupRoute.options.component as RouteComponent,
    pendingComponent: SandboxGroupRoute.options
      .pendingComponent as RouteComponent,
    pendingMs: 0,
    loader: SandboxGroupRoute.options.loader as never,
  }) as unknown as AnyRoute;
  const pages = ["/", "/snapshots", "/images", "/settings"].map(
    (path) =>
      createRoute({
        getParentRoute: () => layoutRoute,
        path,
        component: () => <div>page</div>,
      }) as unknown as AnyRoute,
  );
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      listRoute,
      layoutRoute.addChildren(pages),
    ]),
    history: createMemoryHistory({ initialEntries: ["/sandbox-groups"] }),
    context: {
      client: client.client as never,
      session: {} as never,
      workspaceId: WORKSPACE,
    },
    defaultPendingMinMs: 0,
  });
  render(
    <client.wrapper>
      <WorkspaceContext.Provider value={workspaces}>
        <RouterProvider router={router} />
      </WorkspaceContext.Provider>
    </client.wrapper>,
  );
  await screen.findByText("list");
  // A click on the group's row.
  void router.navigate({ to: `/sandbox-groups/${ID}${page}` as never });
  return held;
}

async function frameHeader() {
  return waitFor(() => {
    const header = document.querySelector(
      '[data-skeleton-region="resource-header"]',
    );
    expect(header).not.toBeNull();
    return header!;
  });
}

async function readyHeader() {
  const heading = await screen.findByRole("heading", { level: 1 });
  return heading.closest(".border-b")!;
}

/** A box's classes, without the ones that only hide or tint it. */
function classes(element: Element | null | undefined) {
  return (element?.className ?? "")
    .split(" ")
    .filter(
      (name) =>
        name &&
        !["invisible", "relative", "text-muted-foreground"].includes(name),
    )
    .join(" ");
}

/**
 * What decides how many lines the header takes: its row, its two items' boxes
 * and the words laid out in them (the name, Default, the id) and the copy
 * button's size. A frame's reserved box counts as its ready element's box.
 */
function headerGeometry(header: Element) {
  const [title, id] = [...header.children];
  const [name, ...badges] = [...title.children];
  const [idText, copy] = [...id.children];
  const badge = (element: Element) =>
    element.matches("[data-slot=badge]")
      ? element
      : element.querySelector("[data-slot=badge]");
  return {
    row: classes(header),
    items: header.children.length,
    title: classes(title),
    name: { classes: classes(name), words: name.textContent },
    badges: badges.map((element) => ({
      classes: classes(badge(element)),
      words: element.textContent,
    })),
    id: {
      classes: classes(id),
      text: classes(idText),
      words: idText.textContent,
    },
    copy: copy.className.split(" ").find((name) => /^size-\d+$/.test(name)),
  };
}

const LONG_NAME =
  "nightly-regression-evaluation-agents-for-the-payments-platform";

describe("a sandbox group's header frame (w1/245)", () => {
  it.each([
    ["a short name", "nightly", false, ""],
    ["a long name that wraps", LONG_NAME, false, ""],
    ["the Default group", "default", true, ""],
    ["Snapshots", "nightly", false, "/snapshots"],
    ["Images", "nightly", false, "/images"],
    ["Settings", "nightly", false, "/settings"],
  ])(
    "lays out the ready header's boxes for %s opened from the list",
    async (_case, name, isDefault, page) => {
      const held = await openHeld(group(name, isDefault), {
        fromList: true,
        page,
      });
      const frame = headerGeometry(await frameHeader());

      held.release();
      const ready = headerGeometry(await readyHeader());

      expect(frame).toEqual(ready);
      expect(ready.name.words).toBe(name);
      expect(ready.badges.map((b) => b.words)).toEqual(
        isDefault ? ["Default"] : [],
      );
      expect(ready.id.words).toBe(ID);
      expect(ready.copy).toBe("size-8");
    },
  );

  // A group the cache has not seen: the name is unknown, so the frame
  // reserves the one line a short name takes. 390 px less px-4's 32 px is
  // 358 px; a Render id is `sbg-` and 20 characters, 0.6em each in 12 px
  // monospace, beside the name bar, the row's and the id's gaps and the copy
  // button.
  it("leaves a Render-length id room beside the name bar at 390 px when the cache has not seen the group", async () => {
    await openHeld(group("nightly", false), { fromList: false });
    const header = await frameHeader();
    const frame = headerGeometry(header);
    const [title, id] = [...header.children];
    const px = (element: Element, prefix: string) => {
      const step = element.className.match(
        new RegExp(`(?:^| )${prefix}-(\\d+(?:\\.\\d+)?)(?: |$)`),
      )?.[1];
      expect(step, `${prefix}-* on ${element.className}`).toBeDefined();
      return Number(step) * 4;
    };

    expect(frame.items).toBe(2);
    expect(frame.id.words).toBe(ID);
    expect(title.children).toHaveLength(1);
    const room =
      358 -
      px(title.firstElementChild!, "w") -
      px(header, "gap-x") -
      px(id, "gap") -
      px(id.lastElementChild!, "size");
    expect(room).toBeGreaterThanOrEqual(ID.length * 0.6 * 12);
  });
});
