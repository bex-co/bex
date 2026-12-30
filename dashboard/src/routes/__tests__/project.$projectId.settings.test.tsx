import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { ProjectSettingsPage } from "@/features/projects/pages/project-settings-page";
import { Route as SettingsRoute } from "../project.$projectId.settings";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { ProjectSettingsPageSkeleton } from "@/common/components/route-skeletons";
import { press } from "@/test/press";
import i18n from "@/i18n/init";

const projectsState: {
  projects: ProjectView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
} = {
  projects: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => undefined),
};
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => projectsState,
}));

const rename = vi.fn();
const renameState = { busy: false };
vi.mock("@/features/projects/hooks/use-rename-project", () => ({
  useRenameProject: () => ({ rename, ...renameState }),
}));

const remove = vi.fn();
vi.mock("@/features/projects/hooks/use-delete-project", () => ({
  useDeleteProject: () => ({ remove, deleting: null }),
}));

interface CatalogResource {
  id: string;
  name: string;
  blueprintId?: string;
}
const catalogState: {
  services: CatalogResource[];
  databases: CatalogResource[];
  keyValues: CatalogResource[];
} = { services: [], databases: [], keyValues: [] };
const listServices = vi.fn(() => ({ services: catalogState.services }));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => listServices(),
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => ({ databases: catalogState.databases }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => ({ keyValues: catalogState.keyValues }),
}));

vi.mock("@/features/blueprints/hooks/use-blueprint", () => ({
  useBlueprint: (id: string) => ({ blueprint: { name: id }, loading: false }),
}));

function renderSettingsPage(projectId = "prj-1", search = "") {
  const rootRoute = createRootRoute();
  const projectRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/project/$projectId",
    loader: ({ params }) => {
      const project = projectsState.projects.find(
        (candidate) => candidate.id === params.projectId,
      );
      return project
        ? ({ state: "ready", resource: project } as const)
        : ({ state: "not-found" } as const);
    },
  });
  const settingsRoute = createRoute({
    getParentRoute: () => projectRoute,
    path: "settings",
    validateSearch: SettingsRoute.options.validateSearch,
    component: ProjectSettingsPage,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      projectRoute.addChildren([settingsRoute]),
    ]),
    history: createMemoryHistory({
      initialEntries: [`/project/${projectId}/settings${search}`],
    }),
    context: { client: {} as never, session: null },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  projectsState.projects = [];
  projectsState.loading = false;
  projectsState.error = undefined;
  rename.mockReset();
  renameState.busy = false;
  remove.mockReset();
  catalogState.services = [];
  listServices.mockClear();
  catalogState.databases = [];
  catalogState.keyValues = [];
});

const storefront: ProjectView = {
  id: "prj-1",
  name: "storefront",
  ownerId: "tea-1",
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
};

