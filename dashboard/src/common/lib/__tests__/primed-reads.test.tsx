import { render, renderHook, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { ApolloProvider } from "@apollo/client/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import { overviewLoader } from "@/features/projects/lib/overview-route";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import {
  useSandboxGroup,
  useSandboxGroups,
} from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { useDocuments } from "@/features/documents/hooks/use-documents";
import { useMetricsStream } from "@/features/observability/hooks/use-metrics-stream";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";
import { useBuildSourcesList } from "@/features/build-sources/hooks/use-build-sources-list";
import { useBuildSource } from "@/features/build-sources/hooks/use-build-source";
import { useBuildSourceBuild } from "@/features/build-sources/hooks/use-build-source-builds";
import {
  useGitConnection,
  useGitConnections,
} from "@/features/git/hooks/use-git-connection";
import { useSidebarSessions } from "@/features/agent-sessions/hooks/use-sidebar-sessions";
import { useOverlappingDeployPolicy } from "@/features/workspaces/hooks/use-overlapping-deploy-policy";
import { useTeam } from "@/features/team/hooks/use-team";
import { useOwnerNotificationSettings } from "@/features/notifications/hooks/use-owner-notification-settings";
import { useNotificationOverrides } from "@/features/notifications/hooks/use-notification-overrides";
import { useNotificationSettings } from "@/features/notifications/hooks/use-notification-settings";
import {
  defaultPushNotificationSettings,
  usePushNotificationSettings,
} from "@/features/notifications/hooks/use-push-notification-settings";
import { NotificationSettingsPanel } from "@/features/notifications/components/notification-settings-panel";
import { PushNotificationSettingsPanel } from "@/features/notifications/components/push-notification-settings-panel";
import { useServices } from "@/features/services/hooks/use-services";
import { useAgentEnvironment } from "@/features/agent-environment/hooks/use-agent-environment";
import { useRegistryCredentials } from "@/features/registry-credentials/hooks/use-registry-credentials";
import { useRecovery } from "@/features/databases/hooks/use-recovery";
import { Route as SandboxGroupsRoute } from "@/routes/sandbox-groups";
import { Route as NewSandboxGroupRoute } from "@/routes/sandbox-group.new";
import { Route as EnvironmentSandboxGroupRoute } from "@/routes/project.$projectId_.environment.$environmentId.sandbox-group.new";
import { Route as SandboxGroupRoute } from "@/routes/sandbox-groups_.$sandboxGroupId";
import { Route as DocumentsRoute } from "@/routes/documents";
import { Route as ObservabilityRoute } from "@/routes/observability";
import { Route as BuildSourcesRoute } from "@/routes/build-sources";
import { Route as BuildSourceRoute } from "@/routes/build-sources_.$buildSourceId";
import { Route as BuildRoute } from "@/routes/build-sources_.$buildSourceId.builds.$buildId";
import { Route as AgentsRoute } from "@/routes/agents";
import { Route as WorkspaceSettingsRoute } from "@/routes/workspace.settings";
import { Route as RecoveryRoute } from "@/routes/databases.$databaseId.recovery";
import { Route as NotificationsRoute } from "@/routes/notifications";

// w36/m1149: a page whose route loader read its data mounts from that read,
// sending nothing more, and a caller no loader primes still reads afresh on
// mount. Each case runs the route's own loader over a real Apollo client and
// a fake bex-api that records every request, then mounts the page's hooks.

const workspace = vi.hoisted(() => ({ id: "tea-1" as string | null }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspace.id }),
}));
// The push form guards its unsaved edits with the router's blocker.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useBlocker: () => ({ status: "idle" }),
}));

