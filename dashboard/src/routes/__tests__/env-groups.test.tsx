import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { toast } from "sonner";
import { formatDateTime } from "@/common/lib/format";
import { codedGraphQLError } from "@/test/mocks/apollo";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { ServiceView } from "@/features/services/types";
import { handedFor } from "@/test/handed-env-group";
import { expectSameSections } from "@/test/page-sections";
import { useCachedEnvGroup } from "@/features/env-groups/hooks/use-cached-env-group";
import { ADMIN_ONLY_REASON, adminOnlyAs } from "@/test/mocks/admin-only";

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

const listState: {
  groups: EnvGroupView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<EnvGroupView[]>;
} = {
  groups: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => []),
};

const detailState: {
  group: EnvGroupView | null;
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<EnvGroupView | null>;
} = {
  group: null,
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => null),
};

const createGroup = vi.fn();
const renameGroup = vi.fn();
const deleteGroup = vi.fn();
const linkGroup = vi.fn();
const unlinkGroup = vi.fn();
const moveGroup = vi.fn();
const cloneGroup = vi.fn();
const savePatch = vi.fn();
const revealEnvGroupVar = vi.fn();
const revealEnvGroupSecretFile = vi.fn();
const setCurrentWorkspaceId = vi.fn();

const scopeState = {
  projects: [] as Array<{ id: string; name: string }>,
  environments: [] as Array<{ id: string; name: string; projectId?: string }>,
  byId: new Map<string, { id: string; name: string; projectId?: string }>(),
  serviceEnvironmentById: new Map<string, string>(),
  loading: false,
  error: undefined as Error | undefined,
  ready: true,
  retry: vi.fn(),
};

vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => ({
  useEnvGroupScopeIndex: () => scopeState,
  useWorkspaceEnvironmentIndex: () => scopeState,
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    workspaces: [
      { id: "tea-1", name: "Tea One" },
      { id: "tea-2", name: "Tea Two" },
    ],
    currentWorkspaceId: "tea-1",
    setCurrentWorkspaceId,
  }),
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

vi.mock(
  "@/features/env-groups/hooks/use-env-groups",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/env-groups/hooks/use-env-groups")
      >();
    return {
      ...actual,
      useEnvGroups: () => listState,
      useEnvGroup: () => detailState,
    };
  },
);
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useEnvGroupMutations: () => ({
    createGroup,
    renameGroup,
    deleteGroup,
    linkGroup,
    unlinkGroup,
    moveGroup,
    cloneGroup,
    busy: false,
  }),
  useRevealEnvGroupVar: () => revealEnvGroupVar,
  useRevealEnvGroupSecretFile: () => revealEnvGroupSecretFile,
  useEnvGroupEnvironmentPatch: () => ({
    save: savePatch,
    saving: false,
  }),
}));

const servicesState: {
  services: ServiceView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<ServiceView[]>;
} = {
  services: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => []),
};

vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => servicesState,
}));

import { Route as EnvGroupsRoute } from "../env-groups";
import { EnvGroupsPage } from "@/features/env-groups/pages/env-groups-page";
import { EnvGroupDetailPage } from "@/features/env-groups/pages/env-group-detail-page";

function group(overrides: Partial<EnvGroupView> = {}): EnvGroupView {
  return {
    id: "eg1",
    name: "shared",
    ownerId: "tea-1",
    environmentId: null,
    createdAt: "2026-07-15T12:00:00Z",
    updatedAt: "2026-07-15T13:00:00Z",
    revision: "egr1_test",
    availability: null,
    serviceLinks: [],
    envVarKeys: [],
    secretFileNames: [],
    ...overrides,
  };
}

function service(id: string, name: string): ServiceView {
  return { id, name } as ServiceView;
}

