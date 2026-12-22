import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act } from "@testing-library/react";
import { useTriggerDeploy } from "@/features/services/hooks/use-trigger-deploy";
import { uncodedGraphQLError } from "@/test/mocks/apollo";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
const toastInfo = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    info: (...a: unknown[]) => toastInfo(...a),
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
  toastInfo.mockReset();
});

describe("useTriggerDeploy", () => {
  it("resolves the new deploy's id on success (w9/m1/t004 — callers navigate to it)", async () => {
    const triggerDeploy = vi.fn().mockResolvedValue({
      data: {
        triggerDeploy: { id: "dep-new-1", status: "update_in_progress" },
      },
    });
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = null;
    await act(async () => {
      id = await result.current.trigger("web");
    });

    expect(id).toBe("dep-new-1");
    expect(toastSuccess).toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });

  it("resolves null and toasts an error on a rejected trigger — never a deploy id to navigate to", async () => {
    const triggerDeploy = vi
      .fn()
      .mockRejectedValue(new Error("service is suspended"));
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = "dep-should-be-overwritten";
    await act(async () => {
      id = await result.current.trigger("web");
    });

    expect(id).toBeNull();
    expect(toastError).toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  // Manual Deploy's toasts: the success, and a failure that closes itself.
  it("toasts a success, and a failure that closes itself, by default", async () => {
    const triggerDeploy = vi
      .fn()
      .mockResolvedValueOnce({ data: { triggerDeploy: { id: "dep-new-1" } } })
      .mockRejectedValueOnce(uncodedGraphQLError("branch main not found"));
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    await act(async () => {
      await result.current.trigger("web");
      await result.current.trigger("web");
    });

    expect(toastSuccess).toHaveBeenCalledExactlyOnceWith("Deploy triggered.");
    expect(toastError).toHaveBeenCalledExactlyOnceWith(
      "Branch main not found",
      undefined,
    );
  });

  // w3/m643: Render's Manual Build opens the new build with no toast, and
  // toasts a failure's own message until it is dismissed.
  it("toasts only a failure, kept until dismissed, with toastOnlyFailure", async () => {
    const triggerDeploy = vi
      .fn()
      .mockResolvedValueOnce({ data: { triggerDeploy: { id: "dep-new-1" } } })
      .mockRejectedValueOnce(uncodedGraphQLError("branch main not found"));
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let built: string | null = null;
    let failed: string | null = "dep-should-be-overwritten";
    await act(async () => {
      built = await result.current.trigger("web", { toastOnlyFailure: true });
    });
    expect(built).toBe("dep-new-1");
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
    // The option is the dashboard's, never a mutation variable.
    expect(triggerDeploy).toHaveBeenCalledWith({
      variables: { serviceId: "web" },
    });

    await act(async () => {
      failed = await result.current.trigger("web", { toastOnlyFailure: true });
    });
    expect(failed).toBeNull();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledExactlyOnceWith(
      "Branch main not found",
      { duration: Infinity, closeButton: true },
    );
  });

  it("resolves null when the mutation succeeds but the server omits an id (contract violation)", async () => {
    const triggerDeploy = vi
      .fn()
      .mockResolvedValue({ data: { triggerDeploy: null } });
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = "dep-should-be-overwritten";
    await act(async () => {
      id = await result.current.trigger("web");
    });

    expect(id).toBeNull();
  });

  it("refetches only the queries that show the deploy — never every active query", () => {
    mockUseMutation.mockReturnValue([vi.fn(), { loading: false }]);

    renderHook(() => useTriggerDeploy());

    expect(mockUseMutation).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        refetchQueries: ["Server", "Deploys", "ServiceEvents"],
        awaitRefetchQueries: true,
      }),
    );
  });

  it("passes commitId/deployMode through to the mutation variables", async () => {
    const triggerDeploy = vi.fn().mockResolvedValue({
      data: { triggerDeploy: { id: "dep-new-2" } },
    });
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    await act(async () => {
      await result.current.trigger("web", {
        commitId: "abc123",
        deployMode: "deploy_only",
      });
    });

    expect(triggerDeploy).toHaveBeenCalledWith({
      variables: {
        serviceId: "web",
        commitId: "abc123",
        deployMode: "deploy_only",
      },
    });
  });

  it("passes buildId through to the triggerDeploy mutation variables (w2/m612)", async () => {
    const triggerDeploy = vi.fn().mockResolvedValue({
      data: { triggerDeploy: { id: "dep-bld-1" } },
    });
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = null;
    await act(async () => {
      id = await result.current.trigger("web", { buildId: "bld-abc123" });
    });

    expect(id).toBe("dep-bld-1");
    expect(triggerDeploy).toHaveBeenCalledWith({
      variables: {
        serviceId: "web",
        buildId: "bld-abc123",
      },
    });
  });

  it("restarts through restartServer, not a bare triggerDeploy that would build the branch head (w1/m148)", async () => {
    const triggerDeploy = vi.fn();
    const restartServer = vi.fn().mockResolvedValue({
      data: { restartServer: { id: "dep-restart-1" } },
    });
    mockUseMutation.mockImplementation(
      (doc: { definitions: { name: { value: string } }[] }) =>
        doc.definitions[0].name.value === "RestartServer"
          ? [restartServer, { loading: false }]
          : [triggerDeploy, { loading: false }],
    );

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = null;
    await act(async () => {
      id = await result.current.restart("web");
    });

    expect(id).toBe("dep-restart-1");
    expect(restartServer).toHaveBeenCalledWith({
      variables: { serviceId: "web" },
    });
    expect(triggerDeploy).not.toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith(
      "Restart started on the running release.",
    );
  });

  it("relays the server's restart refusal and resolves null", async () => {
    const restartServer = vi
      .fn()
      .mockRejectedValue(new Error("no live deploy"));
    mockUseMutation.mockReturnValue([restartServer, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = "dep-should-be-overwritten";
    await act(async () => {
      id = await result.current.restart("web");
    });

    expect(id).toBeNull();
    expect(toastError).toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  // Render's dashboard matches the refusal of an empty repository and shows its
  // own copy (w4/m995).
  it("shows the empty-repository error, and resolves null, when the repository has no commits", async () => {
    const triggerDeploy = vi
      .fn()
      .mockRejectedValue(
        uncodedGraphQLError(
          "bad request: Your service could not be deployed because the Git repository is empty. Make a commit before retrying.",
        ),
      );
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = "dep-should-be-overwritten";
    await act(async () => {
      id = await result.current.trigger("web");
    });

    expect(id).toBeNull();
    expect(toastError).toHaveBeenCalledWith(
      "Your service could not be deployed because the Git repository is empty. Make a commit before retrying.",
      undefined,
    );
  });

  // Render's Manual Deploy toasts a deploy that waits and stays on the page
  // (w4/m993).
  it("toasts a queued deploy with a link to the deploys and resolves null, with onViewDeploys", async () => {
    const triggerDeploy = vi.fn().mockResolvedValue({
      data: { triggerDeploy: { id: "dep-q", status: "queued" } },
    });
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);
    const onViewDeploys = vi.fn();

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = "x";
    await act(async () => {
      id = await result.current.trigger("web", { onViewDeploys });
    });

    expect(id).toBeNull();
    expect(toastSuccess).not.toHaveBeenCalled();
    const [message, options] = toastInfo.mock.calls[0];
    expect(message).toBe(
      "Deploy will start after the current deploy completes.",
    );
    expect(options.action.label).toBe("View service deploys.");
    options.action.onClick();
    expect(onViewDeploys).toHaveBeenCalledOnce();
  });

  it("resolves the id of a deploy that starts at once, with onViewDeploys", async () => {
    const triggerDeploy = vi.fn().mockResolvedValue({
      data: { triggerDeploy: { id: "dep-now", status: "build_in_progress" } },
    });
    mockUseMutation.mockReturnValue([triggerDeploy, { loading: false }]);

    const { result } = renderHook(() => useTriggerDeploy());
    let id: string | null = null;
    await act(async () => {
      id = await result.current.trigger("web", { onViewDeploys: vi.fn() });
    });

    expect(id).toBe("dep-now");
    expect(toastInfo).not.toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalled();
  });
});