const ANSWERS: Record<string, Answers> = {
  SandboxGroups: {
    sandboxGroups: [{ __typename: "SandboxGroup", id: "sbg-1", name: "a" }],
  },
  SandboxGroup: {
    sandboxGroup: { __typename: "SandboxGroup", id: "sbg-1", name: "a" },
  },
  Services: { services: [] },
  Projects: { projects: [] },
  Environments: {
    environments: [
      {
        __typename: "Environment",
        id: "evm-1",
        projectId: "prj-1",
        name: "Staging",
      },
    ],
  },
  Databases: { databases: [] },
  KeyValues: { keyValues: [] },
  LogStreamSettings: {},
  LogStreamEligibility: {},
  OtelIntegration: {},
  Documents: { documents: [] },
  BuildSources: { buildSources: [] },
  BuildSource: {
    buildSource: { __typename: "BuildSource", id: "bsr-1", name: "web" },
  },
  BuildSourceBuild: {
    build: { __typename: "Build", id: "bld-1", status: "succeeded" },
  },
  GitConnections: { gitConnections: [] },
  AgentSessions: { agentSessions: [] },
  Workspaces: {
    workspaces: [
      { __typename: "Workspace", id: "tea-1" },
      { __typename: "Workspace", id: "tea-2" },
    ],
  },
  WorkspaceOverlappingDeployPolicy: {},
  WorkspaceMembers: {},
  OwnerNotificationSettings: {},
  NotificationOverrides: { services: [] },
  AgentEnvironment: {},
  RegistryCredentialsWithCreators: { registryCredentials: [] },
  DatabaseRecoveryInfo: {},
  // Neither is the default, so a panel that shows them has read them.
  NotificationSettings: {
    notificationSettings: {
      __typename: "NotificationSettings",
      deployFailed: false,
    },
  },
  PushNotificationSettings: {
    pushNotificationsAvailable: true,
    webPushAvailable: true,
    pushEventUrgencies: [],
    pushNotificationSettings: {
      __typename: "PushNotificationSettings",
      ...defaultPushNotificationSettings,
      timeZone: "Asia/Tokyo",
    },
  },
};

type Loader = (args: unknown) => unknown;
const loaderOf = (route: { options: unknown }) =>
  (route.options as { loader: Loader }).loader;

const VERIFIED = {
  id: "ses-1",
  active: true,
  identity: {
    id: "usr-1",
    traits: { email: "qa@example.com" },
    verifiable_addresses: [{ value: "qa@example.com", verified: true }],
  },
} as unknown as Session;

function setup(answers: Parameters<typeof fakeBexApi>[0] = ANSWERS) {
  const api = fakeBexApi(answers);
  const context = {
    client: api.client,
    workspaceId: "tea-1",
    session: VERIFIED,
  };
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={api.client}>{children}</ApolloProvider>
  );
  /** What the hooks ask for once mounted, after the loader's own reads. */
  async function mount<T>(hooks: () => T) {
    const from = api.asked.length;
    const view = renderHook(hooks, { wrapper });
    await settle();
    return { view, asked: () => api.names().slice(from) };
  }
  return { api, context, mount };
}

type Context = ReturnType<typeof setup>["context"];

beforeEach(() => {
  workspace.id = "tea-1";
});

