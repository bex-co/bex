import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";

const mocks = vi.hoisted(() => ({
  mutate: vi.fn(),
  query: vi.fn(),
  select: vi.fn(),
  previewRefetch: vi.fn(),
  workspaces: [{ id: "tea-target" }],
  preview: {
    data: {
      workspaceInvitePreview: {
        workspaceId: "tea-target",
        workspaceName: "Acme",
        role: "DEVELOPER",
        alreadyMember: false,
      },
    },
    loading: false,
    error: undefined,
  },
}));
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mocks.mutate],
  useQuery: () => ({ ...mocks.preview, refetch: mocks.previewRefetch }),
  useApolloClient: () => ({ query: mocks.query }),
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    workspaces: mocks.workspaces,
    setCurrentWorkspaceId: mocks.select,
  }),
}));
import { useInviteRedemption } from "../use-invite-redemption";
const TOKEN = "0123456789abcdef0123456789abcdef";

beforeEach(() => {
  vi.clearAllMocks();
  mocks.workspaces = [{ id: "tea-target" }];
  mocks.preview.data.workspaceInvitePreview.alreadyMember = false;
  mocks.mutate.mockResolvedValue({
    data: { acceptWorkspaceInvite: { workspaceId: "tea-target" } },
  });
  mocks.query.mockResolvedValue({
    data: {
      workspaces: [{ id: "tea-target" }],
      viewerCapabilities: { canView: true },
    },
  });
  window.history.replaceState(null, "", "/invite");
  window.sessionStorage.clear();
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
});

function gqlError(code: string) {
  return new CombinedGraphQLErrors({
    errors: [{ message: "copy may change", extensions: { code } }],
  });
}

