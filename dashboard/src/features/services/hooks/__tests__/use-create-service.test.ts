import { describe, it, expect, vi, beforeEach } from "vitest";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { renderHook, act } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

// The workspace a create lands in is the switcher's selection (WorkspaceProvider),
// never one the hook resolves itself — w6/m14.
let currentWorkspaceId: string | null = "tea-1";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId }),
}));

import {
  useCreateService,
  type CreateServiceResult,
} from "@/features/services/hooks/use-create-service";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
  currentWorkspaceId = "tea-1";
});

describe("useCreateService", () => {
  it("sends the switcher's workspace as ownerId", async () => {
    const mutate = vi.fn().mockResolvedValue({
      data: {
        createService: { id: "srv-1", latestDeployId: "dep-first" },
      },
    });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result } = renderHook(() => useCreateService());
    let created: CreateServiceResult | null | undefined;
    await act(async () => {
      created = await result.current.create({
        name: "web",
        type: "web_service",
        environmentId: "env-production",
        image: "nginx",
        registryCredentialId: "rgc-private",
        runtime: "node",
        buildCommand: "npm ci",
        startCommand: "npm start",
        secretFiles: [{ name: "credentials.json", content: "secret" }],
      });
    });

    expect(created).toEqual({ id: "srv-1", deployId: "dep-first" });
    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: expect.objectContaining({
          name: "web",
          ownerId: "tea-1",
          type: "web_service",
          environmentId: "env-production",
          image: "nginx",
          registryCredentialId: "rgc-private",
          runtime: "node",
          buildCommand: "npm ci",
          startCommand: "npm start",
          secretFiles: [{ name: "credentials.json", content: "secret" }],
        }),
      }),
    );
    expect(toastSuccess).toHaveBeenCalledWith("Deploying web…");
  });

  it("threads Dockerfile Path through the createService mutation", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createService: { id: "srv-docker" } } });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({
        name: "docker-web",
        type: "web_service",
        repo: "https://github.com/x/mono",
        runtime: "docker",
        dockerfilePath: "docker/Dockerfile.prod",
        startCommand: "bin/server",
      });
    });

    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: expect.objectContaining({
          runtime: "docker",
          dockerfilePath: "docker/Dockerfile.prod",
          startCommand: "bin/server",
        }),
      }),
    );
  });

  it("forwards command bytes to createService unchanged (w8/m68)", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createService: { id: "srv-cmd" } } });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);
    const cmd = "printf '%s' tail\\ ";

    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({
        name: "tail",
        type: "cron_job",
        repo: "https://github.com/x/mono",
        runtime: "node",
        buildCommand: cmd,
        startCommand: cmd,
        schedule: "*/5 * * * *",
        command: cmd,
      });
    });

    const { variables } = mutate.mock.calls[0][0];
    expect(variables.buildCommand).toBe(cmd);
    expect(variables.startCommand).toBe(cmd);
    expect(variables.command).toBe(cmd);
  });

  it("follows a workspace switch — the next create carries the new ownerId", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createService: { id: "srv-2" } } });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result, rerender } = renderHook(() => useCreateService());
    currentWorkspaceId = "tea-2";
    rerender();

    await act(async () => {
      await result.current.create({ name: "web" });
    });

    expect(mutate.mock.calls[0][0].variables.ownerId).toBe("tea-2");
  });

  it("refuses to create until the workspace selection resolves", async () => {
    const mutate = vi.fn();
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);
    currentWorkspaceId = null;

    const { result } = renderHook(() => useCreateService());
    let created: CreateServiceResult | null | undefined;
    await act(async () => {
      created = await result.current.create({ name: "web" });
    });

    // Sending a null ownerId would silently create in the caller's default
    // workspace — the very bug this wiring exists to prevent.
    expect(mutate).not.toHaveBeenCalled();
    expect(created).toBeNull();
    expect(toastError).toHaveBeenCalledWith(
      "Couldn't create web. Please try again.",
    );
  });

  it("does not invent a name-based id when the create response omits its id", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createService: { id: null } } });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result } = renderHook(() => useCreateService());
    let created: CreateServiceResult | null | undefined;
    await act(async () => {
      created = await result.current.create({ name: "friendly-web" });
    });

    expect(created).toBeNull();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledWith(
      "Couldn't create friendly-web. Please try again.",
    );
  });

  // w6/m49 regression: services is the control case — its name-conflict
  // detection moved from message-matching ("already in use") onto the shared
  // extensions.code mechanism (w6/m49/t001), and this must not change the
  // outward behavior: nameConflict still flips true, inline, no toast.
  it("still sets nameConflict inline on a name-conflict error (control case, w6/m49)", async () => {
    const mutate = vi.fn().mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message: 'name "web" is already in use',
            extensions: { code: "CONFLICT" },
          },
        ],
      }),
    );
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "web" });
    });

    expect(result.current.nameConflict).toBe(true);
    expect(toastError).not.toHaveBeenCalled();
  });

  // w1/m145: every other refusal bex-api answers with is toasted in its own
  // words — "Please try again" never fixed a schedule the server can't run.
  it("toasts bex-api's own reason for a non-conflict refusal", async () => {
    const mutate = vi.fn().mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message:
              "bad request: schedule must be a valid 5-field cron expression (e.g. '0 * * * *')",
          },
        ],
      }),
    );
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "nightly", type: "cron_job" });
    });

    expect(result.current.nameConflict).toBe(false);
    expect(result.current.capLimit).toBeNull();
    expect(toastError).toHaveBeenCalledWith(
      "Schedule must be a valid 5-field cron expression (e.g. '0 * * * *')",
    );
  });

  it("keeps the generic toast when the request never got an answer (control case, w6/m49)", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("network error"));
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);

    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "web" });
    });

    expect(result.current.nameConflict).toBe(false);
    expect(toastError).toHaveBeenCalledWith(
      "Couldn't create web. Please try again.",
    );
  });
});