function renderList(initialEntry = "/env-groups") {
  const rootRoute = createRootRoute();
  const route = createRoute({
    getParentRoute: () => rootRoute,
    path: "/env-groups",
    component: EnvGroupsPage,
  });
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/env-groups/$groupId",
    component: () => <p>Environment group destination</p>,
  });
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/new/env-group",
    component: () => <p>New group destination</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([route, detailRoute, newRoute]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
    context: { client: {} as never, session: null },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

function renderDetail(groupId = "eg1") {
  const rootRoute = createRootRoute();
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <div>services home</div>,
  });
  const listRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/env-groups",
    component: () => <div>environment groups list</div>,
  });
  const envSettingsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/project/$projectId/environment/$environmentId/settings",
    component: () => <div>environment settings destination</div>,
  });
  const newEnvGroupRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/new/env-group",
    component: () => <div>new env group destination</div>,
  });
  const route = createRoute({
    getParentRoute: () => rootRoute,
    path: "/env-groups/$groupId",
    component: EnvGroupDetailPage,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      homeRoute,
      listRoute,
      envSettingsRoute,
      newEnvGroupRoute,
      route,
    ]),
    history: createMemoryHistory({
      initialEntries: [`/env-groups/${groupId}`],
    }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  listState.groups = [];
  listState.loading = false;
  listState.error = undefined;
  detailState.group = null;
  detailState.loading = false;
  detailState.error = undefined;
  servicesState.services = [];
  servicesState.loading = false;
  servicesState.error = undefined;
  scopeState.projects = [];
  scopeState.environments = [];
  scopeState.byId = new Map();
  scopeState.serviceEnvironmentById = new Map();
  scopeState.loading = false;
  scopeState.error = undefined;
  scopeState.ready = true;
  scopeState.retry.mockReset();
  vi.mocked(servicesState.refetch).mockClear();
  setCurrentWorkspaceId.mockReset();
  createGroup.mockReset().mockResolvedValue("eg-new");
  for (const mutation of [
    renameGroup,
    deleteGroup,
    linkGroup,
    unlinkGroup,
    moveGroup,
    cloneGroup,
    savePatch,
  ]) {
    mutation
      .mockReset()
      .mockResolvedValue(
        mutation === savePatch
          ? { affectedServiceIds: [], failedServiceIds: [] }
          : true,
      );
  }
  cloneGroup.mockResolvedValue("eg-clone");
  revealEnvGroupVar.mockReset().mockResolvedValue("revealed");
  revealEnvGroupSecretFile.mockReset().mockResolvedValue("revealed");
  adminOnlyAs("admin");
});