describe("invitation redemption", () => {
  it("never accepts or changes selection on mount", () => {
    renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    expect(mocks.mutate).not.toHaveBeenCalled();
    expect(mocks.select).not.toHaveBeenCalled();
  });
  it("joins on Join and shows the joined dialog without leaving review", async () => {
    const opened = vi.fn();
    const { result } = renderHook(() => useInviteRedemption(TOKEN, opened));
    await act(() => result.current.accept());
    expect(mocks.mutate).toHaveBeenCalledWith({ variables: { token: TOKEN } });
    expect(result.current.joined).toBe(true);
    expect(result.current.errorKey).toBeNull();
    // Render's joined dialog: nothing is selected until Go to workspace.
    expect(mocks.select).not.toHaveBeenCalled();
    expect(opened).not.toHaveBeenCalled();
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
  });
  it("selects the joined workspace on Go to workspace, once access is confirmed", async () => {
    const opened = vi.fn();
    const { result } = renderHook(() => useInviteRedemption(TOKEN, opened));
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(mocks.select).toHaveBeenCalledWith("tea-target");
    expect(opened).toHaveBeenCalledOnce();
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
  });
  it("waits for the workspace provider to observe a new membership before selecting it", async () => {
    mocks.workspaces = [{ id: "tea-personal" }];
    const opened = vi.fn();
    const { result, rerender } = renderHook(() =>
      useInviteRedemption(TOKEN, opened),
    );
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(mocks.select).not.toHaveBeenCalled();
    expect(opened).not.toHaveBeenCalled();
    mocks.workspaces = [{ id: "tea-personal" }, { id: "tea-target" }];
    rerender();
    expect(mocks.select).toHaveBeenCalledWith("tea-target");
    expect(opened).toHaveBeenCalledOnce();
  });
  it("opens an existing membership without replaying acceptance", async () => {
    mocks.preview.data.workspaceInvitePreview.alreadyMember = true;
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    expect(result.current.joined).toBe(true);
    await act(() => result.current.accept());
    expect(mocks.mutate).not.toHaveBeenCalled();
    await act(() => result.current.open());
    expect(mocks.select).toHaveBeenCalledWith("tea-target");
  });
  it("retries access without redeeming twice after a committed join", async () => {
    mocks.query.mockRejectedValueOnce(new Error("offline"));
    const opened = vi.fn();
    const { result } = renderHook(() => useInviteRedemption(TOKEN, opened));
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(result.current.errorKey).toBe("invites.accessPending");
    expect(mocks.select).not.toHaveBeenCalled();
    expect(opened).not.toHaveBeenCalled();
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(mocks.mutate).toHaveBeenCalledOnce();
    expect(opened).toHaveBeenCalledOnce();
  });
  it("keeps the current workspace when the joined membership is not visible yet", async () => {
    mocks.query.mockResolvedValueOnce({
      data: { workspaces: [{ id: "tea-personal" }] },
    });
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(result.current.errorKey).toBe("invites.accessPending");
    expect(mocks.select).not.toHaveBeenCalled();
  });
  it("shows Render's sentence and stays on the invite when another email is signed in", async () => {
    mocks.mutate.mockRejectedValueOnce(gqlError("INVITE_EMAIL_MISMATCH"));
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBe("email-mismatch");
    expect(result.current.joined).toBe(false);
    expect(result.current.details?.workspaceName).toBe("Acme");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
  });
  it("treats a membership established after preview as joined", async () => {
    mocks.mutate.mockRejectedValueOnce(gqlError("INVITE_ALREADY_ACCEPTED"));
    mocks.previewRefetch.mockResolvedValueOnce({
      data: {
        workspaceInvitePreview: {
          workspaceId: "tea-target",
          alreadyMember: true,
        },
      },
    });
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBeNull();
    expect(result.current.joined).toBe(true);
  });
  it("handles an unavailable membership refresh after ambiguous acceptance", async () => {
    mocks.mutate.mockRejectedValueOnce(gqlError("INVITE_ALREADY_ACCEPTED"));
    mocks.previewRefetch.mockRejectedValueOnce(new TypeError("offline"));
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBe("invites.retryError");
    expect(mocks.select).not.toHaveBeenCalled();
  });
  it.each([
    null,
    { workspaceId: "tea-target", alreadyMember: false },
    { workspaceId: null, alreadyMember: true },
  ])(
    "keeps a used invitation closed without confirmed membership: %j",
    async (membership) => {
      mocks.mutate.mockRejectedValueOnce(gqlError("INVITE_ALREADY_ACCEPTED"));
      mocks.previewRefetch.mockResolvedValueOnce({
        data: { workspaceInvitePreview: membership },
      });
      const opened = vi.fn();
      const { result } = renderHook(() => useInviteRedemption(TOKEN, opened));
      await act(() => result.current.accept());
      expect(result.current.errorKey).toBe("invites.used");
      expect(result.current.details).toBeNull();
      expect(result.current.retryable).toBe(false);
      expect(result.current.busy).toBe(false);
      expect(mocks.query).not.toHaveBeenCalled();
      expect(mocks.select).not.toHaveBeenCalled();
      expect(opened).not.toHaveBeenCalled();
    },
  );
  it("does not commit a missing acceptance result and permits a later retry", async () => {
    mocks.mutate.mockResolvedValueOnce({
      data: { acceptWorkspaceInvite: null },
    });
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBe("failed");
    expect(result.current.joined).toBe(false);
    expect(result.current.busy).toBe(false);
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);

    await act(() => result.current.accept());
    expect(mocks.mutate).toHaveBeenCalledTimes(2);
    expect(result.current.joined).toBe(true);
  });
  it("waits for effective authorization after membership commits", async () => {
    mocks.query.mockResolvedValueOnce({
      data: { workspaces: [{ id: "tea-target" }] },
    });
    mocks.query.mockResolvedValueOnce({
      data: { viewerCapabilities: { canView: false } },
    });
    const opened = vi.fn();
    const { result } = renderHook(() => useInviteRedemption(TOKEN, opened));
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(result.current.errorKey).toBe("invites.accessPending");
    expect(opened).not.toHaveBeenCalled();
    await act(() => result.current.open());
    expect(mocks.mutate).toHaveBeenCalledOnce();
    expect(opened).toHaveBeenCalledOnce();
  });
  it("shows Render's expired dialog when the invitation expires after preview", async () => {
    mocks.mutate.mockRejectedValueOnce(gqlError("INVITE_EXPIRED"));
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    await act(() => result.current.accept());
    expect(result.current.expired).toBe(true);
    expect(result.current.joined).toBe(false);
  });
  it("prevents double clicks and keeps Join busy during the request", async () => {
    let finish!: (value: unknown) => void;
    mocks.mutate.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.accept();
      void result.current.accept();
    });
    expect(result.current.busy).toBe(true);
    expect(mocks.mutate).toHaveBeenCalledOnce();
    await act(async () => {
      finish({
        data: { acceptWorkspaceInvite: { workspaceId: "tea-target" } },
      });
      await pending;
    });
    expect(result.current.busy).toBe(false);
  });
  it.each([
    [new TypeError("offline"), "failed"],
    [gqlError("INVITE_PLAN_LIMIT"), "invites.planLimit"],
  ])(
    "shows inline errors and preserves the invitation for recovery",
    async (error, key) => {
      mocks.mutate.mockRejectedValueOnce(error);
      const { result } = renderHook(() => useInviteRedemption(TOKEN, vi.fn()));
      await act(() => result.current.accept());
      expect(result.current.errorKey).toBe(key);
      expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
        TOKEN,
      );
      expect(mocks.select).not.toHaveBeenCalled();
    },
  );
});