describe("a primed page mounts from its loader's read", () => {
  const cases: Array<{
    page: string;
    load: (context: Context) => unknown;
    usePrimed: () => unknown;
    reads: string[];
  }> = [
    {
      page: "/sandbox-groups",
      load: (context) =>
        loaderOf(SandboxGroupsRoute)({ context, cause: "enter" }),
      usePrimed: () => useSandboxGroups({ primed: true }),
      reads: ["SandboxGroups"],
    },
    {
      page: "/ (the overview's ungrouped sandbox groups)",
      load: (context) => overviewLoader({ context, cause: "enter" }),
      usePrimed: () => useSandboxGroups({ primed: true }),
      reads: [
        "Databases",
        "KeyValues",
        "Projects",
        "SandboxGroups",
        "Services",
      ],
    },
    {
      page: "/sandbox-group/new (the name it opens with)",
      load: (context) =>
        loaderOf(NewSandboxGroupRoute)({ context, cause: "enter" }),
      usePrimed: () => useSandboxGroups({ primed: true }),
      reads: ["Projects", "SandboxGroups"],
    },
    {
      page: "/project/$id/environment/$envId/sandbox-group/new",
      load: (context) =>
        loaderOf(EnvironmentSandboxGroupRoute)({
          context,
          params: { projectId: "prj-1", environmentId: "evm-1" },
          cause: "enter",
        }),
      usePrimed: () => useSandboxGroups({ primed: true }),
      reads: ["Environments", "Projects", "SandboxGroups"],
    },
    {
      page: "/sandbox-groups/$id",
      load: (context) =>
        loaderOf(SandboxGroupRoute)({
          context,
          params: { sandboxGroupId: "sbg-1" },
          cause: "enter",
        }),
      usePrimed: () => useSandboxGroup("sbg-1"),
      reads: ["SandboxGroup"],
    },
    {
      page: "/documents",
      load: (context) => loaderOf(DocumentsRoute)({ context, cause: "enter" }),
      usePrimed: () => useDocuments(),
      reads: ["Documents"],
    },
    {
      page: "/observability",
      load: (context) =>
        loaderOf(ObservabilityRoute)({ context, cause: "enter" }),
      usePrimed: () => [useMetricsStream(), useLogStreams({ primed: true })],
      reads: ["LogStreamSettings", "LogStreamEligibility", "OtelIntegration"],
    },
    {
      page: "/build-sources",
      load: (context) =>
        loaderOf(BuildSourcesRoute)({ context, cause: "enter" }),
      usePrimed: () => useBuildSourcesList({ primed: true }),
      reads: ["BuildSources", "Projects"],
    },
    {
      page: "/build-sources/$id",
      load: (context) =>
        loaderOf(BuildSourceRoute)({
          context,
          params: { buildSourceId: "bsr-1" },
          cause: "enter",
        }),
      usePrimed: () => useBuildSource("bsr-1", { primed: true }),
      reads: ["BuildSource"],
    },
    {
      page: "/build-sources/$id/builds/$buildId",
      load: (context) =>
        loaderOf(BuildRoute)({
          context,
          params: { buildSourceId: "bsr-1", buildId: "bld-1" },
          cause: "enter",
        }),
      usePrimed: () => useBuildSourceBuild("bsr-1", "bld-1"),
      reads: ["BuildSourceBuild"],
    },
    {
      page: "a create page's source picker",
      load: (context) =>
        prefetchCreatePage({ context, cause: "enter" }, { git: true }),
      usePrimed: () => [
        useGitConnection({ primed: true }),
        useGitConnections({ poll: false, primed: true }),
      ],
      reads: ["Projects", "GitConnections"],
    },
    {
      page: "/agents (the rail and the composer)",
      load: (context) =>
        loaderOf(AgentsRoute)({ context, cause: "enter", deps: {} }),
      usePrimed: () => useSidebarSessions(),
      reads: ["AgentSessions"],
    },
    {
      page: "/databases/$id/recovery",
      load: (context) =>
        loaderOf(RecoveryRoute)({
          context,
          params: { databaseId: "dpg-1" },
          cause: "enter",
        }),
      usePrimed: () => useRecovery("dpg-1"),
      reads: ["DatabaseRecoveryInfo"],
    },
    {
      page: "/notifications",
      load: (context) =>
        loaderOf(NotificationsRoute)({ context, cause: "enter" }),
      usePrimed: () => [
        useNotificationSettings(),
        usePushNotificationSettings(),
        useServices({ poll: false }),
      ],
      reads: ["NotificationSettings", "PushNotificationSettings", "Services"],
    },
  ];

  it.each(cases)("$page", async ({ load, usePrimed, reads }) => {
    const { api, context, mount } = setup();
    await load(context);
    expect(api.names().sort()).toEqual([...reads].sort());
    const { asked } = await mount(usePrimed);
    expect(asked()).toEqual([]);
  });

  it("/workspace/settings: the six reads every role may make, and nothing more on mount", async () => {
    const { api, context, mount } = setup();
    await loaderOf(WorkspaceSettingsRoute)({ context, cause: "enter" });
    const prefetched = [
      "AgentEnvironment",
      "NotificationOverrides",
      "OwnerNotificationSettings",
      "RegistryCredentialsWithCreators",
      "WorkspaceMembers",
      "WorkspaceOverlappingDeployPolicy",
    ];
    expect(api.names().sort()).toEqual(["Workspaces", ...prefetched].sort());
    expect(api.asked.find((r) => r.name === "WorkspaceMembers")).toEqual({
      name: "WorkspaceMembers",
      variables: { workspaceId: "tea-1" },
    });
    const { asked } = await mount(() => [
      useOverlappingDeployPolicy("tea-1"),
      useTeam("tea-1", { primed: true }),
      useOwnerNotificationSettings("tea-1", { primed: true }),
      useNotificationOverrides("tea-1"),
      useAgentEnvironment("tea-1", { primed: true }),
      useRegistryCredentials({ withCreators: true, primed: true }),
    ]);
    // The admin-only invites are Team's own read, never the loader's.
    expect(asked()).toEqual(["WorkspaceInvites"]);
  });
});