// The workspace cap is recognized by its code, WORKSPACE_RESOURCE_LIMIT, not by
// "workspace is limited" in its wording; its own message fills the cap dialog
// (w5/m130).
describe("useCreateService at the workspace cap", () => {
  const cap =
    "workspace is limited to 1 service; delete an existing service to create another";

  it("opens the cap dialog with the refusal's message", async () => {
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          codedGraphQLError("WORKSPACE_RESOURCE_LIMIT", { limit: 1 }, cap),
        ),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "web", type: "web_service" });
    });
    expect(result.current.capLimit).toBe(cap);
    expect(toastError).not.toHaveBeenCalled();
  });

  it("does not read the cap from the wording alone", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(uncodedGraphQLError(cap)),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "web", type: "web_service" });
    });
    expect(result.current.capLimit).toBeNull();
    expect(toastError).toHaveBeenCalledTimes(1);
  });
});

// Spent Free instance hours are recognized by their code,
// FREE_INSTANCE_HOURS_EXHAUSTED, and become the create form's own error, as on
// Render, never a toast (w4/m725).
describe("useCreateService with the Free instance hours spent", () => {
  const exhausted =
    "free tier usage quota has been exhausted: this workspace has used its Free instance hours for this month; select a paid compute plan to continue";

  it("flags the form instead of toasting, and clears on the next attempt", async () => {
    const mutate = vi
      .fn()
      .mockRejectedValueOnce(
        codedGraphQLError(
          "FREE_INSTANCE_HOURS_EXHAUSTED",
          { month: "2026-11" },
          exhausted,
        ),
      )
      .mockResolvedValueOnce({ data: { createService: { id: "srv-paid" } } });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);
    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "web", plan: "free" });
    });
    expect(result.current.freeHoursExhausted).toBe(true);
    expect(result.current.capLimit).toBeNull();
    expect(toastError).not.toHaveBeenCalled();

    await act(async () => {
      await result.current.create({ name: "web", plan: "starter" });
    });
    expect(result.current.freeHoursExhausted).toBe(false);
  });

  it("does not read it from the wording alone", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(uncodedGraphQLError(exhausted)),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.create({ name: "web", plan: "free" });
    });
    expect(result.current.freeHoursExhausted).toBe(false);
    expect(toastError).toHaveBeenCalledTimes(1);
  });
});

// w1/192: a workspace's first create asks bex-api for the create as a dry run
// before it makes its project.
describe("useCreateService dryRun", () => {
  const input = {
    name: "web",
    type: "web_service",
    image: "nginx",
    plan: "starter",
    envVars: [],
  };

  it("sends the create's own variables as a dry run, kept out of the cache", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createService: { id: "srv-1" } } });
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);
    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await result.current.dryRun(input);
      await result.current.create(input);
    });
    const [[asked], [created]] = mutate.mock.calls;
    expect(asked).toEqual({
      variables: { ...created.variables, dryRun: true },
      fetchPolicy: "no-cache",
    });
    expect(created.variables).not.toHaveProperty("dryRun");
    expect(asked.variables.envVars).toBeUndefined();
    expect(toastSuccess).toHaveBeenCalledOnce(); // the create's, not the dry run's
  });

  it("hands its refusal back, and shows nothing", async () => {
    const refusal = codedGraphQLError("payment_info_required");
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(refusal),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateService());
    await act(async () => {
      await expect(result.current.dryRun(input)).rejects.toBe(refusal);
    });
    expect(toastError).not.toHaveBeenCalled();
    expect(result.current.capLimit).toBeNull();
  });

  it("sends nothing before the workspace is known", async () => {
    currentWorkspaceId = null;
    const mutate = vi.fn();
    mockUseMutation.mockReturnValue([mutate, { loading: false }]);
    const { result } = renderHook(() => useCreateService());
    await act(() => result.current.dryRun(input));
    expect(mutate).not.toHaveBeenCalled();
  });
});
