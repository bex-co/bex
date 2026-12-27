import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type RouteComponent,
  type RouterHistory,
} from "@tanstack/react-router";
import type { Session } from "@ory/client-fetch";
import { useAccountId } from "@/common/hooks/use-account-id";
import { Route as GenerateRoute } from "@/routes/blueprint.generate";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";
import { BlueprintGenerateFrame } from "@/common/components/route-skeletons";
import { downloadTextFile } from "@/common/lib/download-file";
import { GenerateBlueprintDocument } from "@/graphql/definitions";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import i18n, { ensureLanguage } from "@/i18n/init";
import type {
  BlueprintExport,
  BlueprintExportResource,
} from "@/features/blueprints/lib/blueprint-export";

// w3/m681: Render's Create Blueprint page (`ExportBlueprint-*.js`), opened by
// Generate Blueprint with the resources in the navigation's state.

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext("tea-test");
});
vi.mock("@/common/lib/download-file", () => ({ downloadTextFile: vi.fn() }));

const query = vi.hoisted(() => ({
  result: {} as { data?: unknown; error?: Error },
  calls: [] as { document: unknown; options: Record<string, unknown> }[],
}));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useQuery: (document: unknown, options: Record<string, unknown>) => {
    query.calls.push({ document, options });
    return { loading: !query.result.data, ...query.result };
  },
}));

const MANIFEST = "services:\n  - type: web\n    name: web\n";

const web: BlueprintExportResource = {
  kind: "service",
  id: "srv-web",
  name: "web",
};
const worker: BlueprintExportResource = {
  kind: "service",
  id: "srv-worker",
  name: "worker",
};
const pg: BlueprintExportResource = {
  kind: "database",
  id: "dpg-1",
  name: "orders-db",
};
const kv: BlueprintExportResource = {
  kind: "keyvalue",
  id: "red-1",
  name: "cache",
};
const group: BlueprintExportResource = {
  kind: "envgroup",
  id: "evg-1",
  name: "shared",
};

function handed(
  resources: BlueprintExportResource[],
  extra: Partial<BlueprintExport> = {},
): BlueprintExport {
  return { resources, source: "action bar", ...extra };
}

/** The dashboard's routes the page meets, over `history`, with `account`
 *  signed in. `/other` finishes loading when `otherLoad` does. */
function pageRouter(
  history: RouterHistory,
  otherLoad: Promise<void> = Promise.resolve(),
  account: string | null = "usr-test",
) {
  vi.mocked(useAccountId).mockReturnValue(account);
  const session = account && ({ identity: { id: account } } as Session);
  const root = createRootRoute();
  const home = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <p>home</p>,
  });
  const page = createRoute({
    getParentRoute: () => root,
    path: "/blueprint/generate",
    component: GenerateRoute.options.component as RouteComponent,
    loader: GenerateRoute.options.loader as never,
  });
  const create = createRoute({
    getParentRoute: () => root,
    path: "/blueprint/new",
    component: () => <p>create</p>,
  });
  const other = createRoute({
    getParentRoute: () => root,
    path: "/other",
    loader: () => otherLoad,
    component: () => <p>other</p>,
  });
  return createRouter({
    // The file Route's options are typed for the generated tree, not this one.
    routeTree: root.addChildren([home, page as never, create, other]),
    history,
    context: { client: {} as never, session: session || null },
  });
}

/** The page at `/blueprint/generate`, opened from `/` with `state`. */
async function open(state?: BlueprintExport, otherLoad?: Promise<void>) {
  const router = pageRouter(
    createMemoryHistory({ initialEntries: ["/"] }),
    otherLoad,
  );
  render(<RouterProvider router={router} />);
  await screen.findByText("home");
  await act(() =>
    router.navigate({
      to: "/blueprint/generate",
      ...(state
        ? { state: { blueprintExport: { ...state, account: "usr-test" } } }
        : {}),
    } as never),
  );
  return router;
}

const lastVariables = () => query.calls.at(-1)?.options.variables;