describe("a caller no loader primes reads afresh on mount", () => {
  it.each<{
    caller: string;
    useReads: () => unknown;
    load: (context: Context) => unknown;
    reads: string[];
  }>([
    {
      caller: "a project's environment cards",
      useReads: () => useSandboxGroups(),
      load: (context) =>
        loaderOf(SandboxGroupsRoute)({ context, cause: "enter" }),
      reads: ["SandboxGroups"],
    },
    {
      caller: "a service's or a datastore's log stream settings",
      useReads: () => useLogStreams(),
      load: (context) =>
        loaderOf(ObservabilityRoute)({ context, cause: "enter" }),
      reads: ["LogStreamSettings", "LogStreamEligibility"],
    },
    {
      caller: "⌘K and the other Build Sources lists",
      useReads: () => useBuildSourcesList(),
      load: (context) =>
        loaderOf(BuildSourcesRoute)({ context, cause: "enter" }),
      reads: ["BuildSources"],
    },
    {
      caller: "a service's linked Build Source",
      useReads: () => useBuildSource("bsr-1"),
      load: (context) =>
        loaderOf(BuildSourceRoute)({
          context,
          params: { buildSourceId: "bsr-1" },
          cause: "enter",
        }),
      reads: ["BuildSource"],
    },
    {
      caller: "Settings' Connect GitHub card",
      useReads: () => useGitConnections(),
      load: (context) =>
        prefetchCreatePage({ context, cause: "enter" }, { git: true }),
      reads: ["GitConnections"],
    },
    {
      caller: "a service's notifications row",
      useReads: () => useOwnerNotificationSettings("tea-1"),
      load: (context) =>
        loaderOf(WorkspaceSettingsRoute)({ context, cause: "enter" }),
      reads: ["OwnerNotificationSettings"],
    },
    {
      caller: "the composer's agent environment",
      useReads: () => useAgentEnvironment("tea-1"),
      load: (context) =>
        loaderOf(WorkspaceSettingsRoute)({ context, cause: "enter" }),
      reads: ["AgentEnvironment"],
    },
  ])("$caller", async ({ useReads, load, reads }) => {
    const { context, mount } = setup();
    // Even over a cache another page's loader just filled.
    await load(context);
    const { asked } = await mount(useReads);
    expect(asked()).toEqual(reads);
  });
});

describe("a prefetch caches no refused answer", () => {
  it("leaves the page's own read to ask, and to surface the refusal", async () => {
    // Under errorPolicy "all" the refused field's null would be cached
    // without its error, and a primed read would draw it as no groups.
    const { api, context, mount } = setup({
      ...ANSWERS,
      SandboxGroups: "refuse",
    });
    await loaderOf(SandboxGroupsRoute)({ context, cause: "enter" });
    expect(api.names()).toEqual(["SandboxGroups"]);
    const { view, asked } = await mount(() =>
      useSandboxGroups({ primed: true }),
    );
    expect(asked()).toEqual(["SandboxGroups"]);
    expect(view.result.current.error).toBeDefined();
  });
});

