import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { DeployMode } from "@/graphql/schema-types";

const mockUseQuery = vi.fn();
const mockUseMutation = vi.fn();
const mockClientQuery = vi.fn();
const mockCacheModify = vi.fn();
const mockCacheIdentify = vi.fn(() => "EnvGroup:eg1");
const mockCacheEvict = vi.fn();
const mockCacheGC = vi.fn();

vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    query: mockClientQuery,
    cache: {
      modify: mockCacheModify,
      identify: mockCacheIdentify,
      evict: mockCacheEvict,
      gc: mockCacheGC,
    },
  }),
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
const toastWarning = vi.fn();

vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
    warning: (...args: unknown[]) => toastWarning(...args),
  },
}));

// Scoped to the switcher's selection (w6/m24), never a workspace the hook
// resolves itself — same seam useApiKeys/useServices use.
let currentWorkspaceId: string | null = "tea-1";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId }),
}));

import {
  useEnvGroup,
  useEnvGroups,
} from "@/features/env-groups/hooks/use-env-groups";
import {
  useEnvGroupEnvironmentPatch,
  useEnvGroupMutations,
  useEnvGroupVarMutations,
  useRevealEnvGroupSecretFile,
  useRevealEnvGroupVar,
} from "@/features/env-groups/hooks/use-env-group-mutations";

beforeEach(() => {
  mockUseQuery.mockReset();
  mockUseMutation.mockReset();
  mockClientQuery.mockReset();
  mockCacheModify.mockReset();
  mockCacheIdentify.mockReset().mockReturnValue("EnvGroup:eg1");
  mockCacheEvict.mockReset();
  mockCacheGC.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
  toastWarning.mockReset();
  currentWorkspaceId = "tea-1";
});

const wireGroup = {
  __typename: "EnvGroup" as const,
  id: "eg1",
  name: "shared",
  ownerId: "tea-1",
  environmentId: "env-prod",
  createdAt: "2026-07-15T12:00:00Z",
  updatedAt: "2026-07-15T13:00:00Z",
  revision: "egr1_test",
  availability: null,
  serviceLinks: ["web", null, "worker"],
  envVars: [{ key: "FOO" }, null, { key: null }],
  secretFiles: [{ name: "cert.pem" }, null],
};