// The project page's name links here, as Render's does (w1/m682).
describe("ProjectSettingsPage ?edit=name", () => {
  it("opens the Name card editing, with the field focused, and clears the parameter", async () => {
    projectsState.projects = [storefront];
    const { router } = renderSettingsPage("prj-1", "?edit=name");

    const input = await screen.findByRole("textbox", { name: "Project Name" });
    expect(input).toHaveValue("storefront");
    expect(input).toHaveFocus();
    await waitFor(() => expect(router.state.location.searchStr).toBe(""));
    expect(router.state.location.pathname).toBe("/project/prj-1/settings");
  });

  it("stays in read mode without it", async () => {
    projectsState.projects = [storefront];
    renderSettingsPage();
    expect(await screen.findByDisplayValue("storefront")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  // w21/036, carried from the removed project-page rename dialog.
  it("refuses an over-long project name inline and never renames", async () => {
    projectsState.projects = [storefront];
    const user = userEvent.setup();
    renderSettingsPage("prj-1", "?edit=name");

    const input = await screen.findByRole("textbox", { name: "Project Name" });
    await user.clear(input);
    await user.click(input);
    await user.paste("a".repeat(101));

    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent("up to 100 characters");
    expect(input).toHaveAccessibleDescription(/up to 100 characters/);
    await user.type(input, "{Enter}");
    expect(rename).not.toHaveBeenCalled();
  });
});

// w3-routine/344: Enter sent the name again while it was being saved.
describe("ProjectSettingsPage: Enter in the name", () => {
  it.each([
    [false, 1],
    [true, 0],
  ])("while a save runs (%s) sends it %i times", async (busy, times) => {
    projectsState.projects = [storefront];
    rename.mockResolvedValue(true);
    renameState.busy = busy;
    const user = userEvent.setup();
    renderSettingsPage("prj-1", "?edit=name");
    const input = await screen.findByRole("textbox", { name: "Project Name" });
    await user.type(input, "-v2{Enter}");
    expect(rename).toHaveBeenCalledTimes(times);
  });
});

// Edit gives way to the field and its two buttons, and they to Edit.
describe("ProjectSettingsPage: where the keyboard goes (w3-routine/331)", () => {
  const button = (name: string) => screen.getByRole("button", { name });

  async function open() {
    projectsState.projects = [storefront];
    const user = userEvent.setup();
    renderSettingsPage();
    await press(user, await screen.findByRole("button", { name: "Edit" }));
    const field = screen.getByRole("textbox", { name: "Project Name" });
    expect(field).toHaveFocus();
    return { user, field };
  }

  it("Cancel and Escape put it back on Edit", async () => {
    const { user } = await open();
    await press(user, button("Cancel"));
    expect(button("Edit")).toHaveFocus();
    await user.keyboard("{Enter}{Escape}");
    expect(button("Edit")).toHaveFocus();
  });

  it("a finished save puts it back on Edit", async () => {
    rename.mockResolvedValue(true);
    const { user } = await open();
    await user.keyboard("-v2");
    await press(user, button("Save"));
    expect(rename).toHaveBeenCalledOnce();
    expect(button("Edit")).toHaveFocus();
  });

  it("a refused save puts it on the field", async () => {
    let refuse: () => void = () => undefined;
    rename.mockImplementation(
      () => new Promise((resolve) => (refuse = () => resolve(false))),
    );
    const { user, field } = await open();
    await user.keyboard("-v2");
    await press(user, button("Save"));
    // Save turns off while the name is saved, which this hook's stand-in does
    // not say.
    act(() => button("Save").blur());
    await act(async () => refuse());
    expect(field).toHaveFocus();
  });
});

describe("ProjectSettingsPage", () => {
  it("renders the current project name", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: [],
        databaseIds: [],
        keyValueIds: [],
      },
    ];

    renderSettingsPage();

    expect(
      await screen.findByRole("heading", { name: "Project settings" }),
    ).toBeInTheDocument();
    expect(screen.getByDisplayValue("storefront")).toBeInTheDocument();
  });

  it("renders nothing for an unknown project id — the layout's redirect home is in flight (w9/m55)", async () => {
    const { container, router } = renderSettingsPage("prj-missing");

    // An absence check passes before the route has rendered at all, so first
    // wait until the settings match has loaded and the router is idle.
    await waitFor(() => {
      expect(router.state.status).toBe("idle");
      expect(router.state.matches.at(-1)).toMatchObject({
        routeId: "/project/$projectId/settings",
        status: "success",
      });
    });
    // Neither the settings cards nor the query-error message.
    expect(container).toBeEmptyDOMElement();
  });

  it("renames the project through the inline Edit control", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: [],
        databaseIds: [],
        keyValueIds: [],
      },
    ];
    rename.mockResolvedValue(true);
    const user = userEvent.setup();

    renderSettingsPage();

    // The read-only state is named too, by the card heading it is now
    // associated with — a control identified by its purpose in BOTH states
    // rather than by whatever value it holds (w4/134).
    expect(
      await screen.findByRole("textbox", { name: "Project Name" }),
    ).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Edit" }));

    const input = screen.getByRole("textbox", { name: "Project Name" });
    expect(input).toBeEnabled();
    await user.clear(input);
    await user.type(input, "new-name");
    await user.click(screen.getByRole("button", { name: "Save" }));

    expect(rename).toHaveBeenCalledWith("prj-1", "new-name");
  });

  // w6/522: Render's command for a project has no `sudo`, and an empty project
  // asks for it too.
  it("deletes an empty project once, and only after Render's command is typed", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: [],
        databaseIds: [],
        keyValueIds: [],
      },
    ];
    remove.mockResolvedValue(true);
    const user = userEvent.setup();

    renderSettingsPage();

    await screen.findByDisplayValue("storefront");
    await user.click(screen.getByRole("button", { name: "Delete Project" }));

    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Project",
    });
    expect(dialog).toHaveTextContent(
      "This project storefront will be permanently deleted, along with all of its environments and services. To keep any services, please move them out of the project first.Any non-default sandbox groups in its environments are deleted too. Its environment groups become unassigned, not deleted.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Delete Project",
    });
    expect(confirm).toBeDisabled();
    const input = within(dialog).getByLabelText(
      "To continue, type delete project storefront",
    );
    await user.type(input, "sudo delete project storefront{Enter}");
    expect(confirm).toBeDisabled();
    expect(remove).not.toHaveBeenCalled();

    await user.clear(input);
    await user.type(input, "delete project storefront");
    await user.click(confirm);
    expect(remove).toHaveBeenCalledExactlyOnceWith("prj-1", "storefront");
  });

  // w4/542: the confirmation names every service, database and key value
  // store it deletes, across every environment, as the environment delete
  // does; one whose list has not answered reads as its id, never a count.
  it("names what the project delete removes", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: ["srv-1"],
        databaseIds: ["dpg-1"],
        keyValueIds: ["red-1"],
      },
    ];
    catalogState.services = [{ id: "srv-1", name: "web" }];
    catalogState.databases = [{ id: "dpg-1", name: "orders-db" }];
    const user = userEvent.setup();

    renderSettingsPage();

    await screen.findByDisplayValue("storefront");
    // The page reads the workspace's lists only once the dialog opens.
    expect(listServices).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Delete Project" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "These services, databases, and key value stores will be deleted: web, orders-db, red-1.",
    );
    expect(dialog).not.toHaveTextContent("managed by a Blueprint");
  });

  // w6/522: Render's caution, for a Blueprint whose next sync would create the
  // project's resources again.
  it("warns once for each Blueprint that manages something in the project", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: ["srv-1", "srv-2"],
        databaseIds: ["dpg-1"],
        keyValueIds: [],
      },
    ];
    catalogState.services = [
      { id: "srv-1", name: "web", blueprintId: "exs-shop" },
      { id: "srv-2", name: "api", blueprintId: "exs-shop" },
      { id: "srv-elsewhere", name: "blog", blueprintId: "exs-blog" },
    ];
    catalogState.databases = [
      { id: "dpg-1", name: "orders-db", blueprintId: "exs-data" },
    ];
    const user = userEvent.setup();

    renderSettingsPage();

    await screen.findByDisplayValue("storefront");
    await user.click(screen.getByRole("button", { name: "Delete Project" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getAllByText(
        "Some of these resources are managed by a Blueprint",
      ),
    ).toHaveLength(2);
    expect(
      within(dialog)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toEqual(["/blueprints/exs-shop", "/blueprints/exs-data"]);
  });
});

