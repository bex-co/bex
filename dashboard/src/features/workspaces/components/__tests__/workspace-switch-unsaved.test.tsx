import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import { useCallback, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  useParams,
  useRouter,
  type RouteComponent,
} from "@tanstack/react-router";
import { SidebarProvider } from "@/common/components/ui/sidebar.tsx";
import { UnsavedChangesProvider } from "@/common/providers/unsaved-changes-provider";
import { EnvGroupDetailPage } from "@/features/env-groups/pages/env-group-detail-page";
import { PushNotificationSettingsPanel } from "@/features/notifications/components/push-notification-settings-panel";
import {
  clonePushSettings,
  defaultPushNotificationSettings,
} from "@/features/notifications/hooks/use-push-notification-settings";
import { PaymentSetupGate } from "@/features/onboarding/components/payment-setup-gate";
import { DisplayNameRow } from "@/features/services/components/display-name-row";
import { ServiceDetailLayout } from "@/features/services/components/service-detail-layout";
import { WorkspaceDetailsCard } from "@/features/workspaces/components/workspace-details-card";
import { WorkspaceLoginGate } from "@/features/workspaces/components/workspace-login-gate";
import { WorkspaceSwitcher } from "@/features/workspaces/components/workspace-switcher";
import { WorkspaceProvider, useWorkspace } from "@/features/workspaces/context";
import { getPersistedWorkspaceId } from "@/features/workspaces/lib/selection";
import {
  clearLoginBlocks,
  reportLoginRefusal,
} from "@/features/workspaces/lib/workspace-login-block";
import type { WorkspaceView } from "@/features/workspaces/types";
import { Route as WorkspaceAlias } from "@/routes/w.$";
import { Route as WebhookPage } from "@/routes/webhook.$webhookId";
import { Route as WebhookSettings } from "@/routes/webhook.$webhookId.settings";
import { fakeBexApi, settle } from "@/test/fake-bex-api";

// Switching workspace from a page with an unsaved edit asks before anything
// changes. The switcher, the workspace selection, the unsaved-changes warning,
// `/w/<id>` and the pages' own adoption of their workspace are the real ones,
// under a real router; only reads and unrelated panels are stubbed.

const { ALPHA, BETA, stub } = vi.hoisted(() => {
  const workspace = (id: string, name: string) =>
    ({
      id,
      name,
      slug: name,
      plan: "hobby",
      role: "admin",
      createdAt: "2026-01-01T00:00:00Z",
      organization: null,
      primary: false,
      privacy: null,
      avatarURL: null,
    }) as unknown as WorkspaceView;
  return {
    ALPHA: workspace("tea-alpha", "alpha"),
    BETA: workspace("tea-beta", "beta"),
    stub: () => null,
  };
});

vi.mock("@/features/workspaces/hooks/use-workspaces", () => {
  const list = {
    workspaces: [ALPHA, BETA],
    loading: false,
    error: undefined,
    ready: true,
    verified: true,
    refetch: async () => undefined,
  };
  return { useWorkspaces: () => list };
});
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
vi.mock("sonner", () => ({
  toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
}));
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({ session: null }),
}));

// --- environment group ---
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => {
  const scope = {
    // With no project, Clone opens the create page instead of its dialog.
    projects: [{ id: "prj-1", name: "site" }],
    environments: [],
    byId: new Map(),
    serviceEnvironmentById: new Map(),
    loading: false,
    error: undefined,
  };
  return {
    useEnvGroupScopeIndex: () => scope,
    useWorkspaceEnvironmentIndex: () => scope,
  };
});
vi.mock("@/features/env-groups/components/env-group-metadata", () => ({
  EnvGroupMetadata: stub,
}));
vi.mock("@/features/env-groups/components/linked-services-card", () => ({
  LinkedServicesCard: stub,
}));
// --- webhook ---
vi.mock("@/features/webhooks/components/webhook-detail-header", () => ({
  WebhookDetailHeader: stub,
}));
vi.mock("@/common/hooks/use-workspace-subject-label", () => ({
  useWorkspaceSubject: () => undefined,
}));
// --- service ---
vi.mock("@/features/services/components/service-detail-header", () => ({
  ServiceDetailHeader: stub,
  ServiceDetailHeaderSkeleton: stub,
}));