describe("environment-group queries", () => {
  it("maps the nullable list shape to workspace group views", () => {
    mockUseQuery.mockReturnValue({
      data: {
        envGroups: [
          wireGroup,
          null,
          { __typename: "EnvGroup", id: null, name: "bad" },
        ],
      },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvGroups());

    expect(result.current.groups).toEqual([
      {
        id: "eg1",
        name: "shared",
        ownerId: "tea-1",
        environmentId: "env-prod",
        createdAt: "2026-07-15T12:00:00Z",
        updatedAt: "2026-07-15T13:00:00Z",
        revision: "egr1_test",
        availability: null,
        serviceLinks: ["web", "worker"],
        envVarKeys: ["FOO"],
        secretFileNames: ["cert.pem"],
      },
    ]);
  });

  it("treats an empty-string environmentId as null (w6/m48 defensive normalization)", () => {
    mockUseQuery.mockReturnValue({
      data: { envGroups: [{ ...wireGroup, environmentId: "" }] },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvGroups());

    expect(result.current.groups[0]?.environmentId).toBeNull();
  });

  it("returns an empty list instead of crashing on a null list", () => {
    mockUseQuery.mockReturnValue({
      data: { envGroups: null },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvGroups());

    expect(result.current.groups).toEqual([]);
    expect(result.current.loading).toBe(false);
  });

  it("keeps a cached empty list visible during a network refresh", () => {
    mockUseQuery.mockReturnValue({
      data: { envGroups: [] },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvGroups());

    expect(result.current.groups).toEqual([]);
    expect(result.current.loading).toBe(false);
  });

  it("sends the switcher's workspace as ownerId, skipped until it resolves", () => {
    currentWorkspaceId = null;
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvGroups());

    expect(mockUseQuery).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ variables: { ownerId: null }, skip: true }),
    );
    // Skip means loading stays true regardless of Apollo's own flag, so the
    // list page doesn't flash an empty state before the selection resolves.
    expect(result.current.loading).toBe(true);
  });

  it("maps one detail response and refetches the same shape", async () => {
    const refetch = vi.fn().mockResolvedValue({
      data: { envGroup: { ...wireGroup, name: "renamed" } },
    });
    mockUseQuery.mockReturnValue({
      data: { envGroup: wireGroup },
      loading: false,
      error: undefined,
      refetch,
    });

    const { result } = renderHook(() => useEnvGroup("eg1"));

    expect(result.current.group?.name).toBe("shared");
    await expect(result.current.refetch()).resolves.toMatchObject({
      id: "eg1",
      name: "renamed",
    });
  });

  it("treats an empty adapter detail object as not found", () => {
    mockUseQuery.mockReturnValue({
      data: { envGroup: { id: "", name: "" } },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useEnvGroup("missing"));

    expect(result.current.group).toBeNull();
  });

  it("sorts envVarKeys and secretFileNames naturally in useEnvGroups and useEnvGroup", () => {
    const raw = {
      ...wireGroup,
      envVars: [
        { key: "DBX" },
        { key: "DB_URL" },
        { key: "KEY_10" },
        { key: "KEY_2" },
      ],
      secretFiles: [
        { name: "DBX.pem" },
        { name: "DB_URL.pem" },
        { name: "KEY_10.pem" },
        { name: "KEY_2.pem" },
      ],
    };
    mockUseQuery.mockReturnValueOnce({
      data: { envGroups: [raw] },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result: list } = renderHook(() => useEnvGroups());
    expect(list.current.groups[0]?.envVarKeys).toEqual([
      "DB_URL",
      "DBX",
      "KEY_2",
      "KEY_10",
    ]);
    expect(list.current.groups[0]?.secretFileNames).toEqual([
      "DB_URL.pem",
      "DBX.pem",
      "KEY_2.pem",
      "KEY_10.pem",
    ]);

    mockUseQuery.mockReturnValueOnce({
      data: { envGroup: raw },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result: detail } = renderHook(() => useEnvGroup("eg1"));
    expect(detail.current.group?.envVarKeys).toEqual([
      "DB_URL",
      "DBX",
      "KEY_2",
      "KEY_10",
    ]);
    expect(detail.current.group?.secretFileNames).toEqual([
      "DB_URL.pem",
      "DBX.pem",
      "KEY_2.pem",
      "KEY_10.pem",
    ]);
  });
});

describe("useEnvGroupMutations", () => {
  it("creates a group, refetches, and returns the new stable id", async () => {
    const mutate = vi.fn().mockResolvedValue({
      data: { createEnvGroup: { id: "eg-new" } },
    });
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useEnvGroupMutations(refetch));
    let id: string | null = null;
    await act(async () => {
      id = await result.current.createGroup({
        name: "shared",
        envVars: [{ key: "TOKEN", value: "secret" }],
        secretFiles: [{ name: "ca.pem", content: "CERT" }],
        serviceIds: ["web"],
      });
    });

    expect(id).toBe("eg-new");
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        name: "shared",
        ownerId: "tea-1",
        envVars: [{ key: "TOKEN", value: "secret" }],
        secretFiles: [{ name: "ca.pem", content: "CERT" }],
        serviceIds: ["web"],
        // Omitting environmentId means workspace scope, which the hook sends
        // explicitly as null (w4/m111 t001) — the same wire meaning as before.
        environmentId: null,
      },
    });
    expect(refetch).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith("Created shared");
  });

  // w4/m206: a create whose answer was lost may still have been saved. The
  // list is re-read before the user can retry, and the create is not repeated.
  it("re-reads the list after a failed create, without creating again", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("timed out"));
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useEnvGroupMutations(refetch));
    let id: string | null = "unset";
    await act(async () => {
      id = await result.current.createGroup({
        name: "shared",
        envVars: [],
        secretFiles: [],
        serviceIds: [],
      });
    });

    expect(id).toBeNull();
    expect(mutate).toHaveBeenCalledTimes(1);
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(result.current.busy).toBe(false);
  });

  // w5/166: the description under the translated title relays a server
  // refusal, never the browser's untranslated "Failed to fetch".
  it("describes a refused rename with the server's reason and a transport failure with none", async () => {
    const mutate = vi
      .fn()
      .mockRejectedValueOnce(
        uncodedGraphQLError(
          'bad request: a group named "shared" already exists',
        ),
      )
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockRejectedValueOnce(codedGraphQLError("WRITE_OUTCOME_UNKNOWN"));
    mockUseMutation.mockImplementation(() => [mutate]);
    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue([])),
    );

    await act(async () => {
      await result.current.renameGroup("eg1", "shared");
    });
    expect(toastError).toHaveBeenLastCalledWith("Couldn't rename the group", {
      description: 'A group named "shared" already exists',
    });

    await act(async () => {
      await result.current.renameGroup("eg1", "shared");
    });
    expect(toastError).toHaveBeenLastCalledWith("Couldn't rename the group", {
      description: undefined,
    });

    // It may have been renamed, so the title does not say that it was not.
    await act(async () => {
      await result.current.renameGroup("eg1", "shared");
    });
    expect(toastError).toHaveBeenLastCalledWith(
      "Couldn't confirm this change",
      { description: expect.stringMatching(/^No answer came back in time\./) },
    );
  });

  it("refuses to create until the switcher's workspace resolves", async () => {
    currentWorkspaceId = null;
    const mutate = vi.fn();
    mockUseMutation.mockImplementation(() => [mutate]);

    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue([])),
    );
    let id: string | null = "unset";
    await act(async () => {
      id = await result.current.createGroup({
        name: "shared",
        envVars: [],
        secretFiles: [],
        serviceIds: [],
        environmentId: null,
      });
    });

    expect(id).toBeNull();
    expect(mutate).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledWith("Couldn't create shared");
  });

  // With no choice (the group page), bex-api applies Render's default mode,
  // and the toast states that rule for a link as for an unlink (w4/m740).
  it("links and unlinks a service in the default mode with its rule", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);

    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue([])),
    );
    await act(async () => {
      await result.current.linkGroup("eg1", "web");
    });
    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "eg1", serviceId: "web", deployMode: undefined },
    });
    const rule =
      "The service's configuration changed. A repo-backed service with auto-deploy off picks it up with its next deploy; any other service deploys it now.";
    expect(toastSuccess).toHaveBeenCalledWith(
      "Service linked",
      expect.objectContaining({ description: rule }),
    );

    await act(async () => {
      await result.current.unlinkGroup("eg1", "web");
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Service unlinked",
      expect.objectContaining({ description: rule }),
    );
  });

  // The Link control and the Unlink dialog send their choice's DeployMode and
  // toast as Render's: what was linked, then what the choice starts.
  it("sends the chosen mode and toasts what it starts", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);
    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue([])),
    );

    await act(async () => {
      await result.current.linkGroup("eg1", "web", {
        deployMode: DeployMode.BuildAndDeploy,
        groupName: "shared",
        target: { kind: "service", type: "web_service" },
        triggers: "deploy",
      });
    });
    expect(mutate).toHaveBeenLastCalledWith({
      variables: {
        id: "eg1",
        serviceId: "web",
        deployMode: "BUILD_AND_DEPLOY",
      },
    });
    expect(toastSuccess).toHaveBeenLastCalledWith(
      "Linked shared to this web service.",
      { description: "Triggering a deploy." },
    );

    await act(async () => {
      await result.current.linkGroup("eg1", "bds-1", {
        deployMode: DeployMode.BuildAndDeploy,
        groupName: "shared",
        target: { kind: "buildSource" },
        triggers: "build",
      });
    });
    expect(toastSuccess).toHaveBeenLastCalledWith(
      "Linked shared to this build source.",
      { description: "Triggering a build." },
    );

    await act(async () => {
      await result.current.unlinkGroup("eg1", "web", {
        deployMode: DeployMode.NoDeploy,
        groupName: "shared",
        target: { kind: "service", type: "web_service" },
        triggers: null,
      });
    });
    expect(mutate).toHaveBeenLastCalledWith({
      variables: { id: "eg1", serviceId: "web", deployMode: "NO_DEPLOY" },
    });
    expect(toastSuccess).toHaveBeenLastCalledWith(
      "Unlinked shared from this web service.",
      { description: undefined },
    );
  });

  // Render's toast names the kind of service it changed (`j` in its evcommon
  // chunk), and its Environment page then opens what the choice started
  // (`JO`): a service's deploy, a cron job's rebuild, a build source's build
  // (w4/773).
  it.each([
    {
      kind: "a web service",
      target: { kind: "service", type: "web_service" },
      mode: DeployMode.BuildAndDeploy,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this web service.",
      unlinked: "Unlinked shared from this web service.",
      to: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-1" },
      },
    },
    {
      kind: "a private service",
      target: { kind: "service", type: "private_service" },
      mode: DeployMode.DeployOnly,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this private service.",
      unlinked: "Unlinked shared from this private service.",
      to: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-1" },
      },
    },
    {
      kind: "a background worker",
      target: { kind: "service", type: "background_worker" },
      mode: DeployMode.DeployOnly,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this background worker.",
      unlinked: "Unlinked shared from this background worker.",
      to: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-1" },
      },
    },
    {
      kind: "a static site",
      target: { kind: "service", type: "static_site" },
      mode: DeployMode.BuildAndDeploy,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this static site.",
      unlinked: "Unlinked shared from this static site.",
      to: {
        to: "/static/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-1" },
      },
    },
    {
      kind: "a cron job's rebuild",
      target: { kind: "service", type: "cron_job" },
      mode: DeployMode.BuildAndDeploy,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this cron job.",
      unlinked: "Unlinked shared from this cron job.",
      to: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-1" },
      },
    },
    {
      kind: "a cron job's apply on next run",
      target: { kind: "service", type: "cron_job" },
      mode: DeployMode.DeployOnly,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this cron job.",
      unlinked: "Unlinked shared from this cron job.",
      to: null,
    },
    {
      kind: "a web service's Link only",
      target: { kind: "service", type: "web_service" },
      mode: DeployMode.NoDeploy,
      started: { deployId: null, buildId: null },
      linked: "Linked shared to this web service.",
      unlinked: "Unlinked shared from this web service.",
      to: null,
    },
    {
      kind: "a service of a type Render does not name",
      target: { kind: "service", type: "" },
      mode: DeployMode.DeployOnly,
      started: { deployId: "dep-1", buildId: null },
      linked: "Linked shared to this service.",
      unlinked: "Unlinked shared from this service.",
      to: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-1" },
      },
    },
    {
      kind: "a build source",
      target: { kind: "buildSource" },
      mode: DeployMode.BuildAndDeploy,
      started: { deployId: null, buildId: "bld-1" },
      linked: "Linked shared to this build source.",
      unlinked: "Unlinked shared from this build source.",
      to: {
        to: "/build-sources/$buildSourceId/builds/$buildId",
        params: { buildSourceId: "srv-1", buildId: "bld-1" },
      },
    },
  ] as const)(
    "names $kind and opens what it started",
    async ({ target, mode, started, linked, unlinked, to }) => {
      mockUseMutation.mockImplementation(() => [
        vi.fn().mockResolvedValue({
          data: { linkEnvGroup: started, unlinkEnvGroup: started },
        }),
      ]);
      const open = vi.fn();
      const openStarted = vi.fn(() => open);
      const { result } = renderHook(() =>
        useEnvGroupMutations(vi.fn().mockResolvedValue([]), { openStarted }),
      );
      const choice = {
        deployMode: mode,
        groupName: "shared",
        target,
        triggers: null,
      };

      await act(async () => {
        await result.current.linkGroup("eg1", "srv-1", choice);
      });
      expect(toastSuccess).toHaveBeenLastCalledWith(linked, {
        description: undefined,
      });
      // The page is captured as the change is sent (Render's
      // captureStartPath), and opens only what was started.
      expect(openStarted).toHaveBeenCalledTimes(1);
      if (to) expect(open).toHaveBeenCalledWith(to);
      else expect(open).not.toHaveBeenCalled();

      open.mockClear();
      await act(async () => {
        await result.current.unlinkGroup("eg1", "srv-1", choice);
      });
      expect(toastSuccess).toHaveBeenLastCalledWith(unlinked, {
        description: undefined,
      });
      if (to) expect(open).toHaveBeenCalledWith(to);
      else expect(open).not.toHaveBeenCalled();
    },
  );

  // The group page links with no choice and stays where it is, and a refused
  // link opens nothing.
  it("opens nothing for a link with no choice or a refused one", async () => {
    const mutate = vi.fn().mockResolvedValue({
      data: { linkEnvGroup: { deployId: "dep-1", buildId: null } },
    });
    mockUseMutation.mockImplementation(() => [mutate]);
    const open = vi.fn();
    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue([]), {
        openStarted: () => open,
      }),
    );
    await act(async () => {
      await result.current.linkGroup("eg1", "srv-1");
    });
    mutate.mockRejectedValueOnce(new Error("billing refused"));
    await act(async () => {
      await result.current.linkGroup("eg1", "srv-1", {
        deployMode: DeployMode.BuildAndDeploy,
        groupName: "shared",
        target: { kind: "service", type: "web_service" },
        triggers: "deploy",
      });
    });
    expect(open).not.toHaveBeenCalled();
  });

  // bex-api links before it rebuilds, so a refused rebuild still left the
  // link: the list is read again before the error is shown.
  it("re-reads the groups when a link is refused", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("billing refused"));
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue([]);
    const { result } = renderHook(() => useEnvGroupMutations(refetch));

    let ok = true;
    await act(async () => {
      ok = await result.current.linkGroup("eg1", "web");
    });
    expect(ok).toBe(false);
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(toastError).toHaveBeenCalled();
  });

  // Render's warnings stay until dismissed (`autoDismiss: false`).
  const untilDismissed = { duration: Infinity, closeButton: true };

  // A change that stood but whose rebuild bex-api refused answers the refusal
  // beside it, and reads as Render's "Linked … We weren't able to trigger a
  // deploy. <reason>": the list is read again, and nothing opens (w4/777).
  it.each([
    {
      kind: "a web service's link",
      linked: true,
      choice: {
        deployMode: DeployMode.BuildAndDeploy,
        groupName: "shared",
        target: { kind: "service", type: "web_service", name: "web-app" },
        triggers: "deploy",
      },
      title: "Linked shared to this web service.",
      line: "We weren't able to trigger a deploy. Workspace billing enforcement is active",
    },
    {
      kind: "a cron job's unlink",
      linked: false,
      choice: {
        deployMode: DeployMode.BuildAndDeploy,
        groupName: "shared",
        target: { kind: "service", type: "cron_job", name: "nightly" },
        triggers: "build",
      },
      title: "Unlinked shared from this cron job.",
      line: "We weren't able to trigger a build. Workspace billing enforcement is active",
    },
    {
      kind: "a build source's link and rebuild",
      linked: true,
      choice: {
        deployMode: DeployMode.BuildAndDeploy,
        groupName: "shared",
        target: { kind: "buildSource", name: "builder" },
        triggers: "build",
      },
      title: "Linked shared to this build source.",
      line: "We weren't able to trigger a build. Workspace billing enforcement is active",
    },
    {
      kind: "the group page's link",
      linked: true,
      choice: undefined,
      title: "Service linked",
      line: "We weren't able to trigger a deploy. Workspace billing enforcement is active",
    },
  ] as const)(
    "warns as Render's when $kind stood and its rebuild was refused",
    async ({ linked, choice, title, line }) => {
      const answered = {
        deployId: null,
        buildId: null,
        rolloutError: "workspace billing enforcement is active",
      };
      mockUseMutation.mockImplementation(() => [
        vi.fn().mockResolvedValue({
          data: { linkEnvGroup: answered, unlinkEnvGroup: answered },
        }),
      ]);
      const refetch = vi.fn().mockResolvedValue([]);
      const open = vi.fn();
      const { result } = renderHook(() =>
        useEnvGroupMutations(refetch, { openStarted: () => open }),
      );

      let ok = false;
      await act(async () => {
        ok = linked
          ? await result.current.linkGroup("eg1", "srv-1", choice)
          : await result.current.unlinkGroup("eg1", "srv-1", choice);
      });
      // The change stood: the control resets and the dialog closes.
      expect(ok).toBe(true);
      expect(refetch).toHaveBeenCalledTimes(1);
      expect(toastWarning).toHaveBeenCalledWith(title, {
        description: line,
        ...untilDismissed,
      });
      expect(toastSuccess).not.toHaveBeenCalled();
      expect(toastError).not.toHaveBeenCalled();
      expect(open).not.toHaveBeenCalled();
    },
  );

  // A link or unlink that did not happen reads as Render's "We weren't able to
  // link <group> to <service>. Refresh and try again?", with bex-api's reason
  // beneath it when it gave one (w4/777).
  it("warns as Render's when a link or unlink is refused", async () => {
    const mutate = vi.fn();
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue([]);
    const { result } = renderHook(() => useEnvGroupMutations(refetch));
    const choice = {
      deployMode: DeployMode.DeployOnly,
      groupName: "shared",
      target: { kind: "service", type: "web_service", name: "web-app" },
      triggers: "deploy",
    } as const;

    mutate.mockRejectedValueOnce(
      uncodedGraphQLError(
        "bad request: environment group shared belongs to another environment",
      ),
    );
    let ok = true;
    await act(async () => {
      ok = await result.current.linkGroup("eg1", "srv-1", choice);
    });
    expect(ok).toBe(false);
    expect(toastWarning).toHaveBeenLastCalledWith(
      "We weren't able to link shared to web-app. Refresh and try again?",
      {
        description: "Environment group shared belongs to another environment",
        ...untilDismissed,
      },
    );

    // A protected environment's refusal names it as the disabled control does.
    mutate.mockRejectedValueOnce(
      codedGraphQLError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED"),
    );
    await act(async () => {
      await result.current.unlinkGroup("eg1", "srv-1", choice);
    });
    expect(toastWarning).toHaveBeenLastCalledWith(
      "We weren't able to unlink shared from web-app. Refresh and try again?",
      { description: "This action is limited to admins.", ...untilDismissed },
    );

    // A transport failure has no reason to give; a build source is named.
    mutate.mockRejectedValueOnce(new Error("Failed to fetch"));
    await act(async () => {
      await result.current.linkGroup("eg1", "bds-1", {
        ...choice,
        deployMode: DeployMode.NoDeploy,
        target: { kind: "buildSource", name: "builder" },
        triggers: null,
      });
    });
    expect(toastWarning).toHaveBeenLastCalledWith(
      "We weren't able to link shared to builder. Refresh and try again?",
      { description: undefined, ...untilDismissed },
    );
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("evicts cached Environment memberships after moving a group and names the destination in the toast", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() => useEnvGroupMutations(refetch));

    await act(async () => {
      await result.current.moveGroup("eg1", "env-prod", {
        groupName: "shared",
        destination: {
          kind: "environment",
          environmentName: "Production",
          projectName: "storefront",
        },
      });
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "eg1", environmentId: "env-prod" },
    });
    expect(mockCacheEvict).toHaveBeenCalledWith({
      id: "ROOT_QUERY",
      fieldName: "environments",
    });
    expect(refetch).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenLastCalledWith(
      "Moved shared into the Production environment of storefront.",
    );

    await act(async () => {
      await result.current.moveGroup("eg1", null, {
        groupName: "shared",
        destination: { kind: "workspace", workspaceName: "Acme" },
      });
    });
    expect(toastSuccess).toHaveBeenLastCalledWith("Moved shared to Acme.");
  });

  // w1/191: Render's server refuses moving a group out of its environment
  // while a service there links it, and its dashboard words the refusal.
  it("says in Render's words why a linked service keeps a group where it is", async () => {
    const mutate = vi.fn().mockRejectedValueOnce(
      codedGraphQLError("ENV_GROUP_MOVE_LINKED_SERVICES", {
        serviceIds: ["srv-1"],
      }),
    );
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() => useEnvGroupMutations(refetch));

    let ok = true;
    await act(async () => {
      ok = await result.current.moveGroup("eg1", null);
    });

    expect(ok).toBe(false);
    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "eg1", environmentId: "" },
    });
    expect(toastError).toHaveBeenLastCalledWith("Couldn't move the group", {
      description:
        "Cannot move environment group since it has linked services in this environment. Consider cloning the environment group into the environment instead.",
    });
    expect(refetch).not.toHaveBeenCalled();
  });

  it("invalidates the destination list after a server-side clone and names the destination in the toast", async () => {
    const mutate = vi.fn().mockResolvedValue({
      data: { cloneEnvGroup: { id: "eg-clone" } },
    });
    mockUseMutation.mockImplementation(() => [mutate]);
    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue(undefined)),
    );
    let cloneID: string | null = null;

    await act(async () => {
      cloneID = await result.current.cloneGroup("eg1", "copy", "tea-2", null, {
        groupName: "shared",
        destination: { kind: "workspace", workspaceName: "Tea Two" },
      });
    });

    expect(cloneID).toBe("eg-clone");
    expect(mockCacheEvict).toHaveBeenCalledWith({
      id: "ROOT_QUERY",
      fieldName: "envGroups",
      args: { ownerId: "tea-2" },
    });
    expect(mockCacheEvict).not.toHaveBeenCalledWith({
      id: "ROOT_QUERY",
      fieldName: "environments",
    });
    expect(toastSuccess).toHaveBeenLastCalledWith(
      "Cloned shared to Tea Two as copy.",
    );

    await act(async () => {
      await result.current.cloneGroup("eg1", "copy-prod", "tea-1", "env-prod", {
        groupName: "shared",
        destination: {
          kind: "environment",
          environmentName: "Production",
          projectName: "storefront",
        },
      });
    });
    expect(mockCacheEvict).toHaveBeenCalledWith({
      id: "ROOT_QUERY",
      fieldName: "environments",
    });
    expect(toastSuccess).toHaveBeenLastCalledWith(
      "Cloned shared into the Production environment of storefront as copy-prod.",
    );
  });

  it("surfaces a delete failure and does not refetch", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("forbidden"));
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue([]);

    const { result } = renderHook(() => useEnvGroupMutations(refetch));
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.deleteGroup("eg1");
    });

    expect(ok).toBe(false);
    expect(toastError).toHaveBeenCalledWith("Couldn't delete the group");
    expect(refetch).not.toHaveBeenCalled();
  });

  it("does not misreport a successful delete when a list refresh fails", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockRejectedValue(new Error("network down"));

    const { result } = renderHook(() => useEnvGroupMutations(refetch));
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.deleteGroup("eg1", "shared");
    });

    expect(ok).toBe(true);
    expect(mockCacheModify).toHaveBeenCalled();
    expect(mockCacheEvict).toHaveBeenCalledWith({ id: "EnvGroup:eg1" });
    expect(mockCacheEvict).toHaveBeenCalledWith({
      id: "ROOT_QUERY",
      fieldName: "environments",
    });
    expect(mockCacheGC).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith("Deleted shared.");
    expect(toastError).not.toHaveBeenCalled();
  });

  // w4/m111 t001: an in-Environment create passes its scope through, so the
  // group is minted in that Environment with its links attached — one
  // mutation, instead of create-unlinked -> Move -> link.
  it("sends the picked Environment scope through to the mutation", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createEnvGroup: { id: "eg-scoped" } } });
    mockUseMutation.mockImplementation(() => [mutate]);

    const { result } = renderHook(() =>
      useEnvGroupMutations(vi.fn().mockResolvedValue([])),
    );
    await act(async () => {
      await result.current.createGroup({
        name: "qa-evg",
        envVars: [],
        secretFiles: [],
        serviceIds: ["srv-qa"],
        environmentId: "evm-qa",
      });
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: expect.objectContaining({
        environmentId: "evm-qa",
        serviceIds: ["srv-qa"],
      }),
    });
  });
});