/**
 * The geometry-bearing anatomy of the read-mode page: heading type, each card's
 * border, header slots with their (wrapping) static copy, the content row's
 * layout, its h-9 field slot and the exact button box. jsdom cannot measure
 * pixels, so this pins the structure that decides them (w4/294).
 */
/** Classes a reservation adds to position its bar, not to size the box. */
function stripReserve(classes: string) {
  return classes
    .split(" ")
    .filter((name) => !["relative", "w-fit", "invisible"].includes(name))
    .join(" ");
}

/**
 * A ready button's classes, or a reserved slot's invisible button box. The
 * project layout's touch region grows a ready button to 44px below 64rem or
 * on a coarse pointer (w3/099), which its reservation draws with classes.
 */
function buttonBox(element: Element): string | undefined {
  if (element.matches("button")) {
    return `${element.className} max-lg:h-11 pointer-coarse:h-11`;
  }
  const reserved = element.querySelector(":scope > span.invisible");
  return reserved ? stripReserve(reserved.className) : undefined;
}

function settingsAnatomy(root: HTMLElement) {
  const container = root.querySelector<HTMLElement>(".max-w-2xl")!;
  const heading = container.firstElementChild!;
  const headingText =
    heading.tagName === "H1" ? heading : heading.firstElementChild!;
  return {
    container: container.className,
    heading: {
      classes: stripReserve(headingText.className),
      text: headingText.textContent,
    },
    cards: [
      ...container.querySelectorAll<HTMLElement>('[data-slot="card"]'),
    ].map((card) => {
      const header = card.querySelector('[data-slot="card-header"]')!;
      const content = card.querySelector<HTMLElement>(
        '[data-slot="card-content"]',
      )!;
      const row = content.firstElementChild!;
      const action = buttonBox(row);
      return {
        card: card.className,
        header: [...header.children].map((slot) => [
          slot.getAttribute("data-slot"),
          stripReserve(slot.className),
          slot.textContent,
        ]),
        content: content.className,
        row: action
          ? { button: action }
          : {
              layout: row.className,
              field: row.firstElementChild!.classList.contains("h-9"),
              button: buttonBox(row.lastElementChild!),
            },
      };
    }),
  };
}

describe("ProjectSettingsPageSkeleton (w4/294)", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it.each(["en", "zh"])(
    "previews the read-mode page's heading, cards, copy and action slots (%s)",
    async (language) => {
      await i18n.changeLanguage(language);
      projectsState.projects = [
        {
          id: "prj-1",
          name: "storefront",
          ownerId: "tea-1",
          serviceIds: [],
          databaseIds: [],
          keyValueIds: [],
        },
      ];
      const ready = renderSettingsPage();
      await screen.findByDisplayValue("storefront");
      const pending = render(<ProjectSettingsPageSkeleton />);

      expect(settingsAnatomy(pending.container)).toEqual(
        settingsAnatomy(ready.container),
      );
      // Inert and nameless: no controls, no unresolved project name.
      const frame = pending.container.querySelector("[data-skeleton-frame]")!;
      expect(frame).toHaveAttribute("aria-hidden", "true");
      expect(frame.querySelector("button, input")).toBeNull();
      expect(frame.textContent).not.toContain("storefront");
    },
  );
});
