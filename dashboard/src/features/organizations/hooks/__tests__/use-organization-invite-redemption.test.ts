import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AcceptOrganizationInviteDocument } from "@/graphql/definitions";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";

const mocks = vi.hoisted(() => ({
  mutate: vi.fn(),
  query: vi.fn(),
  previewRefetch: vi.fn(),
  preview: {
    data: {
      organizationInvitePreview: {
        inviteId: "inv-org",
        organizationId: "org-target",
        organizationName: "Acme Org",
        role: "MEMBER",
        alreadyMember: false,
      },
    },
    loading: false,
    error: undefined as unknown,
  },
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: () => ({ ...mocks.preview, refetch: mocks.previewRefetch }),
  useApolloClient: () => ({ query: mocks.query, mutate: mocks.mutate }),
}));
import { useOrganizationInviteRedemption } from "../use-organization-invite-redemption";

// A well-formed capability built by expression, so no literal looks like a key.
const TOKEN = "ab".repeat(16);

function graphQLError(code: string) {
  return new CombinedGraphQLErrors({
    errors: [{ message: code, extensions: { code } }],
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.preview.data.organizationInvitePreview.alreadyMember = false;
  mocks.preview.error = undefined;
  mocks.mutate.mockResolvedValue({
    data: {
      acceptOrganizationInvite: { organizationId: "org-target", joined: true },
    },
  });
  mocks.query.mockResolvedValue({
    data: { organizations: [{ id: "org-target" }] },
  });
  window.history.replaceState(null, "", "/");
  window.sessionStorage.clear();
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, `org:${TOKEN}`);
});

function redemption(opened = vi.fn(), alreadyMember = vi.fn()) {
  return renderHook(() =>
    useOrganizationInviteRedemption(TOKEN, opened, alreadyMember),
  );
}

// w7/083, w10/m1104, w10/m1115: an organization invite's link, joined by an
// explicit Join from the invited email, then opened by Go to organization.
describe("organization invitation redemption", () => {
  it("never accepts on mount", () => {
    redemption();
    expect(mocks.mutate).not.toHaveBeenCalled();
  });

  it("joins on Join, then opens the organization on Go once it is listed", async () => {
    const opened = vi.fn();
    const { result } = redemption(opened);
    await act(() => result.current.accept());
    expect(mocks.mutate).toHaveBeenCalledWith({
      mutation: AcceptOrganizationInviteDocument,
      variables: { token: TOKEN },
    });
    expect(result.current.joined).toBe(true);
    expect(opened).not.toHaveBeenCalled();
    await act(() => result.current.open());
    expect(opened).toHaveBeenCalledWith("org-target");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
  });

  it("dismisses an invite to someone already in the org on Join, accepting nothing", async () => {
    mocks.preview.data.organizationInvitePreview.alreadyMember = true;
    const alreadyMember = vi.fn();
    const { result } = redemption(vi.fn(), alreadyMember);
    // Render's dialog shows the invite first.
    expect(result.current.joined).toBe(false);
    await act(() => result.current.accept());
    expect(mocks.mutate).not.toHaveBeenCalled();
    expect(alreadyMember).toHaveBeenCalledWith("inv-org");
    expect(result.current.joined).toBe(false);
  });

  it("dismisses the invite when Join finds the caller joined the org another way since the preview", async () => {
    mocks.mutate.mockResolvedValueOnce({
      data: {
        acceptOrganizationInvite: {
          organizationId: "org-target",
          joined: false,
        },
      },
    });
    const alreadyMember = vi.fn();
    const { result } = redemption(vi.fn(), alreadyMember);
    await act(() => result.current.accept());
    expect(alreadyMember).toHaveBeenCalledWith("inv-org");
    expect(result.current.joined).toBe(false);
  });

  it("retries opening, never the acceptance, while access is not ready", async () => {
    mocks.query.mockResolvedValueOnce({ data: { organizations: [] } });
    const opened = vi.fn();
    const { result } = redemption(opened);
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(result.current.errorKey).toBe("invites.orgAccessPending");
    expect(opened).not.toHaveBeenCalled();
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
      `org:${TOKEN}`,
    );
    await act(() => result.current.accept());
    await act(() => result.current.open());
    expect(mocks.mutate).toHaveBeenCalledOnce();
    expect(opened).toHaveBeenCalledWith("org-target");
  });

  it("shows Render's sentence when another email is signed in", async () => {
    mocks.mutate.mockRejectedValueOnce(graphQLError("INVITE_EMAIL_MISMATCH"));
    const { result } = redemption();
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBe("email-mismatch");
    expect(result.current.joined).toBe(false);
    expect(result.current.details).not.toBeNull();
  });

  it("says the invite was used when the caller's organizations do not list it", async () => {
    mocks.mutate.mockRejectedValueOnce(graphQLError("INVITE_ALREADY_ACCEPTED"));
    mocks.query.mockResolvedValueOnce({ data: { organizations: [] } });
    const opened = vi.fn();
    const { result } = redemption(opened);
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBe("invites.used");
    expect(result.current.joined).toBe(false);
    expect(opened).not.toHaveBeenCalled();
  });

  it("treats the org as joined when another tab joined it since the preview", async () => {
    mocks.mutate.mockRejectedValueOnce(graphQLError("INVITE_ALREADY_ACCEPTED"));
    const { result } = redemption();
    await act(() => result.current.accept());
    expect(mocks.previewRefetch).not.toHaveBeenCalled();
    expect(result.current.errorKey).toBeNull();
    expect(result.current.joined).toBe(true);
  });

  it("shows Render's expired dialog when the invite lapsed after the preview", async () => {
    mocks.mutate.mockRejectedValueOnce(graphQLError("INVITE_EXPIRED"));
    const { result } = redemption();
    await act(() => result.current.accept());
    expect(result.current.expired).toBe(true);
  });

  it("keeps the invitation for a retry after a failure, with Render's catch-all", async () => {
    mocks.mutate.mockRejectedValueOnce(new TypeError("offline"));
    const { result } = redemption();
    await act(() => result.current.accept());
    expect(result.current.errorKey).toBe("failed");
    expect(result.current.details).not.toBeNull();
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
      `org:${TOKEN}`,
    );
  });

  it("names a used link's refusal so the link dialog opens nothing", () => {
    mocks.preview.error = graphQLError("INVITE_ALREADY_ACCEPTED");
    const { result } = redemption();
    expect(result.current.previewFailure).toBe("already-accepted");
    expect(result.current.expired).toBe(false);
  });

  it("opens Render's expired dialog when the preview says the invite lapsed", () => {
    mocks.preview.error = graphQLError("INVITE_EXPIRED");
    const { result } = redemption();
    expect(result.current.expired).toBe(true);
  });
});