beforeEach(() => {
  query.result = {
    data: {
      generateBlueprint: { manifest: MANIFEST, filename: "render.yaml" },
    },
  };
  query.calls = [];
  vi.mocked(downloadTextFile).mockReset();
});

describe("the Create Blueprint page (w3/m681)", () => {
  it.each([
    [[web], "Includes 1 service: web"],
    [[web, pg], "Includes 2 services: web and orders-db"],
    [[web, pg, kv], "Includes 3 services: web, orders-db, and cache"],
  ])(
    "names %j in Render's sentence, each name in bold",
    async (resources, sentence) => {
      await open(handed(resources));
      const line = await screen.findByText(/^Includes/);
      expect(line).toHaveTextContent(sentence);
      expect(
        [...line.querySelectorAll(".font-semibold")].map((b) => b.textContent),
      ).toStrictEqual(resources.map((r) => r.name));
    },
  );

  it("asks generateBlueprint for each kind's ids, naming services first", async () => {
    await open(handed([group, pg, web, kv, worker]));
    expect(await screen.findByText(/^Includes 5 services/)).toHaveTextContent(
      "Includes 5 services: web, worker, orders-db, cache, and shared",
    );
    expect(query.calls.at(-1)?.document).toBe(GenerateBlueprintDocument);
    expect(lastVariables()).toStrictEqual({
      ownerId: "tea-test",
      serviceIds: ["srv-web", "srv-worker"],
      postgresIds: ["dpg-1"],
      keyValueIds: ["red-1"],
      envGroupIds: ["evg-1"],
    });
    expect(query.calls.at(-1)?.options.fetchPolicy).toBe("no-cache");
  });

  it("titles the page for the environment it came from, else for your services", async () => {
    const names = { projectName: "storefront", environmentName: "Production" };
    await open(handed([web], { source: "project environment menu", ...names }));
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Create a new Blueprint from storefront / Production",
      }),
    ).toBeVisible();

    await open(handed([web], { source: "table row menu", ...names }));
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Create a new Blueprint from your services",
      }),
    ).toBeVisible();
  });

  it("names the same in the document title, from the loader", () => {
    const head = GenerateRoute.options.head as (ctx: unknown) => {
      meta: { title?: string }[];
    };
    const title = (loaderData: unknown) =>
      head({ match: {}, loaderData }).meta[0]?.title;
    expect(
      title({
        handed: handed([web], {
          source: "project environment menu",
          projectName: "storefront",
          environmentName: "Production",
        }),
      }),
    ).toBe(
      "Create a new Blueprint from storefront / Production ・ bex Dashboard",
    );
    expect(title({ handed: null })).toBe(
      "Create a new Blueprint from your services ・ bex Dashboard",
    );
  });

  it("goes to / when nothing was handed over, as Render's does", async () => {
    const router = await open();
    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
    expect(await screen.findByText("home")).toBeVisible();
    expect(query.calls).toStrictEqual([]);
  });

  it("stays on screen while the page a link asked for loads, then gives way to it", async () => {
    let loaded = () => {};
    const router = await open(
      handed([web]),
      new Promise((resolve) => (loaded = resolve)),
    );
    await screen.findByText(/^Includes 1 service/);

    let left: Promise<void> | undefined;
    await act(async () => {
      left = router.navigate({ to: "/other" } as never);
    });
    expect(router.state.location.pathname).toBe("/other");
    expect(screen.getByText(/^Includes 1 service/)).toBeVisible();

    await act(async () => {
      loaded();
      await left;
    });
    expect(await screen.findByText("other")).toBeVisible();
    expect(router.state.location.pathname).toBe("/other");
  });

  it("shows the export again after a reload", async () => {
    const { history } = await open(handed([web]));
    await screen.findByText(/^Includes 1 service/);
    cleanup();

    const reloaded = pageRouter(history);
    render(<RouterProvider router={reloaded} />);
    expect(await screen.findByText(/^Includes 1 service/)).toBeVisible();
    expect(reloaded.state.location.pathname).toBe("/blueprint/generate");
  });

  it("opens / for another account's Back, and the export again for its own", async () => {
    const { history } = await open(
      handed([web], {
        source: "project environment menu",
        projectName: "storefront",
        environmentName: "Production",
      }),
    );
    await screen.findByText(/^Includes 1 service/);
    const entry = history.location.state;
    cleanup();
    query.calls = [];

    const others = pageRouter(history, undefined, "usr-other");
    render(<RouterProvider router={others} />);
    expect(await screen.findByText("home")).toBeVisible();
    expect(document.body).not.toHaveTextContent("storefront");
    expect(query.calls).toStrictEqual([]);
    cleanup();

    const own = pageRouter(createMemoryHistory({ initialEntries: ["/"] }));
    own.history.push("/blueprint/generate", entry);
    render(<RouterProvider router={own} />);
    expect(await screen.findByText(/^Includes 1 service/)).toBeVisible();
  });

  it("keeps its place, showing nothing, until it is known who is signed in", async () => {
    const { history } = await open(handed([web]));
    await screen.findByText(/^Includes 1 service/);
    cleanup();

    const router = pageRouter(history, undefined, null);
    render(<RouterProvider router={router} />);
    await waitFor(() =>
      expect(
        document.querySelector('[data-route-skeleton="blueprint-generate"]'),
      ).not.toBeNull(),
    );
    expect(document.body).not.toHaveTextContent(/Includes/);
    expect(router.state.location.pathname).toBe("/blueprint/generate");
  });

  it("downloads render.yaml and copies it, reading Copied! for two seconds", async () => {
    const user = userEvent.setup();
    await open(handed([web]));
    await screen.findByText(/name: web/);
    const numbered = document.querySelector<HTMLElement>(
      '[data-snippet-numbered="true"]',
    );
    expect(numbered).not.toBeNull();
    expect(
      [...numbered!.querySelectorAll("code")].map((c) => c.textContent),
    ).toStrictEqual(["services:", "  - type: web", "    name: web"]);

    const downloadBtn = screen.getByRole("button", {
      name: "Download render.yaml",
    });
    await user.click(downloadBtn);
    expect(downloadTextFile).toHaveBeenCalledWith(
      "render.yaml",
      MANIFEST,
      "application/yaml",
    );

    const actionBar = downloadBtn.parentElement!;
    await user.click(within(actionBar).getByRole("button", { name: "Copy" }));
    expect(await navigator.clipboard.readText()).toBe(MANIFEST);
    expect(
      within(actionBar).getByRole("button", { name: "Copied!" }),
    ).toBeVisible();
    await waitFor(
      () =>
        expect(
          within(actionBar).getByRole("button", { name: "Copy" }),
        ).toBeVisible(),
      { timeout: 3000 },
    );
  });

  it("shows Render's loading box until the file arrives, with every action disabled", async () => {
    query.result = {};
    await open(handed([web]));
    expect(await screen.findByText("Generating render.yaml...")).toBeVisible();
    expect(screen.queryByText(/^Includes/)).toBeNull();
    const downloadBtn = screen.getByRole("button", {
      name: "Download render.yaml",
    });
    expect(downloadBtn).toBeDisabled();
    expect(
      within(downloadBtn.parentElement!).getByRole("button", { name: "Copy" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Connect a new Blueprint" }),
    ).toBeDisabled();
  });

  it("shows the server's refusal in place of the file", async () => {
    query.result = {
      error: new Error("Forbidden: generate needs can_view_sensitive"),
    };
    await open(handed([web]));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't generate the Blueprint",
    );
    expect(
      screen.getByRole("button", { name: "Download render.yaml" }),
    ).toBeDisabled();
  });

  it("walks Render's three steps and opens the create page in a new tab", async () => {
    await open(handed([web]));
    await screen.findByText(/^Includes/);
    const steps = within(document.querySelector<HTMLElement>("main ol")!)
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent);
    expect(steps).toStrictEqual([
      "Download generated render.yaml",
      "Add render.yaml to Git",
      "Connect your new Blueprint",
    ]);
    expect(screen.getByText(/^git add render.yaml/).textContent).toBe(
      'git add render.yaml\ngit commit -m "Add render.yaml"\ngit push',
    );
    const connect = screen.getByRole("link", {
      name: "Connect a new Blueprint",
    });
    expect(connect).toHaveAttribute("href", "/blueprint/new");
    expect(connect).toHaveAttribute("target", "_blank");
    expect(
      screen.getByRole("link", { name: "Learn about Blueprints" }),
    ).toHaveAttribute("href", "https://bex.co/docs/platform/blueprints");
    // Render's second aside link, Preview Environments, is a non-goal.
    expect(screen.queryByText(/Preview Environments/)).toBeNull();
  });

  it("draws its pending frame with the page's regions and steps", async () => {
    const { container, unmount } = render(
      <BlueprintGenerateFrame title="Create a new Blueprint from your services" />,
    );
    const frame = container.querySelector(
      '[data-route-skeleton="blueprint-generate"]',
    );
    expect(frame).not.toBeNull();
    const regions = [
      ...frame!.querySelectorAll<HTMLElement>("[data-skeleton-region]"),
    ].map((el) => el.dataset.skeletonRegion);
    for (const region of ROUTE_SKELETON_MANIFEST["/blueprint/generate"]
      .regions) {
      expect(regions).toContain(region);
    }
    const pendingSteps = [...frame!.querySelectorAll("ol > li h2")].map(
      (h) => h.textContent,
    );
    expect(frame!.querySelector("ol")?.textContent).toContain(
      "Generating render.yaml...",
    );
    unmount();

    query.result = {};
    await open(handed([web]));
    await screen.findByText("Generating render.yaml...");
    const readySteps = [...document.querySelectorAll("main ol > li h2")].map(
      (h) => h.textContent,
    );
    expect(readySteps).toStrictEqual(pendingSteps);
  });

  // w3/145: Render's CodeSnippet line numbers, expand modal (up to 60vh), and
  // 2s Copied! / Failed to copy tooltip with no toast.
  it("numbers the YAML snippet and opens it full height in a dialog; the commit snippet does neither", async () => {
    const user = userEvent.setup();
    await open(handed([web]));
    await screen.findByText(/name: web/);

    const items = [...document.querySelectorAll<HTMLElement>("main ol > li")];
    const step1 = items[0]!;
    const step2 = items[1]!;

    // Step 1 YAML snippet has 1-based line numbers (no trailing blank line 4) and an expand button.
    const lineNums = [
      ...step1.querySelectorAll<HTMLElement>("[data-line-number]"),
    ].map((el) => el.textContent);
    expect(lineNums).toStrictEqual(["1", "2", "3"]);
    const expandBtn = within(step1).getByRole("button", {
      name: "Expand code snippet",
    });

    // Step 2 commit snippet has neither line numbers nor an expand button.
    expect(step2.querySelectorAll("[data-line-number]")).toHaveLength(0);
    expect(
      within(step2).queryByRole("button", { name: "Expand code snippet" }),
    ).toBeNull();

    // Expanding opens the YAML at up to 60vh in a dialog with line numbers and Copy, no second Expand.
    await user.click(expandBtn);
    const dialog = await screen.findByRole("dialog", { name: "render.yaml" });
    const expandedBody = dialog.querySelector<HTMLElement>(
      '[data-snippet-expanded="true"]',
    );
    expect(expandedBody).not.toBeNull();
    expect(
      [...dialog.querySelectorAll<HTMLElement>("[data-line-number]")].map(
        (el) => el.textContent,
      ),
    ).toStrictEqual(["1", "2", "3"]);
    expect(
      within(dialog).queryByRole("button", { name: "Expand code snippet" }),
    ).toBeNull();

    // Copying inside the expanded dialog writes the full manifest and shows the Copied! tooltip.
    await user.click(within(dialog).getByRole("button", { name: "Copy" }));
    expect(await navigator.clipboard.readText()).toBe(MANIFEST);
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Copied!");

    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("shows Copied! beside each snippet's Copy button for 2 seconds without toasting", async () => {
    const toastSuccess = vi.spyOn(toast, "success");
    const toastError = vi.spyOn(toast, "error");
    const user = userEvent.setup();
    await open(handed([web]));
    await screen.findByText(/name: web/);

    const yamlSnippet = document.querySelector<HTMLElement>(
      '[data-snippet-numbered="true"]',
    )!;
    await user.click(within(yamlSnippet).getByRole("button", { name: "Copy" }));
    expect(await navigator.clipboard.readText()).toBe(MANIFEST);
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Copied!");
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();

    await waitFor(() => expect(screen.queryByRole("tooltip")).toBeNull(), {
      timeout: 3000,
    });

    const step2 = document.querySelectorAll<HTMLElement>("main ol > li")[1]!;
    await user.click(within(step2).getByRole("button", { name: "Copy" }));
    expect(await navigator.clipboard.readText()).toBe(
      'git add render.yaml\ngit commit -m "Add render.yaml"\ngit push',
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Copied!");
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();

    await waitFor(() => expect(screen.queryByRole("tooltip")).toBeNull(), {
      timeout: 3000,
    });
    toastSuccess.mockRestore();
    toastError.mockRestore();
  });

  it("shows Failed to copy tooltip for 2 seconds without toasting when clipboard write rejects", async () => {
    const toastError = vi.spyOn(toast, "error");
    const writeSpy = vi
      .spyOn(navigator.clipboard, "writeText")
      .mockRejectedValueOnce(new Error("denied"));
    const user = userEvent.setup();
    await open(handed([web]));
    await screen.findByText(/name: web/);

    const yamlSnippet = document.querySelector<HTMLElement>(
      '[data-snippet-numbered="true"]',
    )!;
    await user.click(within(yamlSnippet).getByRole("button", { name: "Copy" }));
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Failed to copy",
    );
    expect(toastError).not.toHaveBeenCalled();

    await waitFor(() => expect(screen.queryByRole("tooltip")).toBeNull(), {
      timeout: 3000,
    });
    writeSpy.mockRestore();
    toastError.mockRestore();
  });

  // Loads all eight locale bundles before it renders: about 3 s alone, and
  // past the 10 s default on a machine busy with other suites.
  it("translates snippet Copy, Copied!, Failed to copy and Expand in all eight locales", async () => {
    const previous = i18n.language;
    try {
      for (const lang of SUPPORTED_LANGUAGES) {
        await ensureLanguage(lang);
        await act(() => i18n.changeLanguage(lang));
        for (const key of [
          "blueprints.generateCopy",
          "blueprints.generateCopiedLabel",
          "blueprints.snippetCopyFailed",
          "blueprints.snippetExpand",
        ]) {
          const value = i18n.t(key);
          expect(value, `${lang}:${key}`).not.toBe(key);
          expect(value.trim().length, `${lang}:${key}`).toBeGreaterThan(0);
        }
      }

      // Render in zh and verify the tooltip uses the localized Copied! text.
      await ensureLanguage("zh");
      await act(() => i18n.changeLanguage("zh"));
      const user = userEvent.setup();
      await open(handed([web]));
      await screen.findByText(/name: web/);
      const yamlSnippet = document.querySelector<HTMLElement>(
        '[data-snippet-numbered="true"]',
      )!;
      expect(
        within(yamlSnippet).getByRole("button", { name: "展开代码片段" }),
      ).toBeVisible();
      await user.click(
        within(yamlSnippet).getByRole("button", { name: "复制" }),
      );
      expect(await screen.findByRole("tooltip")).toHaveTextContent("已复制！");
    } finally {
      await act(() => i18n.changeLanguage(previous));
    }
  }, 30_000);
});