describe("a primed workspace read follows a workspace switched in place", () => {
  it("reads the new workspace afresh, though the cache holds an earlier answer", async () => {
    const { api, context, mount } = setup();
    // Both workspaces read this session: the switch's loader re-run is a
    // retained match, which answers from the cache and sends nothing.
    await loaderOf(SandboxGroupsRoute)({
      context: { ...context, workspaceId: "tea-2" },
      cause: "enter",
    });
    await loaderOf(SandboxGroupsRoute)({ context, cause: "enter" });
    const { view, asked } = await mount(() =>
      useSandboxGroups({ primed: true }),
    );
    expect(asked()).toEqual([]);

    workspace.id = "tea-2";
    view.rerender();
    await settle();

    expect(asked()).toEqual(["SandboxGroups"]);
    expect(api.asked.at(-1)?.variables).toEqual({ ownerId: "tea-2" });
  });
});

describe("/notifications paints the settings its loader read", () => {
  const enter = (context: Context) =>
    loaderOf(NotificationsRoute)({ context, cause: "enter" });
  const show = (context: Context) =>
    render(
      <ApolloProvider client={context.client}>
        <NotificationSettingsPanel />
        <PushNotificationSettingsPanel />
      </ApolloProvider>,
    );
  const emailSwitch = () => screen.queryByRole("switch", { name: "Failures" });
  const timeZone = () => screen.queryByLabelText("IANA timezone");
  const save = () =>
    screen.queryByRole("button", { name: "Save push settings" });

  it("shows both on the first paint, from one read of each", async () => {
    const { api, context } = setup();
    await enter(context);
    const { container } = show(context);
    // Before anything mounted could ask, or be answered.
    expect(container.querySelector("[data-slot='skeleton']")).toBeNull();
    expect(emailSwitch()).not.toBeChecked();
    expect(timeZone()).toHaveValue("Asia/Tokyo");

    await settle();
    expect(api.asked.filter((r) => r.name !== "Services")).toEqual([
      { name: "NotificationSettings", variables: { ownerId: "tea-1" } },
      { name: "PushNotificationSettings", variables: { ownerId: "tea-1" } },
    ]);
  });

  it.each([
    {
      setting: "email",
      refused: "NotificationSettings",
      title: "Couldn't load notification settings",
      control: emailSwitch,
      other: save,
    },
    {
      setting: "push",
      refused: "PushNotificationSettings",
      title: "Couldn't load push settings",
      control: save,
      other: emailSwitch,
    },
  ])(
    "shows a refused $setting read as an error, and on the next visit too",
    async ({ refused, title, control, other }) => {
      const { context } = setup({ ...ANSWERS, [refused]: "refuse" });
      // The page's own refused read must not leave the next visit a cached
      // null to draw as a form of defaults.
      for (let visit = 1; visit <= 2; visit++) {
        await enter(context);
        const { unmount } = show(context);
        expect(control()).toBeNull();
        await settle();
        expect(screen.getByText(title)).toBeInTheDocument();
        expect(control()).toBeNull();
        expect(other()).toBeInTheDocument();
        unmount();
      }
    },
  );

  it("reads the email setting afresh for a workspace switched in place", async () => {
    const { api, context, mount } = setup();
    await enter({ ...context, workspaceId: "tea-2" });
    await enter(context);
    const { view, asked } = await mount(() => useNotificationSettings());
    expect(asked()).toEqual([]);

    workspace.id = "tea-2";
    view.rerender();
    // The answer the cache holds stays on screen meanwhile.
    expect(view.result.current).toMatchObject({
      settings: { deployFailed: false },
      loading: false,
    });
    await settle();
    expect(asked()).toEqual(["NotificationSettings"]);
    expect(api.asked.at(-1)?.variables).toEqual({ ownerId: "tea-2" });
  });

  it("reads no email setting, and shows none, before a workspace is selected", async () => {
    const { api, context } = setup();
    workspace.id = null;
    await loaderOf(NotificationsRoute)({
      context: { ...context, workspaceId: null },
      cause: "enter",
    });
    show(context);
    await settle();
    expect(api.asked).toEqual([]);
    expect(emailSwitch()).toBeNull();
  });
});