describe("sensitive value reveal", () => {
  it("reveals one variable value without putting it on the list query", async () => {
    mockClientQuery.mockResolvedValue({
      data: { envGroupVar: { value: "secret" } },
    });
    const { result } = renderHook(() => useRevealEnvGroupVar("eg1"));

    await expect(result.current("TOKEN")).resolves.toBe("secret");
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { id: "eg1", key: "TOKEN" },
        fetchPolicy: "no-cache",
      }),
    );
  });

  // A row shows and copies what comes back (w1/255).
  it("fails a reveal whose answer carries nothing", async () => {
    mockClientQuery.mockResolvedValue({
      data: { envGroupVar: null, envGroupSecretFile: null },
    });
    const value = renderHook(() => useRevealEnvGroupVar("eg1"));
    const file = renderHook(() => useRevealEnvGroupSecretFile("eg1"));

    await expect(value.result.current("TOKEN")).rejects.toThrow();
    await expect(file.result.current("cert.pem")).rejects.toThrow();
  });

  it("reveals one secret-file body on demand", async () => {
    mockClientQuery.mockResolvedValue({
      data: { envGroupSecretFile: { content: "pem" } },
    });
    const { result } = renderHook(() => useRevealEnvGroupSecretFile("eg1"));

    await expect(result.current("cert.pem")).resolves.toBe("pem");
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { id: "eg1", name: "cert.pem" },
        fetchPolicy: "no-cache",
      }),
    );
  });
});

