import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";

const panelState = vi.hoisted(() => ({
  loading: false,
  avatarLoading: false,
  userId: "usr-ada" as string | null,
  themeReady: true,
  previewError: undefined as Error | undefined,
  twoFactor: undefined as
    { enrolled: boolean; requiredBy: string[] } | undefined,
  delete: [{ id: "tea-personal", name: "personal", action: "delete" }],
  leave: [{ id: "tea-shared", name: "shared", action: "leave" }],
}));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ hash, children }: { hash: string; children: ReactNode }) => (
    <a href={`#${hash}`}>{children}</a>
  ),
  getRouteApi: () => ({ useSearch: () => ({}) }),
  useNavigate: () => vi.fn(),
  useLocation: ({ select }: { select?: (loc: { hash: string }) => unknown }) =>
    select ? select({ hash: "" }) : { hash: "" },
}));
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
const useOryFlow = vi.hoisted(() => vi.fn(() => null));
vi.mock("@/common/hooks/use-ory-flow", () => ({ useOryFlow }));
vi.mock("@/common/hooks/use-scroll-to-hashed-card", () => ({
  useScrollToHashedCard: vi.fn(),
}));
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({
    session: { identity: { traits: { email: "ada@example.com" } } },
  }),
}));
vi.mock("@/features/avatars/hooks/use-user-avatar", () => ({
  useUserAvatar: () => ({
    userId: panelState.userId,
    imageURL: null,
    loading: panelState.avatarLoading,
  }),
}));
vi.mock("@/features/avatars/hooks/use-avatar-actions", async (original) => ({
  ...(await original<
    typeof import("@/features/avatars/hooks/use-avatar-actions")
  >()),
  useAvatarActions: () => ({ upload: vi.fn(), reset: vi.fn() }),
}));
vi.mock("@/common/providers/theme-provider/hooks", () => ({
  useTheme: () => ({
    theme: "system",
    setTheme: vi.fn(),
    previewTheme: vi.fn(),
    highContrast: false,
    setHighContrast: vi.fn(),
    logTheme: "MATCH_APP",
    setLogTheme: vi.fn(),
    ready: panelState.themeReady,
  }),
}));
vi.mock("@/common/providers/unsaved-changes-context", () => ({
  useUnsavedChangesWarning: vi.fn(),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnections: () => ({
    connections: [],
    connected: false,
    loading: panelState.loading,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGit: () => ({ connect: vi.fn(), busy: false }),
  useConnectGitAccount: () => ({ connect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/hooks/use-claim-selection", () => ({
  useClaimSelection: () => ({
    candidates: [],
    loading: false,
    gone: false,
    selecting: false,
    select: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-disconnect-git", () => ({
  useDisconnectGit: () => ({ disconnect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/hooks/use-forget-cached-repos", () => ({
  useForgetCachedRepos: () => vi.fn(),
}));
vi.mock("@/features/api-keys/hooks/use-api-keys", () => ({
  useApiKeys: () => ({
    keys: [],
    loading: panelState.loading,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/api-keys/hooks/use-revoke-api-key", () => ({
  useRevokeApiKey: () => ({ revoke: vi.fn(), revoking: null }),
}));
vi.mock("@/features/api-keys/components/create-api-key-dialog", () => ({
  CreateApiKeyDialog: () => null,
}));
vi.mock("@/features/ssh-keys/hooks/use-ssh-keys", () => ({
  useSSHKeys: () => ({
    keys: [],
    loading: panelState.loading,
    error: undefined,
    busy: null,
    create: vi.fn(),
    remove: vi.fn(),
  }),
}));
vi.mock("@/features/connected-agents/hooks/use-connected-agents", () => ({
  useConnectedAgents: () => ({
    agents: [],
    loading: panelState.loading,
    error: false,
    revoke: vi.fn(),
    revoking: null,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/sessions/hooks/use-active-sessions", () => ({
  useActiveSessions: () => ({
    sessions: [],
    loading: panelState.loading,
    error: false,
    revoke: vi.fn(),
    revoking: null,
    signOutOthers: vi.fn(),
    signingOutOthers: false,
    refetch: vi.fn(),
  }),
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: () => ({
    data: panelState.previewError
      ? undefined
      : {
          accountDeletionPreview: {
            __typename: "AccountDeletionPreview",
            delete: panelState.delete,
            leave: panelState.leave,
            blocked: [],
          },
          accountTwoFactorRequirements: panelState.twoFactor,
        },
    loading: panelState.loading,
    error: panelState.previewError,
    refetch: vi.fn(),
  }),
  useMutation: () => [vi.fn(), { loading: false }],
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ workspaces: [] }),
}));

import SettingsPage from "@/features/auth/pages/settings-page";
import { AccountSettingsPageSkeleton } from "@/common/components/route-skeletons";

function headingOutline(root: ParentNode) {
  return [...root.querySelectorAll("h1, h2, h3, h4, h5, h6")].map((el) => ({
    tag: el.tagName,
    text: el.textContent?.trim(),
  }));
}

beforeEach(() => {
  panelState.loading = false;
  panelState.avatarLoading = false;
  panelState.userId = "usr-ada";
  panelState.themeReady = true;
  panelState.previewError = undefined;
  panelState.twoFactor = undefined;
});

it("has Kratos bring the person back here after a Save, to read that it was made", () => {
  render(<SettingsPage />);
  expect(useOryFlow).toHaveBeenCalledWith("settings", undefined, {
    returnTo: "/settings",
  });
});

it("names the teams requiring 2FA and links an unenrolled member to enrollment", () => {
  panelState.twoFactor = {
    enrolled: false,
    requiredBy: ["Infrastructure", "Operations"],
  };
  const { rerender } = render(<SettingsPage />);
  expect(
    screen.getByText(
      "Enable two-factor authentication to access your teams: Infrastructure, Operations",
    ),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("link", { name: "Enable Two-Factor Authentication" }),
  ).toHaveAttribute("href", "#two-factor-authentication");

  panelState.twoFactor = {
    enrolled: false,
    requiredBy: ["Alpha", "Bravo", "Charlie", "Delta", "Echo"],
  };
  rerender(<SettingsPage />);
  expect(
    screen.getByText(
      "Enable two-factor authentication to access your teams: Alpha, Bravo, Charlie, +2 more…",
    ),
  ).toBeInTheDocument();

  for (const quiet of [
    { enrolled: true, requiredBy: ["Infrastructure", "Operations"] },
    { enrolled: false, requiredBy: [] },
  ]) {
    panelState.twoFactor = quiet;
    rerender(<SettingsPage />);
    expect(
      screen.queryByRole("link", { name: "Enable Two-Factor Authentication" }),
    ).not.toBeInTheDocument();
  }
});

// w3-routine/230: every <SettingsSection> on Account Settings is <h2>, every
// card nested inside a section is <h3> (in both ready and skeleton states), and
// the workspace-disposition sub-lists inside Delete account are <h4>.
describe("Account Settings heading outline (w3-routine/230)", () => {
  it("nests h1 -> h2 sections -> h3 cards -> h4 delete-account lists on the ready page", () => {
    const { container } = render(<SettingsPage />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Settings" }),
    ).toBeInTheDocument();

    const sectionExpectations: { section: string; cards: string[] }[] = [
      { section: "Account", cards: [] },
      { section: "Appearance", cards: [] },
      { section: "Integrations", cards: ["Connect GitHub"] },
      { section: "Access credentials", cards: ["API Keys", "SSH Public Keys"] },
      { section: "Security", cards: ["Connected agents", "Active sessions"] },
      { section: "Danger zone", cards: ["Delete account"] },
    ];

    for (const { section, cards } of sectionExpectations) {
      const region = screen.getByRole("region", { name: section });
      expect(
        within(region).getByRole("heading", { level: 2, name: section }),
      ).toBeInTheDocument();
      for (const card of cards) {
        expect(
          within(region).getByRole("heading", { level: 3, name: card }),
        ).toBeInTheDocument();
      }
    }

    const dangerZone = screen.getByRole("region", { name: "Danger zone" });
    expect(
      within(dangerZone).getByRole("heading", {
        level: 4,
        name: "These workspaces will be deleted",
      }),
    ).toBeInTheDocument();
    expect(
      within(dangerZone).getByRole("heading", {
        level: 4,
        name: "You will leave these workspaces",
      }),
    ).toBeInTheDocument();

    // Neither AccountAvatarCard nor AppearanceCard introduces a heading.
    expect(
      screen
        .getByTestId("account-avatar-card")
        .querySelectorAll("h1, h2, h3, h4, h5, h6"),
    ).toHaveLength(0);
    expect(
      screen
        .getByTestId("appearance-card")
        .querySelectorAll("h1, h2, h3, h4, h5, h6"),
    ).toHaveLength(0);

    expect(headingOutline(container.querySelector("main")!)).toEqual([
      { tag: "H1", text: "Settings" },
      { tag: "H2", text: "Account" },
      { tag: "H2", text: "Appearance" },
      { tag: "H2", text: "Integrations" },
      { tag: "H3", text: "Connect GitHub" },
      { tag: "H2", text: "Access credentials" },
      { tag: "H3", text: "API Keys" },
      { tag: "H3", text: "SSH Public Keys" },
      { tag: "H2", text: "Security" },
      { tag: "H3", text: "Connected agents" },
      { tag: "H3", text: "Active sessions" },
      { tag: "H2", text: "Danger zone" },
      { tag: "H3", text: "Delete account" },
      { tag: "H4", text: "These workspaces will be deleted" },
      { tag: "H4", text: "You will leave these workspaces" },
    ]);
  });

  it("keeps Delete account at level 3 when the deletion preview fails", () => {
    panelState.previewError = new Error("preview failed");
    render(<SettingsPage />);

    const dangerZone = screen.getByRole("region", { name: "Danger zone" });
    expect(
      within(dangerZone).getByRole("heading", {
        level: 2,
        name: "Danger zone",
      }),
    ).toBeInTheDocument();
    expect(
      within(dangerZone).getByRole("heading", {
        level: 3,
        name: "Delete account",
      }),
    ).toBeInTheDocument();
  });

  it("keeps section headings at h2 and card titles at h3 while panels load", () => {
    panelState.loading = true;
    panelState.avatarLoading = true;
    panelState.themeReady = false;
    const { container } = render(<SettingsPage />);

    expect(headingOutline(container.querySelector("main")!)).toEqual([
      { tag: "H1", text: "Settings" },
      { tag: "H2", text: "Account" },
      { tag: "H2", text: "Appearance" },
      { tag: "H2", text: "Integrations" },
      { tag: "H3", text: "Connect GitHub" },
      { tag: "H2", text: "Access credentials" },
      { tag: "H3", text: "API Keys" },
      { tag: "H3", text: "SSH Public Keys" },
      { tag: "H2", text: "Security" },
      { tag: "H3", text: "Connected agents" },
      { tag: "H3", text: "Active sessions" },
      { tag: "H2", text: "Danger zone" },
    ]);
  });

  it("keeps section headings at h2 and card skeleton titles at h3 in the route pending frame", () => {
    const { container } = render(<AccountSettingsPageSkeleton />);

    for (const title of [
      "Connect GitHub",
      "API Keys",
      "SSH Public Keys",
      "Connected agents",
      "Active sessions",
    ]) {
      expect(
        screen.getByRole("heading", { level: 3, hidden: true, name: title }),
      ).toBeInTheDocument();
    }

    expect(headingOutline(container)).toEqual([
      { tag: "H1", text: "Settings" },
      { tag: "H2", text: "Account" },
      { tag: "H2", text: "Appearance" },
      { tag: "H2", text: "Integrations" },
      { tag: "H3", text: "Connect GitHub" },
      { tag: "H2", text: "Access credentials" },
      { tag: "H3", text: "API Keys" },
      { tag: "H3", text: "SSH Public Keys" },
      { tag: "H2", text: "Security" },
      { tag: "H3", text: "Connected agents" },
      { tag: "H3", text: "Active sessions" },
      { tag: "H2", text: "Danger zone" },
    ]);
  });
});