describe("EnvGroupsPage", () => {
  it("lists workspace groups with variable, file, and service counts", async () => {
    listState.groups = [
      group({
        name: "production-shared",
        envVarKeys: ["TOKEN", "REGION"],
        secretFileNames: ["cert.pem"],
        serviceLinks: ["web", "worker", "cron"],
      }),
    ];

    renderList();

    expect(await screen.findByText("production-shared")).toBeInTheDocument();
    expect(screen.getByText(/3 linked service/)).toBeInTheDocument();
    expect(screen.getByText("Workspace (no Environment)")).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Env Vars" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Secret Files" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "2" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "1" })).toBeInTheDocument();
    expect(
      screen.getByText(formatDateTime("2026-07-15T13:00:00Z")!),
    ).toBeInTheDocument();
  });

  // Render's New Environment Group is a page (w1/m684): the header's button
  // and the empty state's both lead there.
  it("opens Render's New Environment Group page from the header and the empty state", async () => {
    const user = userEvent.setup();
    const { router } = renderList();
    const links = await screen.findAllByRole("link", {
      name: "New Environment Group",
    });
    expect(links).toHaveLength(2); // header + empty state
    for (const link of links) {
      expect(link).toHaveAttribute("href", "/new/env-group");
    }
    await user.click(links[1]);
    expect(await screen.findByText("New group destination")).toBeVisible();
    expect(router.state.location.pathname).toBe("/new/env-group");
  });

  // The dialog `?new=env-group` opened (w3/m705) is Render's page (w1/m684).
  it("redirects a saved ?new=env-group link to the page, and only that", () => {
    const beforeLoad = EnvGroupsRoute.options.beforeLoad as unknown as (ctx: {
      search: { new?: "env-group" };
      context: { session: object };
      location: { href: string };
    }) => void;
    const enter = (search: { new?: "env-group" }) =>
      beforeLoad({
        search,
        context: { session: {} },
        location: { href: "/env-groups" },
      });
    expect(() => enter({})).not.toThrow();
    let thrown: unknown;
    try {
      enter({ new: "env-group" });
    } catch (error) {
      thrown = error;
    }
    expect(thrown).toMatchObject({
      options: { to: "/new/env-group", replace: true },
    });
  });

  it("renders distinct empty and error states", async () => {
    const view = renderList();
    expect(
      await screen.findByText("You have no environment groups."),
    ).toBeInTheDocument();

    view.unmount();
    listState.error = codedGraphQLError("SECRETS_UNAVAILABLE");
    renderList();

    expect(
      await screen.findByText("Environment groups unavailable"),
    ).toBeInTheDocument();
  });

  it("searches by name or pasted evg- id and resets a no-match state", async () => {
    listState.groups = [
      group({ id: "evg-dbeqqeho11ns7394187g", name: "production" }),
      group({ id: "evg-dcbkl54qgklc73fjb0og", name: "staging" }),
    ];
    const user = userEvent.setup();
    renderList();

    const search = await screen.findByRole("textbox", {
      name: "Search environment groups by name or ID",
    });
    await user.type(search, "prod");
    expect(screen.getByText("production")).toBeInTheDocument();
    expect(screen.queryByText("staging")).not.toBeInTheDocument();

    // A non-evg query matching random characters inside an ID must not match.
    await user.clear(search);
    await user.type(search, "dcbkl54");
    expect(
      screen.getByText("No matching environment groups"),
    ).toBeInTheDocument();

    // Pasting a group's evg- ID finds it (case-insensitively).
    await user.clear(search);
    await user.click(search);
    await user.paste("EVG-DCBKL54QGKLC73FJB0OG");
    expect(screen.getByText("staging")).toBeInTheDocument();
    expect(screen.queryByText("production")).not.toBeInTheDocument();

    await user.clear(search);
    await user.type(search, "missing");
    expect(
      screen.getByText("No matching environment groups"),
    ).toBeInTheDocument();
    await press(
      user,
      screen.getAllByRole("button", { name: "Reset search" }).at(-1)!,
    );
    expect(screen.getByText("staging")).toBeInTheDocument();
    expect(search).toHaveFocus();

    // The one beside the box, while the search still matches.
    await user.type(search, "prod");
    await press(user, screen.getByRole("button", { name: "Reset search" }));
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
  });

  it("navigates list results with ArrowDown, ArrowUp and Enter (w35/m1086)", async () => {
    listState.groups = [
      group({
        id: "evg-older",
        name: "alpha-older",
        updatedAt: "2026-06-01T00:00:00Z",
      }),
      group({
        id: "evg-newer",
        name: "beta-newer",
        updatedAt: "2026-06-03T00:00:00Z",
      }),
    ];
    const user = userEvent.setup();
    const { router } = renderList();

    const search = await screen.findByRole("textbox", {
      name: "Search environment groups by name or ID",
    });
    await user.click(search);

    // Default table sort is Updated descending: beta-newer is row 0, alpha-older is row 1.
    const bodyRows = () => screen.getAllByRole("row").slice(1);
    expect(bodyRows()[0]).not.toHaveAttribute("data-state", "selected");

    await user.keyboard("{ArrowDown}");
    expect(bodyRows()[0]).toHaveAttribute("data-state", "selected");
    expect(bodyRows()[0]).toHaveAttribute("aria-selected", "true");
    expect(bodyRows()[1]).toHaveAttribute("aria-selected", "false");

    await user.keyboard("{ArrowDown}");
    expect(bodyRows()[1]).toHaveAttribute("data-state", "selected");

    // Wraps from last back to first, and ArrowUp wraps back to last.
    await user.keyboard("{ArrowDown}");
    expect(bodyRows()[0]).toHaveAttribute("data-state", "selected");
    await user.keyboard("{ArrowUp}");
    expect(bodyRows()[1]).toHaveAttribute("data-state", "selected");

    // Enter opens the highlighted row's group detail route.
    await user.keyboard("{Enter}");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/env-groups/evg-older"),
    );
  });

  it("opens the highlighted result in a new tab on Ctrl+Enter and resets highlight when the query changes", async () => {
    listState.groups = [
      group({
        id: "evg-first",
        name: "shared-one",
        updatedAt: "2026-06-02T00:00:00Z",
      }),
      group({
        id: "evg-second",
        name: "shared-two",
        updatedAt: "2026-06-01T00:00:00Z",
      }),
    ];
    const openSpy = vi.spyOn(window, "open").mockImplementation(() => null);
    try {
      const user = userEvent.setup();
      renderList();
      const search = await screen.findByRole("textbox", {
        name: "Search environment groups by name or ID",
      });
      await user.click(search);
      await user.keyboard("{ArrowDown}");
      expect(screen.getAllByRole("row")[1]).toHaveAttribute(
        "data-state",
        "selected",
      );

      // Ctrl+Enter opens the link in a new tab instead of navigating in place.
      await user.keyboard("{Control>}{Enter}{/Control}");
      expect(openSpy).toHaveBeenCalledWith(
        expect.stringContaining("/env-groups/evg-first"),
        "_blank",
        "noopener,noreferrer",
      );

      // Typing a filter resets the active selection until the user arrows again.
      await user.type(search, "two");
      expect(screen.getAllByRole("row")[1]).not.toHaveAttribute(
        "data-state",
        "selected",
      );
    } finally {
      openSpy.mockRestore();
    }
  });

  it("renders a known Environment name and an explicit missing-target fallback", async () => {
    scopeState.byId = new Map([
      ["env-prod", { id: "env-prod", name: "Production" }],
    ]);
    listState.groups = [
      group({ id: "known", name: "known", environmentId: "env-prod" }),
      group({ id: "gone", name: "gone", environmentId: "env-deleted" }),
    ];
    renderList();

    expect(await screen.findByText("Production")).toBeInTheDocument();
    expect(
      screen.getByText("Unknown Environment (env-deleted)"),
    ).toBeInTheDocument();
  });
});

