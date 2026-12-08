import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  createAuthErrorLink,
  type WorkspaceLoginRequirement,
} from "@/common/apollo/auth-error-link";
import {
  clearLoginBlocks,
  reportLoginRefusal,
} from "@/features/workspaces/lib/workspace-login-block";
import { OrganizationSettingsPage } from "@/features/organizations/pages/organization-settings-page";
import { OrganizationMembersPage } from "@/features/organizations/pages/organization-members-page";
import { OrganizationSettingsRouteSkeleton } from "@/features/organizations/components/organization-route-skeletons";
import {
  organization,
  refusal,
  renderAtOrgRoute,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";
import type {
  Organization,
  OrganizationRole,
} from "@/features/organizations/types";

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

beforeEach(() => {
  clearLoginBlocks();
});

afterEach(() => {
  clearLoginBlocks();
});

/** The coded 403 an org's own setting answers on the org's own objects:
 *  the org's id and name, and no workspace (w7/m466). */
function orgRefusal(code: string) {
  return refusal(code, { organizationId: "org-1", organizationName: "Acme" });
}

const member = {
  __typename: "OrganizationMember",
  subject: "kratos-1",
  userId: "usr-1",
  email: "ada@example.com",
  role: "OWNER",
  createdAt: null,
  workspaces: ["tea-hq"],
  isSelf: true,
};

/**
 * An org page against a client wired as the app's is: the auth error link
 * ahead of the network records every login refusal, and the network answers
 * the org (as `role` sees it, with `settings`) and its member list by
 * `members`.
 */
async function renderOrgPage(
  page: "settings" | "members",
  {
    role = "OWNER",
    settings = {},
    members,
  }: {
    role?: OrganizationRole;
    settings?: Partial<Organization>;
    members: () => Record<string, unknown> | ReturnType<typeof refusal>;
  },
) {
  const script = scriptedClient(
    {
      Organization: () => ({
        organization: { ...organization(role), ...settings },
      }),
      OrganizationMembers: members,
      OrganizationInvites: () => ({ organizationInvites: [] }),
    },
    [createAuthErrorLink(vi.fn(), vi.fn(), reportLoginRefusal)],
  );
  renderAtOrgRoute(
    page,
    <ApolloProvider client={script.client}>
      {page === "settings" ? (
        <OrganizationSettingsPage organizationId="org-1" />
      ) : (
        <OrganizationMembersPage organizationId="org-1" />
      )}
    </ApolloProvider>,
  );
  // The header's heading, even behind a modal dialog's aria-hidden.
  await screen.findByRole("heading", { level: 1, name: "Acme", hidden: true });
  return { ...script, user: userEvent.setup() };
}

const TWO_FACTOR_TITLE = "Enable two-factor authentication to access this team";

describe("an org page the org's login setting refuses (w7/m466)", () => {
  // Settings reads only the org, which the server exempts so a blocked
  // person can see why; the page asks with the member list, which it holds
  // to the requirement.
  it("opens Render's 2FA dialog over Settings, its row naming the org (w1/259)", async () => {
    const { sent } = await renderOrgPage("settings", {
      settings: { is2FARequired: true },
      members: () => orgRefusal("WORKSPACE_2FA_REQUIRED"),
    });

    const dialog = await screen.findByRole("dialog", {
      name: TWO_FACTOR_TITLE,
    });
    expect(within(dialog).getByRole("listitem")).toHaveTextContent("Acme");
    expect(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    ).toHaveAttribute("href", "/settings#account-security");
    // The org's own settings are not offered under it.
    expect(screen.queryByText("Organization name")).toBeNull();
    expect(screen.queryByRole("switch", { hidden: true })).toBeNull();
    // An Owner's page also asked for the org's audit-log keys (w1/m657)
    // before the wall went up; the server refuses that read the same way.
    expect(sent.map((op) => op.name).sort()).toEqual([
      "Organization",
      "OrganizationMembers",
      "organizationAPITokens",
    ]);
  });

  // The dialog sends the person to account settings; leaving it drops the
  // recorded block (WorkspaceLoginGate).
  it("asks again once the block is dropped, and gives the page back when the server lets the person in", async () => {
    let enrolled = false;
    const { sent } = await renderOrgPage("settings", {
      settings: { is2FARequired: true },
      members: () =>
        enrolled
          ? { organizationMembers: [member] }
          : orgRefusal("WORKSPACE_2FA_REQUIRED"),
    });
    await screen.findByTestId("two-factor-required");

    enrolled = true;
    act(() => clearLoginBlocks());

    expect(await screen.findByText("Organization name")).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByTestId("two-factor-required")).toBeNull(),
    );
    expect(sent.filter((op) => op.name === "OrganizationMembers")).toHaveLength(
      2,
    );
  });

  // w1/219: a sign-in the org's login methods do not allow opens Render's
  // "Sign in with … to access this team" dialog, its row naming the org, and
  // nothing of the page under the org's header.
  it.each([
    ["Google alone", "WORKSPACE_GOOGLE_LOGIN_REQUIRED", ["google"], "Google"],
    [
      "a set with a password",
      "WORKSPACE_LOGIN_METHOD_REQUIRED",
      ["google", "pwd"],
      "your email and password or Google",
    ],
  ] as const)(
    "opens Render's dialog for a Member the org's login methods (%s) refuse",
    async (_, code, allowedLoginMethods, methods) => {
      await renderOrgPage("settings", {
        role: "MEMBER",
        settings: { allowedLoginMethods: [...allowedLoginMethods] },
        members: () =>
          refusal(code, {
            organizationId: "org-1",
            organizationName: "Acme",
            ...(code === "WORKSPACE_LOGIN_METHOD_REQUIRED"
              ? { allowedLoginMethods }
              : {}),
          }),
      });

      const dialog = await screen.findByRole("dialog", {
        name: `Sign in with ${methods} to access this team`,
      });
      expect(dialog).toHaveAccessibleDescription(
        `This team requires ${methods}. Until you sign in with the right method, you won’t be able to access this team.`,
      );
      expect(within(dialog).getByRole("listitem")).toHaveTextContent("Acme");
      expect(
        within(dialog).getByRole("link", { name: "Go to settings" }),
      ).toHaveAttribute("href", "/settings#account-security");
      expect(
        within(dialog).getByRole("button", {
          name: "Sign out and sign in again",
        }),
      ).toBeInTheDocument();
      expect(screen.queryByTestId("two-factor-required")).toBeNull();
      expect(screen.queryByText("Organization name")).toBeNull();
    },
  );

  // The Members page's own read is refused with the org-only refusal: the
  // block follows from that answer, whatever the cached org said.
  it("walls Members when its own read is refused with only the org named", async () => {
    await renderOrgPage("members", {
      members: () => orgRefusal("WORKSPACE_2FA_REQUIRED"),
    });

    expect(
      await screen.findByRole("dialog", { name: TWO_FACTOR_TITLE }),
    ).toBeInTheDocument();
    expect(screen.queryByText("ada@example.com")).toBeNull();
  });

  // A person already known to be refused is not asked again on every org
  // page they open; dropping the block is what asks.
  it("does not ask again while the block is recorded", async () => {
    act(() =>
      reportLoginRefusal({
        workspaceId: null,
        organization: { id: "org-1", name: "Acme" },
        requirement: "twoFactor",
      }),
    );
    const { sent } = await renderOrgPage("settings", {
      settings: { is2FARequired: true },
      members: () => orgRefusal("WORKSPACE_2FA_REQUIRED"),
    });

    expect(
      await screen.findByTestId("two-factor-required"),
    ).toBeInTheDocument();
    expect(sent.map((op) => op.name)).toEqual(["Organization"]);
  });

  it("does not ask while the org requires nothing, and shows the page", async () => {
    const { sent } = await renderOrgPage("settings", {
      members: () => orgRefusal("WORKSPACE_2FA_REQUIRED"),
    });

    expect(await screen.findByText("Organization name")).toBeInTheDocument();
    // The org, and an Owner's audit-log keys (w1/m657); no members check.
    expect(sent.map((op) => op.name).sort()).toEqual([
      "Organization",
      "organizationAPITokens",
    ]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("lets a person the org's setting does not refuse use the page", async () => {
    const { sent } = await renderOrgPage("settings", {
      settings: { is2FARequired: true, allowedLoginMethods: ["google"] },
      members: () => ({ organizationMembers: [member] }),
    });

    await waitFor(() =>
      expect(sent.map((op) => op.name)).toContain("OrganizationMembers"),
    );
    expect(screen.getByText("Organization name")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

// A navigation to an org page the org is already known to refuse previews
// the header and nothing under it: the dialog opens once, on the page. Drawn
// in the pending frame too, it would close and open again (its fade and zoom)
// when the page replaced the frame (w1/219, w1/259).
describe("the org pages' pending frame for a refused person (w7/m466)", () => {
  const refused: [
    WorkspaceLoginRequirement,
    { loginMethods?: string[] },
    Partial<Organization>,
    string,
  ][] = [
    ["twoFactor", {}, { is2FARequired: true }, TWO_FACTOR_TITLE],
    [
      "googleLogin",
      { loginMethods: ["pwd"] },
      { allowedLoginMethods: ["pwd"] },
      "Sign in with your email and password to access this team",
    ],
  ];

  it.each(refused)(
    "leaves the %s dialog to the page, under the same header",
    async (requirement, block, settings, title) => {
      act(() =>
        reportLoginRefusal({
          workspaceId: null,
          organization: { id: "org-1", name: "Acme" },
          requirement,
          ...block,
        }),
      );
      const pending = renderAtOrgRoute(
        "settings",
        <OrganizationSettingsRouteSkeleton />,
      );
      const frame = await waitFor(() => {
        const node = pending.container.querySelector(
          '[data-route-skeleton="organization-settings"]',
        );
        expect(node).not.toBeNull();
        return node!;
      });
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(
        frame.querySelector('[data-testid="organization-name-skeleton"]'),
      ).toBeNull();
      pending.unmount();

      await renderOrgPage("settings", {
        role: "MEMBER",
        settings,
        members: () => ({ organizationMembers: [member] }),
      });
      expect(
        await screen.findByRole("dialog", { name: title }),
      ).toBeInTheDocument();
    },
  );
});