const envGroup = (id: string, ownerId: string) => ({
  id,
  name: "shared",
  ownerId,
  revision: "egr-1",
  serviceLinks: [],
  envVars: [{ __typename: "EnvGroupVar", key: "FOO" }],
  secretFiles: [],
});

const ANSWERS = {
  Services: { services: [] },
  PushNotificationSettings: {
    pushNotificationsAvailable: true,
    pushEventUrgencies: [],
    pushNotificationSettings: clonePushSettings(
      defaultPushNotificationSettings,
    ),
  },
  WebhookEndpoint: {
    webhookEndpoint: {
      id: "whk-1",
      name: "deploys",
      ownerId: ALPHA.id,
      url: "https://example.com/hook",
      eventTypes: [],
      enabled: true,
      createdBy: "",
    },
  },
  EnvGroup: { envGroup: envGroup("evg-1", ALPHA.id) },
  Server: {
    server: {
      id: "srv-1",
      name: "docs",
      ownerId: ALPHA.id,
      type: "web_service",
      suspended: "not_suspended",
    },
  },
};

function SettingsPage() {
  const { currentWorkspace } = useWorkspace();
  return currentWorkspace ? (
    <WorkspaceDetailsCard workspace={currentWorkspace} />
  ) : null;
}

function ServicePage() {
  const { serviceId = "" } = useParams({ strict: false });
  return <ServiceDetailLayout serviceId={serviceId} />;
}

/** The root component's order: selection, warning, shell, then the gates. */
function Shell() {
  const router = useRouter();
  const invalidate = useCallback(() => void router.invalidate(), [router]);
  return (
    <WorkspaceProvider
      initialWorkspaceId={ALPHA.id}
      onWorkspaceChange={invalidate}
    >
      <UnsavedChangesProvider>
        <SidebarProvider>
          <WorkspaceSwitcher />
          <WorkspaceLoginGate>
            <PaymentSetupGate>
              <Outlet />
            </PaymentSetupGate>
          </WorkspaceLoginGate>
        </SidebarProvider>
      </UnsavedChangesProvider>
    </WorkspaceProvider>
  );
}