describe("EnvGroupDetailPage", () => {
  it("draws the group's own linked rows in its loading frame when the cached list knows them (w1/214)", async () => {
    detailState.loading = true;
    vi.mocked(useCachedEnvGroup).mockReturnValue(
      group({ serviceLinks: ["srv-1", "srv-2"] }),
    );
    renderDetail();

    const linked = await waitFor(() => {
      const region = document.querySelector<HTMLElement>(
        '[data-route-skeleton="env-group-detail"] [data-skeleton-region="linked-services"]',
      );
      expect(region).not.toBeNull();
      return region!;
    });
    expect(useCachedEnvGroup).toHaveBeenCalledWith("eg1");
    expect(linked.querySelectorAll("li")).toHaveLength(2);
    expect(linked.querySelector(".border-dashed")).toBeNull();
  });

  it("keeps an unlinked group fully editable", async () => {
    detailState.group = group();
    renderDetail();

    expect(
      await screen.findByText(
        "This group isn't linked to any services yet. It is still fully editable.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Group Metadata")).toBeInTheDocument();
    expect(screen.getByText("Tea One")).toBeInTheDocument();
    // Timestamps render through the shared formatter ("July 15, 2026 at …"),
    // not as raw ISO — computed via the helper so the assertion holds in any
    // test-runner timezone.
    expect(
      screen.getByText(formatDateTime("2026-07-15T12:00:00Z")!),
    ).toBeInTheDocument();
    expect(
      screen.getByText(formatDateTime("2026-07-15T13:00:00Z")!),
    ).toBeInTheDocument();

    // Empty cards on an editable unlinked group start directly in edit mode
    // (w35/006).
    expect(screen.getByRole("button", { name: "Add variable" })).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Add secret file" }),
    ).toBeEnabled();
  });

  // As Render's group editor, the browser fills the row, so it can be copied
  // before the save (w1/255).
  it("fills a generated secret's row and sends it in one group patch", async () => {
    detailState.group = group();
    const user = userEvent.setup();
    renderDetail();

    await user.click(
      await screen.findByRole("button", {
        name: "More ways to add a variable",
      }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Generated secret" }),
    );
    expect(screen.getByDisplayValue("NEW_SECRET")).toBeInTheDocument();
    const generated = screen.getByRole<HTMLTextAreaElement>("textbox", {
      name: "Value for NEW_SECRET",
    }).value;
    expect(generated).toMatch(/^[0-9a-f]{32}$/);
    expect(savePatch).not.toHaveBeenCalled();
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Save and deploy" }),
    );

    expect(savePatch).toHaveBeenCalledTimes(1);
    expect(savePatch).toHaveBeenCalledWith(
      {
        envVars: [{ key: "NEW_SECRET", value: generated }],
        secretFiles: [],
      },
      "deploy",
      "egr1_test",
    );
  });

  it("renames and typed-confirms deletion using the immutable group id", async () => {
    detailState.group = group();
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(await screen.findByRole("menuitem", { name: "Rename" }));
    const renameDialog = screen.getByRole("dialog");
    const name = within(renameDialog).getByLabelText("Group name");
    await user.clear(name);
    // Paste, not per-keystroke type: each keystroke re-renders the whole detail
    // page, which under a starved CI worker pushed this test past 10 s (w8/m42).
    await user.paste("shared-renamed");
    await user.click(
      within(renameDialog).getByRole("button", { name: "Save name" }),
    );
    expect(renameGroup).toHaveBeenCalledWith("eg1", "shared-renamed");

    await waitFor(() =>
      expect(
        screen.queryByText("Rename environment group"),
      ).not.toBeInTheDocument(),
    );
    await user.click(screen.getByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete group" }),
    );
    const deleteDialog = screen.getByRole("alertdialog");
    expect(
      within(deleteDialog).getByRole("heading", {
        name: "Delete Environment Group",
      }),
    ).toBeInTheDocument();
    const confirm = within(deleteDialog).getByLabelText("Sudo Command");
    expect(
      within(deleteDialog).getByRole("button", {
        name: "Delete Env Group",
      }),
    ).toBeDisabled();
    await user.click(confirm);
    await user.paste("sudo delete env group shared");
    expect(
      within(deleteDialog).getByRole("button", {
        name: "Delete Env Group",
      }),
    ).toBeDisabled();
    await user.clear(confirm);
    await user.paste("sudo delete shared");
    await user.click(
      within(deleteDialog).getByRole("button", {
        name: "Delete Env Group",
      }),
    );
    expect(deleteGroup).toHaveBeenCalledWith("eg1", "shared");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/env-groups"),
    );
  });

  it("lands on the environment settings page after deleting an environment-scoped group (w35/m1086)", async () => {
    detailState.group = group({ environmentId: "env-prod" });
    scopeState.projects = [{ id: "prj-1", name: "Storefront" }];
    scopeState.environments = [
      { id: "env-prod", name: "Production", projectId: "prj-1" },
    ];
    scopeState.byId = new Map([
      ["env-prod", { id: "env-prod", name: "Production", projectId: "prj-1" }],
    ]);
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete group" }),
    );
    const deleteDialog = screen.getByRole("alertdialog");
    const confirm = within(deleteDialog).getByLabelText("Sudo Command");
    await user.click(confirm);
    await user.paste("sudo delete shared");
    await user.click(
      within(deleteDialog).getByRole("button", { name: "Delete Env Group" }),
    );
    expect(deleteGroup).toHaveBeenCalledWith("eg1", "shared");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe(
        "/project/prj-1/environment/env-prod/settings",
      ),
    );
  });

  it("moves into an environment and lands on its settings page (w35/007)", async () => {
    detailState.group = group({ environmentId: null });
    scopeState.projects = [{ id: "prj-1", name: "Storefront" }];
    scopeState.environments = [
      { id: "env-prod", name: "Production", projectId: "prj-1" },
    ];
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Move group" }),
    );
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("combobox"));
    await user.click(
      await screen.findByRole("option", { name: "Storefront / Production" }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Move group" }),
    );
    expect(moveGroup).toHaveBeenCalledWith("eg1", "env-prod", {
      groupName: "shared",
      destination: {
        kind: "environment",
        environmentName: "Production",
        projectName: "Storefront",
      },
    });
    await waitFor(() =>
      expect(router.state.location.pathname).toBe(
        "/project/prj-1/environment/env-prod/settings",
      ),
    );
  });

  it("stays on the group page after moving to workspace scope (w35/007)", async () => {
    detailState.group = group({ environmentId: "env-prod" });
    scopeState.projects = [{ id: "prj-1", name: "Storefront" }];
    scopeState.environments = [
      { id: "env-prod", name: "Production", projectId: "prj-1" },
    ];
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Move group" }),
    );
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("combobox"));
    await user.click(
      await screen.findByRole("option", { name: "Workspace (no Environment)" }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Move group" }),
    );

    expect(moveGroup).toHaveBeenCalledWith("eg1", null, {
      groupName: "shared",
      destination: { kind: "workspace", workspaceName: "Tea One" },
    });
    expect(router.state.location.pathname).toBe("/env-groups/eg1");
  });

  it("clones into an environment and lands on its settings page (w35/007)", async () => {
    detailState.group = group({ environmentId: null });
    scopeState.projects = [{ id: "prj-1", name: "Storefront" }];
    scopeState.environments = [
      { id: "env-prod", name: "Production", projectId: "prj-1" },
    ];
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Clone group" }),
    );
    const dialog = screen.getByRole("dialog");
    const selects = within(dialog).getAllByRole("combobox");
    await user.click(selects[1]);
    await user.click(
      await screen.findByRole("option", { name: "Storefront / Production" }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Clone group" }),
    );

    expect(cloneGroup).toHaveBeenCalledWith(
      "eg1",
      "shared-copy",
      "tea-1",
      "env-prod",
      {
        groupName: "shared",
        destination: {
          kind: "environment",
          environmentName: "Production",
          projectName: "Storefront",
        },
      },
    );
    await waitFor(() =>
      expect(router.state.location.pathname).toBe(
        "/project/prj-1/environment/env-prod/settings",
      ),
    );
  });

  it("clones to workspace scope across workspaces and lands on the cloned group (w35/007)", async () => {
    detailState.group = group({ environmentId: null });
    scopeState.projects = [{ id: "prj-1", name: "Storefront" }];
    scopeState.environments = [
      { id: "env-prod", name: "Production", projectId: "prj-1" },
    ];
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Clone group" }),
    );
    const dialog = screen.getByRole("dialog");
    const selects = within(dialog).getAllByRole("combobox");
    await user.click(selects[0]);
    await user.click(await screen.findByRole("option", { name: "Tea Two" }));
    await user.click(
      within(dialog).getByRole("button", { name: "Clone group" }),
    );

    expect(cloneGroup).toHaveBeenCalledWith(
      "eg1",
      "shared-copy",
      "tea-2",
      null,
      {
        groupName: "shared",
        destination: { kind: "workspace", workspaceName: "Tea Two" },
      },
    );
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/env-groups/eg-clone"),
    );
    // The clone's own page selects its workspace once it opens
    // (workspace-switch-unsaved.test.tsx); this page never does.
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
  });

  it("renders bottom-of-page Delete Env Group and Clone Env Group buttons below Linked Services (w35/007)", async () => {
    detailState.group = group({ environmentId: null });
    scopeState.projects = [{ id: "prj-1", name: "Storefront" }];
    scopeState.environments = [
      { id: "env-prod", name: "Production", projectId: "prj-1" },
    ];
    const user = userEvent.setup();
    const router = renderDetail();

    const linkedHeading = await screen.findByText("Linked Services");
    const deleteFooterButton = screen.getByRole("button", {
      name: "Delete Env Group",
    });
    const cloneFooterButton = screen.getByRole("button", {
      name: "Clone Env Group",
    });
    expect(
      linkedHeading.compareDocumentPosition(deleteFooterButton) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      deleteFooterButton.compareDocumentPosition(cloneFooterButton) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    // Clone Env Group opens the Clone dialog when projects exist.
    await user.click(cloneFooterButton);
    const cloneDialog = await screen.findByRole("dialog");
    expect(
      within(cloneDialog).getByText("Clone environment group"),
    ).toBeInTheDocument();
    await user.click(
      within(cloneDialog).getByRole("button", { name: "Cancel" }),
    );

    // Delete Env Group opens the same sudo-confirmed delete dialog.
    await user.click(deleteFooterButton);
    const deleteDialog = await screen.findByRole("alertdialog");
    const confirm = within(deleteDialog).getByLabelText("Sudo Command");
    await user.click(confirm);
    await user.paste("sudo delete shared");
    await user.click(
      within(deleteDialog).getByRole("button", { name: "Delete Env Group" }),
    );
    expect(deleteGroup).toHaveBeenCalledWith("eg1", "shared");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/env-groups"),
    );
  });

  it("gates the footer Delete Env Group and Clone Env Group buttons with the same permissions as Manage (w35/007)", async () => {
    adminOnlyAs("developer");
    detailState.group = group({ environmentId: "env-prod" });
    const user = userEvent.setup();
    renderDetail();

    const deleteBtn = await screen.findByRole("button", {
      name: "Delete Env Group",
    });
    const cloneBtn = screen.getByRole("button", { name: "Clone Env Group" });
    expect(deleteBtn).toBeDisabled();
    expect(cloneBtn).toBeDisabled();
    await user.hover(deleteBtn.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      ADMIN_ONLY_REASON,
    );
  });

  it("routes Clone straight to /new/env-group with revealed variables and files when the workspace has no projects (w35/007)", async () => {
    detailState.group = group({
      envVarKeys: ["Z_KEY", "A_KEY"],
      secretFileNames: ["b.pem", "a.pem"],
    });
    revealEnvGroupVar.mockImplementation(async (key: string) => `val-${key}`);
    revealEnvGroupSecretFile.mockImplementation(
      async (name: string) => `content-${name}`,
    );
    const user = userEvent.setup();
    const router = renderDetail();

    await user.click(
      await screen.findByRole("button", { name: "Clone Env Group" }),
    );

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/new/env-group"),
    );
    // The values reach the form, and the navigation's state holds none.
    expect(JSON.stringify(router.state.location.state)).not.toMatch(
      /val-|content-/,
    );
    expect(handedFor(router.state.location.state)).toEqual({
      envVars: [
        { key: "A_KEY", value: "val-A_KEY" },
        { key: "Z_KEY", value: "val-Z_KEY" },
      ],
      secretFiles: [
        { name: "a.pem", content: "content-a.pem" },
        { name: "b.pem", content: "content-b.pem" },
      ],
    });
    expect(cloneGroup).not.toHaveBeenCalled();
  });

  it("opens no empty copy of a group whose contents this read left out", async () => {
    detailState.group = group({ revision: "" });
    const toastSpy = vi.spyOn(toast, "error").mockImplementation(() => "");
    try {
      const user = userEvent.setup();
      const router = renderDetail();
      await user.click(
        await screen.findByRole("button", { name: "Clone Env Group" }),
      );
      expect(toastSpy).toHaveBeenCalledWith(expect.any(String), {
        description: "Variables and secret files are hidden.",
      });
      expect(router.state.location.pathname).toBe("/env-groups/eg1");
    } finally {
      toastSpy.mockRestore();
    }
  });

  it("fails closed without navigating when revealing a secret fails during no-project Clone (w35/007)", async () => {
    detailState.group = group({ envVarKeys: ["SECRET"] });
    revealEnvGroupVar.mockRejectedValueOnce(
      codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED"),
    );
    const toastSpy = vi.spyOn(toast, "error").mockImplementation(() => "");
    try {
      const user = userEvent.setup();
      const router = renderDetail();

      await user.click(await screen.findByRole("button", { name: "Manage" }));
      await user.click(
        await screen.findByRole("menuitem", { name: "Clone group" }),
      );

      await waitFor(() =>
        expect(toastSpy).toHaveBeenCalledWith("Couldn't clone the group", {
          description: ADMIN_ONLY_REASON,
        }),
      );
      expect(router.state.location.pathname).toBe("/env-groups/eg1");
    } finally {
      toastSpy.mockRestore();
    }
  });

  it("unlinks a linked service from the detail page", async () => {
    detailState.group = group({ serviceLinks: ["web"] });
    servicesState.services = [service("web", "Web API")];
    const user = userEvent.setup();
    renderDetail();

    expect(await screen.findByText("Web API")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Unlink \S/ }));

    expect(unlinkGroup).toHaveBeenCalledWith("eg1", "web");
  });

  it("links an available workspace service from the detail page", async () => {
    detailState.group = group();
    servicesState.services = [service("worker", "Background Worker")];
    const user = userEvent.setup();
    renderDetail();

    await user.click(await screen.findByRole("combobox"));
    await user.click(
      await screen.findByRole("option", { name: "Background Worker" }),
    );
    await user.click(screen.getByRole("button", { name: "Link Service" }));

    expect(linkGroup).toHaveBeenCalledWith("eg1", "worker");
  });

  it("offers only same-Environment services and flags out-of-scope drift", async () => {
    detailState.group = group({
      environmentId: "env-a",
      serviceLinks: ["legacy-b"],
    });
    servicesState.services = [
      service("web-a", "Service A"),
      service("web-b", "Service B"),
      service("legacy-b", "Legacy B"),
    ];
    scopeState.byId = new Map([["env-a", { id: "env-a", name: "A" }]]);
    scopeState.serviceEnvironmentById = new Map([
      ["web-a", "env-a"],
      ["web-b", "env-b"],
      ["legacy-b", "env-b"],
    ]);
    const user = userEvent.setup();
    renderDetail();

    expect(
      await screen.findByText("Linked outside this group's Environment"),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("combobox"));
    expect(
      await screen.findByRole("option", { name: "Service A" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("option", { name: "Service B" }),
    ).not.toBeInTheDocument();
  });

  it("keeps existing links visible when the workspace-service query fails", async () => {
    detailState.group = group({ serviceLinks: ["web"] });
    servicesState.error = new Error("network down");
    renderDetail();

    expect(
      await screen.findByText(
        "Couldn't load workspace services. Existing links remain available below.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("web")).toBeInTheDocument();
  });

  // w3/m706: Render's environment group draws Page not found for a dead id,
  // in place: the URL stays and nothing redirects.
  it("draws Page not found in place for a dead group id", async () => {
    detailState.error = codedGraphQLError(
      "NOT_FOUND",
      {},
      "environment group not found",
    );
    const router = renderDetail("missing");

    expect(
      await screen.findByRole("heading", { name: "Page not found" }),
    ).toBeInTheDocument();
    expect(screen.getByText("missing")).toBeInTheDocument();
    expect(screen.getByText(/doesn’t exist\./)).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/env-groups/missing");
    expect(screen.queryByText("services home")).not.toBeInTheDocument();
  });

  it("draws the same when the row is null without any error", async () => {
    detailState.group = null;
    detailState.error = undefined;
    const router = renderDetail("missing");

    expect(
      await screen.findByRole("heading", { name: "Page not found" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/env-groups/missing");
  });

  it("draws Access denied for a refused read", async () => {
    detailState.group = null;
    detailState.error = codedGraphQLError("FORBIDDEN");
    const router = renderDetail("missing");

    expect(
      await screen.findByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/env-groups/missing");
  });

  it("draws An error occurred for any other failure", async () => {
    detailState.group = null;
    detailState.error = new Error("Failed to fetch");
    renderDetail("missing");

    expect(
      await screen.findByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
  });

  // A deployment without a secret store keeps bex's own notice.
  it("keeps the secret store's unavailable notice", async () => {
    detailState.group = null;
    detailState.error = codedGraphQLError("SECRETS_UNAVAILABLE");
    renderDetail("missing");

    expect(
      await screen.findByText("Environment groups unavailable"),
    ).toBeInTheDocument();
  });
});

// w4/m220 (a821): the count labels wrapped to one character per line on a
// phone (a 200px header), and the loading preview used a generic header and
// five equal cells. Labels now never wrap, and the preview shares the ready
// table's header and columns. Pixel parity is a browser measurement (compiled
// CSS: 36px headers; pending = ready header 145/81px, search y, 202×32 action).
describe("EnvGroupsPage list layout (w4/m220)", () => {
  it("keeps every column label on one line", async () => {
    listState.groups = [group({ name: "production-shared" })];
    renderList();
    await screen.findByText("production-shared");
    for (const header of screen.getAllByRole("columnheader")) {
      expect(header).toHaveClass("whitespace-nowrap");
    }
  });

  it("previews the same header copy, action and table columns", async () => {
    listState.groups = [
      group({
        name: "production-shared",
        envVarKeys: ["DATABASE_URL"],
        secretFileNames: ["tls.crt"],
      }),
    ];
    const ready = renderList();
    await screen.findByText("production-shared");
    const readyLabels = screen
      .getAllByRole("columnheader")
      .map((th) => th.textContent?.trim());
    ready.unmount();

    const { EnvGroupsListPageSkeleton } =
      await import("@/common/components/route-skeletons");
    const { container } = render(<EnvGroupsListPageSkeleton />);
    expect(container).toHaveTextContent("Environment Groups");
    expect(container).toHaveTextContent("New Environment Group");
    const labels = [...container.querySelectorAll("th")].map((th) =>
      th.textContent?.trim(),
    );
    expect(labels).toEqual(readyLabels);
    expect(container.querySelectorAll("tbody tr")).toHaveLength(3);
  });

  it("omits Env Vars and Secret Files columns when no listed group has entries (w3/m721)", async () => {
    listState.groups = [
      group({ name: "empty-group", envVarKeys: [], secretFileNames: [] }),
    ];
    renderList();
    await screen.findByText("empty-group");
    expect(
      screen.getAllByRole("columnheader").map((th) => th.textContent?.trim()),
    ).toEqual(["Env Group Name", "Environment", "Updated"]);
  });
});

// w27/m1141: the page and its frame draw one list of sections.
describe("an environment group's page and its loading frame", () => {
  it.each([
    ["an empty group", {}],
    [
      "a group with variables, files and linked services",
      {
        envVarKeys: ["DATABASE_URL", "LOG_LEVEL"],
        secretFileNames: [".env"],
        serviceLinks: ["srv-1", "srv-2"],
      },
    ],
  ])("draw the same sections for %s", async (_, fields) => {
    const page = document.createElement("div");
    detailState.group = group(fields);
    renderDetail();
    await screen.findByRole("heading", { level: 1, name: "shared" });
    page.append(...document.body.childNodes);

    detailState.group = null;
    detailState.loading = true;
    vi.mocked(useCachedEnvGroup).mockReturnValue(group(fields));
    renderDetail();
    await waitFor(() =>
      expect(
        document.querySelector('[data-route-skeleton="env-group-detail"]'),
      ).not.toBeNull(),
    );
    expect(expectSameSections(page, document.body)).toEqual([
      "page-header",
      "metadata",
      "environment-editor (2 cards)",
      "linked-services",
      "footer-actions",
    ]);
  });
});