describe("useEnvGroupVarMutations", () => {
  it("supports the existing replace-all contract and refetches", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);
    const refetch = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() =>
      useEnvGroupVarMutations("eg1", refetch),
    );

    await act(async () => {
      await result.current.setVars([
        { key: "A", value: "one" },
        { key: "B", value: "two" },
      ]);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "eg1",
        envVars: [
          { key: "A", value: "one" },
          { key: "B", value: "two" },
        ],
      },
    });
    expect(refetch).toHaveBeenCalled();
  });

  it("preserves generated-value intent instead of sending an empty literal", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);
    const { result } = renderHook(() =>
      useEnvGroupVarMutations("eg1", vi.fn().mockResolvedValue(undefined)),
    );

    await act(async () => {
      await result.current.setVar("TOKEN", "", true);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "eg1",
        key: "TOKEN",
        value: undefined,
        generateValue: true,
      },
    });
    expect(toastSuccess).toHaveBeenCalledWith("Saved TOKEN");
  });

  it("mentions rollout only when an immediate write has linked services", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation(() => [mutate]);
    const { result } = renderHook(() =>
      useEnvGroupVarMutations(
        "eg1",
        vi.fn().mockResolvedValue(undefined),
        true,
      ),
    );

    await act(async () => {
      await result.current.setVar("TOKEN", "literal");
    });

    expect(toastSuccess).toHaveBeenCalledWith(
      "Saved TOKEN",
      expect.objectContaining({
        description:
          "Linked services are redeploying to apply the change, except a repo-backed service with auto-deploy off, which picks it up with its next deploy.",
      }),
    );
  });
});