async function open(path: string) {
  document.cookie = `bex.selectedWorkspaceId=${ALPHA.id}; path=/`;
  const answers: Parameters<typeof fakeBexApi>[0] = { ...ANSWERS };
  const api = fakeBexApi(answers);
  const root = createRootRoute({ component: Shell });
  const page = (path: string, component: unknown) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: component as RouteComponent,
    });
  const webhook = page("/webhook/$webhookId", WebhookPage.options.component);
  const service = page("/services/$serviceId", ServicePage);
  const router = createRouter({
    routeTree: root.addChildren([
      page("/", () => <h1>Overview</h1>),
      page("/settings", () => <h1>Account settings</h1>),
      page("/blueprint/new", () => <input aria-label="Blueprint name" />),
      page("/w/$", WorkspaceAlias.options.component),
      page("/notifications", PushNotificationSettingsPanel),
      page("/workspace/settings", SettingsPage),
      page("/env-groups/$groupId", EnvGroupDetailPage),
      webhook.addChildren([
        createRoute({
          getParentRoute: () => webhook,
          path: "/settings",
          component: WebhookSettings.options.component,
        }),
      ]),
      service.addChildren([
        createRoute({
          getParentRoute: () => service,
          path: "/settings",
          component: () => (
            <DisplayNameRow serviceId="srv-1" displayName={null} name="docs" />
          ),
        }),
      ]),
    ]),
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  await act(async () => {
    render(
      <ApolloProvider client={api.client}>
        <RouterProvider router={router as never} />
      </ApolloProvider>,
    );
  });
  await settle();
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  return {
    /** bex-api's answers, which a test may change as it goes. */
    answers,
    router,
    user,
    async switchTo(name: string) {
      await user.click(screen.getByRole("button", { name: /^(alpha|beta)$/ }));
      await user.click(
        await screen.findByRole("menuitemradio", { name: new RegExp(name) }),
      );
    },
    /** The selection everywhere it is held: the shell and the cookie. */
    expectSelected(workspace: WorkspaceView) {
      expect(
        screen.getByRole("button", { name: workspace.name }),
      ).toBeInTheDocument();
      expect(getPersistedWorkspaceId()).toBe(workspace.id);
    },
  };
}

type User = ReturnType<typeof userEvent.setup>;

/** One edit left unsaved on each page: how it is made, and what shows it. */
const PAGES: {
  page: string;
  path: string;
  edit: (user: User) => Promise<void>;
  /** The control holding the edit, asserting that it still does. */
  edited: () => HTMLElement;
  /** Where Keep editing leaves focus: the edited control, or, on a page with
   *  a warning of its own, the switcher that asked to leave. */
  focus: "edit" | "switcher";
}[] = [
  {
    page: "Notifications",
    path: "/notifications",
    edit: async (user) =>
      user.click(screen.getByRole("checkbox", { name: /Deploy failed/ })),
    edited: () => {
      const box = screen.getByRole("checkbox", { name: /Deploy failed/ });
      expect(box).not.toBeChecked();
      return box;
    },
    focus: "switcher",
  },
  {
    page: "Workspace Settings",
    path: "/workspace/settings",
    edit: async (user) => {
      await user.click(
        screen.getByRole("button", { name: "Edit workspace name" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Name" }),
        "{End}-edited",
      );
    },
    edited: () => {
      const name = screen.getByRole("textbox", { name: "Name" });
      expect(name).toHaveValue("alpha-edited");
      return name;
    },
    focus: "edit",
  },
  {
    page: "a webhook",
    path: "/webhook/whk-1/settings",
    edit: async (user) => {
      await user.click(
        await screen.findByRole("button", { name: "Edit webhook name" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Name" }),
        "{End}-edited",
      );
    },
    edited: () => {
      const name = screen.getByRole("textbox", { name: "Name" });
      expect(name).toHaveValue("deploys-edited");
      return name;
    },
    focus: "edit",
  },
  {
    page: "an environment group",
    path: "/env-groups/evg-1",
    edit: async (user) => {
      await user.click(screen.getAllByRole("button", { name: /^Edit/ })[0]);
      await user.type(await screen.findByDisplayValue("FOO"), "_EDITED");
    },
    edited: () => screen.getByDisplayValue("FOO_EDITED"),
    focus: "switcher",
  },
  {
    page: "a service",
    path: "/services/srv-1/settings",
    edit: async (user) => {
      await user.click(
        screen.getByRole("button", { name: "Edit service name" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Service Name" }),
        "{End}-edited",
      );
    },
    edited: () => {
      const name = screen.getByRole("textbox", { name: "Service Name" });
      expect(name).toHaveValue("docs-edited");
      return name;
    },
    focus: "edit",
  },
];

beforeEach(() => {
  clearLoginBlocks();
});
afterEach(() => {
  clearLoginBlocks();
  document.cookie = "bex.selectedWorkspaceId=; path=/; max-age=0";
});

describe("switching workspace with an unsaved edit", () => {
  it.each(PAGES)(
    "asks on $page, and Keep editing keeps the edit and the workspace",
    async ({ path, edit, edited, focus }) => {
      const { router, user, switchTo, expectSelected } = await open(path);
      await edit(user);
      await switchTo("beta");

      const dialog = await screen.findByRole("alertdialog");
      expect(dialog).toHaveAccessibleName(/^Discard/);
      expect(getPersistedWorkspaceId()).toBe(ALPHA.id);
      await user.click(
        within(dialog).getByRole("button", { name: "Keep editing" }),
      );
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
      await settle();

      expect(router.state.location.pathname).toBe(path);
      expectSelected(ALPHA);
      const control = edited();
      expect(
        focus === "edit"
          ? control
          : screen.getByRole("button", { name: "alpha" }),
      ).toHaveFocus();
    },
  );

  it.each(PAGES)(
    "leaves $page for the new workspace's Overview once discarded",
    async ({ path, edit }) => {
      const { router, user, switchTo, expectSelected } = await open(path);
      await edit(user);
      await switchTo("beta");
      await user.click(await screen.findByRole("button", { name: /^Discard/ }));

      expect(
        await screen.findByRole("heading", { name: "Overview" }),
      ).toBeInTheDocument();
      await settle();
      expect(router.state.location.pathname).toBe("/");
      expectSelected(BETA);
      expect(screen.queryByRole("alertdialog")).toBeNull();
    },
  );
});

describe("switching workspace with nothing unsaved", () => {
  it.each(PAGES)("leaves $page for the Overview", async ({ path }) => {
    const { router, switchTo, expectSelected } = await open(path);
    await switchTo("beta");

    expect(
      await screen.findByRole("heading", { name: "Overview" }),
    ).toBeInTheDocument();
    await settle();
    expectSelected(BETA);
    expect(router.state.location.pathname).toBe("/");
    // `/w/<id>` leaves no entry of its own: Back returns to the page left.
    act(() => router.history.back());
    await waitFor(() => expect(router.state.location.pathname).toBe(path));
  });

  it("adds no second Overview to the history from the Overview", async () => {
    const { router, switchTo, expectSelected } = await open("/");
    await switchTo("beta");
    await waitFor(() => expectSelected(BETA));
    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
    expect(router.history.length).toBe(1);
  });

  it("switches from the keyboard and returns focus to the switcher", async () => {
    const { user, expectSelected } = await open("/notifications");
    screen.getByRole("button", { name: "alpha" }).focus();
    await user.keyboard("{Enter}");
    await screen.findByRole("menuitemradio", { name: /beta/ });
    await user.keyboard("beta{Enter}");

    await screen.findByRole("heading", { name: "Overview" });
    await settle();
    expectSelected(BETA);
    expect(screen.getByRole("button", { name: "beta" })).toHaveFocus();
  });

  it("keeps Create Blueprint and what it holds", async () => {
    const { router, user, switchTo, expectSelected } =
      await open("/blueprint/new");
    const name = screen.getByRole("textbox", { name: "Blueprint name" });
    await user.type(name, "site");
    await switchTo("beta");
    await settle();

    expectSelected(BETA);
    expect(router.state.location.pathname).toBe("/blueprint/new");
    expect(name).toBeInTheDocument();
    expect(name).toHaveValue("site");
  });

  // The wall for a workspace that refuses this sign-in must not hold the
  // person in it: Account Settings is open to them, and so is switching.
  it("leaves a workspace that refuses this sign-in", async () => {
    const { switchTo, expectSelected } = await open("/settings");
    act(() =>
      reportLoginRefusal({
        workspaceId: ALPHA.id,
        requirement: "twoFactor",
        organization: null,
      }),
    );
    const drawn: Node[] = [];
    const watch = new MutationObserver((records) =>
      drawn.push(...records.flatMap((record) => [...record.addedNodes])),
    );
    watch.observe(document.body, { childList: true, subtree: true });
    await switchTo("beta");

    expect(
      await screen.findByRole("heading", { name: "Overview" }),
    ).toBeInTheDocument();
    await settle();
    watch.disconnect();
    expectSelected(BETA);
    expect(screen.queryByRole("dialog")).toBeNull();
    // The wall never took the page's place on the way out, so the page was
    // not drawn again behind it.
    expect(drawn.map((node) => node.textContent)).not.toContain(
      "Account settings",
    );
  });
});

describe("cloning an environment group into another workspace", () => {
  async function cloneIntoBeta() {
    const opened = await open("/env-groups/evg-1");
    const { user, answers } = opened;
    await user.click(screen.getAllByRole("button", { name: /^Edit/ })[0]);
    await user.type(await screen.findByDisplayValue("FOO"), "_EDITED");
    await user.click(screen.getByRole("button", { name: "Clone Env Group" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("combobox", { name: "Workspace" }),
    );
    await user.click(await screen.findByRole("option", { name: "beta" }));
    answers.CloneEnvGroup = { cloneEnvGroup: envGroup("evg-2", BETA.id) };
    answers.EnvGroup = { envGroup: envGroup("evg-2", BETA.id) };
    await user.click(
      within(dialog).getByRole("button", { name: "Clone group" }),
    );
    return { ...opened, warning: await screen.findByRole("alertdialog") };
  }

  it("asks before an unsaved edit is left, and Keep editing keeps the workspace", async () => {
    const { router, user, warning, expectSelected } = await cloneIntoBeta();
    await user.click(
      within(warning).getByRole("button", { name: "Keep editing" }),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    await settle();

    expect(router.state.location.pathname).toBe("/env-groups/evg-1");
    expectSelected(ALPHA);
    expect(screen.getByDisplayValue("FOO_EDITED")).toBeInTheDocument();
  });

  it("opens the clone with its workspace selected once discarded", async () => {
    const { router, user, warning, expectSelected } = await cloneIntoBeta();
    await user.click(within(warning).getByRole("button", { name: /^Discard/ }));
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/env-groups/evg-2"),
    );
    await settle();

    expectSelected(BETA);
    expect(screen.getByText("evg-2")).toBeInTheDocument();
  });
});