describe("useEnvGroupEnvironmentPatch", () => {
  it("sends the draft's base revision and answers bex-api's reason", async () => {
    const mutate = vi.fn().mockResolvedValueOnce({
      data: {
        patchEnvGroupEnvironment: {
          revision: "egr1_next",
          affectedServiceIds: ["web"],
          failedServiceIds: ["web"],
          rolledOut: false,
          rolloutError: "billing is enforced for this workspace",
        },
      },
    });
    mockUseMutation.mockImplementation(() => [mutate, { loading: false }]);
    const refetch = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() =>
      useEnvGroupEnvironmentPatch("eg1", refetch),
    );

    let saved: Awaited<ReturnType<typeof result.current.save>> | undefined;
    await act(async () => {
      saved = await result.current.save(
        {
          envVars: [{ key: "TOKEN", generateValue: true }],
          secretFiles: [{ name: "old.pem", delete: true }],
        },
        "rebuild",
        "egr1_initial",
      );
    });
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "eg1",
        envVars: [{ key: "TOKEN", generateValue: true }],
        secretFiles: [{ name: "old.pem", delete: true }],
        saveMode: "rebuild",
        expectedRevision: "egr1_initial",
      },
    });
    expect(refetch).toHaveBeenCalledTimes(1);
    expect(saved).toMatchObject({
      failedServiceIds: ["web"],
      rolloutError: "billing is enforced for this workspace",
    });
  });

  // w4/m161: bex-api treats an omitted expectedRevision as an unchecked write,
  // so a draft without a base must never reach the wire as null.
  it("refuses a save without a base revision instead of sending an unchecked write", async () => {
    const mutate = vi.fn();
    mockUseMutation.mockImplementation(() => [mutate, { loading: false }]);
    const refetch = vi.fn();
    const { result } = renderHook(() =>
      useEnvGroupEnvironmentPatch("eg1", refetch),
    );

    await act(async () => {
      await expect(
        result.current.save(
          { envVars: [{ key: "TOKEN", value: "x" }], secretFiles: [] },
          "save_only",
          undefined,
        ),
      ).rejects.toThrow("no base revision");
    });
    expect(mutate).not.toHaveBeenCalled();
    expect(refetch).not.toHaveBeenCalled();
  });
});

// w4/805: the editor names a deploying choice whatever each linked service
// did, as Render's `Lt` does, so only a refused deploy reaches it. The hook
// reads bex-api's nullable failure list as a list of ids.
describe("useEnvGroupEnvironmentPatch failure list (w4/805)", () => {
  it.each([
    ["no failure", [], []],
    ["a null list", null, []],
    ["a refused deploy", ["bad", null], ["bad"]],
  ] as const)("%s", async (_name, failed, expected) => {
    const mutate = vi.fn().mockResolvedValue({
      data: {
        patchEnvGroupEnvironment: {
          revision: "egr1_next",
          failedServiceIds: failed,
        },
      },
    });
    mockUseMutation.mockImplementation(() => [mutate, { loading: false }]);
    const { result } = renderHook(() =>
      useEnvGroupEnvironmentPatch("eg1", vi.fn().mockResolvedValue(undefined)),
    );
    let out: Awaited<ReturnType<typeof result.current.save>> | undefined;
    await act(async () => {
      out = await result.current.save(
        { envVars: [{ key: "A", value: "1" }], secretFiles: [] },
        "deploy",
        "egr1_base",
      );
    });
    expect(out!.failedServiceIds).toEqual(expected);
  });
});
