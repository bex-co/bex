import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloLink } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { toast } from "sonner";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { OrganizationSecurityCard } from "@/features/organizations/components/organization-security-card";
import { useOrganization } from "@/features/organizations/hooks/use-organization";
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
import { press } from "@/test/press";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

const startGoogleSignIn = vi.hoisted(() => vi.fn());
vi.mock("@/features/auth/lib/google-sign-in", () => ({ startGoogleSignIn }));

beforeEach(() => {
  vi.mocked(toast.success).mockReset();
  startGoogleSignIn.mockReset();
  startGoogleSignIn.mockResolvedValue(true);
});

/** The card as the Settings page renders it, from the org the client holds,
 *  with the first field of Audit Logs after it. */
function SecurityCard() {
  const { organization: org, role } = useOrganization("org-1");
  return org ? (
    <>
      <OrganizationSecurityCard
        organization={org}
        canChange={role === "OWNER"}
      />
      <input aria-label="Start date (UTC)" />
    </>
  ) : null;
}

type Answer = Record<string, unknown> | ReturnType<typeof refusal>;

const NOBODY = {
  __typename: "EnforcedLoginCheck",
  usersToReauth: [],
  usersToDowngrade: [],
  disabledApiTokens: [],
  disabledSshKeys: [],
};

/**
 * Org Settings -> Security (w1/m792) against a client whose network answers
 * the org (as `role` sees it, with `settings`), the Owner's own sign-in and
 * 2FA, the impact read (nobody, unless a test says) and each mutation by
 * `answers`.
 */
async function renderCard(
  role: OrganizationRole,
  settings: Partial<Organization> = {},
  answers: Record<string, () => Answer> = {},
  before: ApolloLink[] = [],
) {
  const script = scriptedClient(
    {
      Organization: () => ({
        organization: { ...organization(role), ...settings },
      }),
      SessionHasGoogleLogin: () => ({
        session: { __typename: "Session", hasGoogleLogin: false },
      }),
      UserOtpEnabled: () => ({
        user: { __typename: "User", id: "usr-1", otpEnabled: false },
      }),
      EnforcedLoginCheck: () => ({ enforcedLoginCheck: NOBODY }),
      ...answers,
    },
    before,
  );
  renderAtOrgRoute(
    "settings",
    <ApolloProvider client={script.client}>
      <FocusKeeper />
      <SecurityCard />
    </ApolloProvider>,
  );
  await screen.findByRole("heading", { name: "Security" });
  return { ...script, user: userEvent.setup() };
}

/** bex-api's answer to an accepted change: the whole org, as written. */
function accepted(field: string, settings: Partial<Organization>) {
  return () => ({ [field]: { ...organization("OWNER"), ...settings } });
}

/** A link that holds operation `name` until `release()`, so a test acts
 *  while that write is in flight; everything else passes. */
function holdUntilReleased(name: string) {
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  const held: unknown[] = [];
  const link = new ApolloLink(
    (operation, forward) =>
      new Observable((observer) => {
        let inner: { unsubscribe: () => void } | undefined;
        const go = () => {
          inner = forward(operation).subscribe(observer);
        };
        if (operation.operationName === name) {
          held.push(operation.variables);
          void gate.then(go);
        } else go();
        return () => inner?.unsubscribe();
      }),
  );
  return { link, release, held };
}

function sentVariables(
  sent: { name: string; variables: Record<string, unknown> }[],
  name: string,
) {
  return sent.filter((op) => op.name === name).map((op) => op.variables);
}

const loginMethodSection = () =>
  document.querySelector<HTMLElement>(
    '[data-security-setting="login-method"]',
  )!;
const twoFactorSection = () =>
  document.querySelector<HTMLElement>('[data-security-setting="two-factor"]')!;
const checkbox = (name: string) =>
  within(loginMethodSection()).getByRole("checkbox", { name });

async function editLoginMethods(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    within(loginMethodSection()).getByRole("button", { name: "Edit" }),
  );
}

describe("OrganizationSecurityCard: Enforce Login Method (w1/m792)", () => {
  it("is read-only until Edit, and Save waits for a change that Cancel undoes", async () => {
    const { user, sent } = await renderCard("OWNER", {
      allowedLoginMethods: ["pwd"],
    });
    expect(checkbox("Email and password")).toBeChecked();
    expect(checkbox("Email and password")).toBeDisabled();
    expect(checkbox("Sign in with Google")).not.toBeChecked();

    await editLoginMethods(user);
    const save = within(loginMethodSection()).getByRole("button", {
      name: "Save",
    });
    expect(checkbox("Sign in with Google")).toBeEnabled();
    expect(save).toBeDisabled();
    await user.click(checkbox("Sign in with Google"));
    expect(save).toBeEnabled();
    await user.click(checkbox("Sign in with Google"));
    expect(save).toBeDisabled();

    await user.click(checkbox("Sign in with Google"));
    await user.click(
      within(loginMethodSection()).getByRole("button", { name: "Cancel" }),
    );
    expect(checkbox("Sign in with Google")).not.toBeChecked();
    expect(checkbox("Sign in with Google")).toBeDisabled();
    expect(sentVariables(sent, "UpdateOrgAllowedLoginMethods")).toEqual([]);
  });

  it("asks an Owner not signed in with Google to sign in before requiring Google alone", async () => {
    const { user, sent } = await renderCard("OWNER");
    await editLoginMethods(user);
    await user.click(checkbox("Sign in with Google"));
    await waitFor(() =>
      expect(sentVariables(sent, "SessionHasGoogleLogin")).toHaveLength(1),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Sign in with Google",
    });
    expect(dialog).toHaveTextContent(
      "You cannot enforce single sign-on for your organization until you’ve signed in with Google.",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Sign in with Google" }),
    );
    expect(startGoogleSignIn).toHaveBeenCalled();
    expect(within(dialog).getByRole("button", { name: "Close" })).toBeEnabled();
    await user.click(
      within(dialog).getByRole("button", { name: "Close modal" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(checkbox("Sign in with Google")).not.toBeChecked();
    expect(sentVariables(sent, "UpdateOrgAllowedLoginMethods")).toEqual([]);
  });

  it("requires Google alone after the typed phrase, with Render's toast", async () => {
    const { user, sent } = await renderCard(
      "OWNER",
      {},
      {
        SessionHasGoogleLogin: () => ({
          session: { __typename: "Session", hasGoogleLogin: true },
        }),
        UpdateOrgAllowedLoginMethods: accepted("updateOrgAllowedLoginMethods", {
          allowedLoginMethods: ["google"],
        }),
      },
    );
    await editLoginMethods(user);
    await user.click(checkbox("Sign in with Google"));
    await waitFor(() =>
      expect(sentVariables(sent, "SessionHasGoogleLogin")).toHaveLength(1),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Require Google",
    });
    expect(dialog).toHaveTextContent(
      "Members in your organization will be required to sign in with Google.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Require Google",
    });
    expect(confirm).toBeDisabled();
    // Render's match: case, surrounding and repeated spaces aside.
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "  SUDO  require google ",
    );
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Google is now required."),
    );
    expect(sentVariables(sent, "UpdateOrgAllowedLoginMethods")).toEqual([
      { loginMethods: ["google"], orgId: "org-1" },
    ]);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(checkbox("Sign in with Google")).toBeChecked();
    expect(checkbox("Sign in with Google")).toBeDisabled();
  });

  it("shows disabled keys and sorts the members and API keys affected by requiring email and password", async () => {
    const { user, sent } = await renderCard(
      "OWNER",
      {},
      {
        EnforcedLoginCheck: () => ({
          enforcedLoginCheck: {
            ...NOBODY,
            usersToReauth: [
              {
                __typename: "EnforcedLoginCheckUser",
                id: "usr-carol",
                email: "carol@example.com",
                role: "MEMBER",
                avatarDownload: null,
              },
              {
                __typename: "EnforcedLoginCheckUser",
                id: "usr-alice",
                email: "alice@example.com",
                role: "MEMBER",
                avatarDownload: null,
              },
            ],
            disabledApiTokens: [
              {
                __typename: "EnforcedLoginCheckAPIToken",
                id: "rnd_carol",
                ownerEmail: "carol@example.com",
                lastUsed: null,
                name: "carol-ci",
              },
              {
                __typename: "EnforcedLoginCheckAPIToken",
                id: "rnd_alice",
                ownerEmail: "alice@example.com",
                lastUsed: "2026-12-03T12:00:00Z",
                name: "alice-ci",
              },
              {
                __typename: "EnforcedLoginCheckAPIToken",
                id: "rnd_bob",
                ownerEmail: "bob@example.com",
                lastUsed: "2026-12-01T12:00:00Z",
                name: "bob-ci",
              },
            ],
          },
        }),
      },
    );
    await editLoginMethods(user);
    await user.click(checkbox("Email and password"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Require email and password",
    });
    const modal = within(dialog);
    const members = await modal.findByRole("tab", { name: "Members (2)" });
    const apiKeys = modal.getByRole("tab", { name: "API keys (3)" });
    expect(dialog).toHaveTextContent(
      "Requiring email and password will cause some members to lose access to your organization. Their API keys will also be disabled, causing disruption to services that rely on them.",
    );
    expect(
      within(dialog)
        .getAllByRole("tab")
        .map((tab) => tab.textContent),
    ).toEqual(["Summary", "Members (2)", "API keys (3)"]);
    expect(dialog).toHaveTextContent("Impact of enforcing email and password");
    expect(dialog).toHaveTextContent(
      "API calls using these API keys will fail while they are disabled.",
    );
    expect(modal.getByText("disabled", { selector: "strong" })).toHaveClass(
      "font-semibold",
      "text-destructive",
    );
    const listedEmails = () =>
      within(modal.getByRole("table"))
        .getAllByRole("row")
        .slice(1)
        .map((row) => within(row).getByText(/@example\.com$/).textContent);

    await user.click(members);
    expect(listedEmails()).toEqual(["alice@example.com", "carol@example.com"]);
    await user.click(modal.getByRole("button", { name: "Email" }));
    expect(modal.getByRole("columnheader", { name: "Email" })).toHaveAttribute(
      "aria-sort",
      "descending",
    );
    expect(listedEmails()).toEqual(["carol@example.com", "alice@example.com"]);

    await user.click(apiKeys);
    expect(modal.getByText("disabled", { selector: "strong" })).toHaveClass(
      "font-semibold",
      "text-destructive",
    );
    await user.click(modal.getByRole("button", { name: "API key owner" }));
    expect(listedEmails()).toEqual([
      "carol@example.com",
      "bob@example.com",
      "alice@example.com",
    ]);
    await user.click(modal.getByRole("button", { name: "Last used" }));
    expect(listedEmails()).toEqual([
      "bob@example.com",
      "alice@example.com",
      "carol@example.com",
    ]);
    await user.click(modal.getByRole("button", { name: "Last used" }));
    expect(listedEmails()).toEqual([
      "alice@example.com",
      "bob@example.com",
      "carol@example.com",
    ]);
    expect(sentVariables(sent, "EnforcedLoginCheck")).toEqual([
      { organizationId: "org-1", loginTypes: ["PASSWORD"] },
    ]);
    await user.click(modal.getByRole("button", { name: "Close modal" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(checkbox("Email and password")).not.toBeChecked();
  });

  it("allows any method again after Render's phrase, toasting what is no longer required", async () => {
    const { user, sent } = await renderCard(
      "OWNER",
      { allowedLoginMethods: ["pwd"] },
      {
        UpdateOrgAllowedLoginMethods: accepted("updateOrgAllowedLoginMethods", {
          allowedLoginMethods: [],
        }),
      },
    );
    await editLoginMethods(user);
    await user.click(checkbox("Email and password"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Allow any login method",
    });
    expect(
      within(dialog).getByRole("button", { name: "Close modal" }),
    ).toBeEnabled();
    expect(dialog).toHaveTextContent(
      "Members in your organization will no longer be required to sign in with email and password.",
    );
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo allow any login method",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Allow any login method" }),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "email and password is no longer required.",
      ),
    );
    expect(sentVariables(sent, "UpdateOrgAllowedLoginMethods")).toEqual([
      { loginMethods: [], orgId: "org-1" },
    ]);
  });

  it("asks for the phrase again when the same method is required a second time", async () => {
    const written = [["google"], [], ["google"]];
    const { user, sent } = await renderCard(
      "OWNER",
      {},
      {
        SessionHasGoogleLogin: () => ({
          session: { __typename: "Session", hasGoogleLogin: true },
        }),
        UpdateOrgAllowedLoginMethods: () =>
          accepted("updateOrgAllowedLoginMethods", {
            allowedLoginMethods: written.shift(),
          })(),
      },
    );
    const openDialog = async (name: string) => {
      await editLoginMethods(user);
      await user.click(checkbox("Sign in with Google"));
      await user.click(screen.getByRole("button", { name: "Save" }));
      const dialog = await screen.findByRole("alertdialog", { name });
      return within(dialog).getByLabelText("Sudo Command");
    };
    for (const [name, phrase] of [
      ["Require Google", "sudo require google"],
      ["Allow any login method", "sudo allow any login method"],
    ]) {
      await user.type(await openDialog(name), `${phrase}{Enter}`);
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    }

    const field = await openDialog("Require Google");
    expect(field).toHaveValue("");
    await user.type(field, "{Enter}");
    expect(sentVariables(sent, "UpdateOrgAllowedLoginMethods")).toHaveLength(2);
  });

  it("keeps the dialog open with Render's failure line in it and under the section", async () => {
    const { user } = await renderCard(
      "OWNER",
      {},
      { UpdateOrgAllowedLoginMethods: () => refusal("INTERNAL") },
    );
    await editLoginMethods(user);
    await user.click(checkbox("Email and password"));
    await user.click(checkbox("Sign in with Google"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Require password or Sign in with Google",
    });
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo require password or Sign in with Google",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: "Require password or Sign in with Google",
      }),
    );
    const line =
      "We weren’t able to update the required authentication method for your organization. Try again?";
    await within(dialog).findByText(line);
    expect(within(loginMethodSection()).getByText(line)).toBeInTheDocument();
    expect(toast.success).not.toHaveBeenCalled();
  });

  // Render's Close stays usable while the write runs; the confirm shows
  // its loading state.
  it("keeps Close usable while the write is in flight", async () => {
    const held = holdUntilReleased("UpdateOrgAllowedLoginMethods");
    const { user, sent } = await renderCard(
      "OWNER",
      {},
      {
        UpdateOrgAllowedLoginMethods: accepted("updateOrgAllowedLoginMethods", {
          allowedLoginMethods: ["pwd"],
        }),
      },
      [held.link],
    );
    await editLoginMethods(user);
    await user.click(checkbox("Email and password"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Require email and password",
    });
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo require email and password",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Require email and password",
    });
    await user.click(confirm);
    await waitFor(() => expect(held.held).toHaveLength(1));
    expect(confirm).toBeDisabled();
    const close = within(dialog).getByRole("button", { name: "Close" });
    expect(close).toBeEnabled();
    await user.click(close);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());

    held.release();
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "email and password is now required.",
      ),
    );
    expect(sentVariables(sent, "UpdateOrgAllowedLoginMethods")).toEqual([
      { loginMethods: ["pwd"], orgId: "org-1" },
    ]);
    expect(checkbox("Email and password")).toBeChecked();
  });

  it("opens Sign in with Google when the server's lock-out guard refuses Google alone", async () => {
    const { user } = await renderCard(
      "OWNER",
      {},
      {
        SessionHasGoogleLogin: () => ({
          session: { __typename: "Session", hasGoogleLogin: true },
        }),
        UpdateOrgAllowedLoginMethods: () =>
          refusal("WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN"),
      },
    );
    await editLoginMethods(user);
    await user.click(checkbox("Sign in with Google"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Require Google",
    });
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo require Google",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Require Google" }),
    );
    await screen.findByRole("dialog", { name: "Sign in with Google" });
  });
});

async function editTwoFactor(
  user: ReturnType<typeof userEvent.setup>,
  choice: string,
) {
  await user.click(
    within(twoFactorSection()).getByRole("button", { name: "Edit" }),
  );
  await user.click(
    within(twoFactorSection()).getByRole("combobox", {
      name: "Require two-factor authentication",
    }),
  );
  await user.click(await screen.findByRole("option", { name: choice }));
}

describe("OrganizationSecurityCard: Enforce Two-Factor Authentication (w1/m792)", () => {
  it("enforces 2FA for an Owner who has it, after Render's confirmation", async () => {
    const { user, sent } = await renderCard(
      "OWNER",
      {},
      {
        UserOtpEnabled: () => ({
          user: { __typename: "User", id: "usr-1", otpEnabled: true },
        }),
        UpdateIs2FARequiredForOrg: accepted("updateIs2FARequiredForOrg", {
          is2FARequired: true,
        }),
      },
    );
    expect(
      within(twoFactorSection()).getByRole("combobox", {
        name: "Require two-factor authentication",
      }),
    ).toHaveTextContent("Do not enforce 2FA");
    await editTwoFactor(user, "Enforce 2FA for all users");
    await waitFor(() =>
      expect(sentVariables(sent, "UserOtpEnabled")).toHaveLength(1),
    );
    await user.click(
      within(twoFactorSection()).getByRole("button", { name: "Save" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Enforce two-factor authentication",
    });
    expect(
      within(dialog).getByRole("button", { name: "Close modal" }),
    ).toBeEnabled();
    expect(dialog).toHaveTextContent(
      "Members will lose access to your organization and its resources until they enable two-factor authentication.",
    );
    expect(within(dialog).queryByRole("textbox")).toBeNull();
    await user.click(
      within(dialog).getByRole("button", {
        name: "Enforce two-factor authentication",
      }),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Enforcing two-factor authentication.",
      ),
    );
    expect(sentVariables(sent, "UpdateIs2FARequiredForOrg")).toEqual([
      { enable: true, orgId: "org-1" },
    ]);
  });

  it("tells an Owner without 2FA to enable it first", async () => {
    const { user, sent } = await renderCard("OWNER");
    await editTwoFactor(user, "Enforce 2FA for all users");
    await user.click(
      within(twoFactorSection()).getByRole("button", { name: "Save" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "You do not have two-factor authentication enabled",
    });
    expect(
      within(dialog).getByRole("button", { name: "Close modal" }),
    ).toBeEnabled();
    expect(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    ).toHaveAttribute("href", "/settings#two-factor-authentication");
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sentVariables(sent, "UpdateIs2FARequiredForOrg")).toEqual([]);
  });

  it("stops enforcing at once, with Render's toast", async () => {
    const { user, sent } = await renderCard(
      "OWNER",
      { is2FARequired: true },
      {
        UpdateIs2FARequiredForOrg: accepted("updateIs2FARequiredForOrg", {
          is2FARequired: false,
        }),
      },
    );
    await editTwoFactor(user, "Do not enforce 2FA");
    await user.click(
      within(twoFactorSection()).getByRole("button", { name: "Save" }),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Allowing sign-in without two-factor authentication.",
      ),
    );
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(sentVariables(sent, "UpdateIs2FARequiredForOrg")).toEqual([
      { enable: false, orgId: "org-1" },
    ]);
  });

  it("shows Render's failure line under the section and keeps the row editing", async () => {
    const { user } = await renderCard(
      "OWNER",
      { is2FARequired: true },
      { UpdateIs2FARequiredForOrg: () => refusal("INTERNAL") },
    );
    await editTwoFactor(user, "Do not enforce 2FA");
    await user.click(
      within(twoFactorSection()).getByRole("button", { name: "Save" }),
    );
    await within(twoFactorSection()).findByText(
      "We weren’t able to update the two-factor authentication settings for your organization. Try again?",
    );
    expect(
      within(twoFactorSection()).getByRole("button", { name: "Cancel" }),
    ).toBeInTheDocument();
  });

  // Render's 2FA confirmation has no loading state: both buttons stay as
  // they are while the write runs.
  it("keeps both buttons as they are while enforcing is in flight", async () => {
    const held = holdUntilReleased("UpdateIs2FARequiredForOrg");
    const { user, sent } = await renderCard(
      "OWNER",
      {},
      {
        UserOtpEnabled: () => ({
          user: { __typename: "User", id: "usr-1", otpEnabled: true },
        }),
        UpdateIs2FARequiredForOrg: accepted("updateIs2FARequiredForOrg", {
          is2FARequired: true,
        }),
      },
      [held.link],
    );
    await editTwoFactor(user, "Enforce 2FA for all users");
    await waitFor(() =>
      expect(sentVariables(sent, "UserOtpEnabled")).toHaveLength(1),
    );
    await user.click(
      within(twoFactorSection()).getByRole("button", { name: "Save" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Enforce two-factor authentication",
    });
    const enforce = within(dialog).getByRole("button", {
      name: "Enforce two-factor authentication",
    });
    await user.click(enforce);
    await waitFor(() => expect(held.held).toHaveLength(1));
    expect(enforce).toBeEnabled();
    expect(within(dialog).getByRole("button", { name: "Close" })).toBeEnabled();
    // A second press while the write runs sends nothing more.
    await user.click(enforce);
    expect(held.held).toHaveLength(1);

    held.release();
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Enforcing two-factor authentication.",
      ),
    );
    expect(sentVariables(sent, "UpdateIs2FARequiredForOrg")).toEqual([
      { enable: true, orgId: "org-1" },
    ]);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("opens the precondition when the server's lock-out guard refuses", async () => {
    const { user } = await renderCard(
      "OWNER",
      {},
      {
        UserOtpEnabled: () => ({
          user: { __typename: "User", id: "usr-1", otpEnabled: true },
        }),
        UpdateIs2FARequiredForOrg: () =>
          refusal("WORKSPACE_2FA_ADMIN_NOT_ENROLLED"),
      },
    );
    await editTwoFactor(user, "Enforce 2FA for all users");
    await user.click(
      within(twoFactorSection()).getByRole("button", { name: "Save" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Enforce two-factor authentication",
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: "Enforce two-factor authentication",
      }),
    );
    await screen.findByRole("dialog", {
      name: "You do not have two-factor authentication enabled",
    });
  });
});

describe("OrganizationSecurityCard: the keyboard (w3-routine/396)", () => {
  const OWN_2FA = {
    UserOtpEnabled: () => ({
      user: { __typename: "User", id: "usr-1", otpEnabled: true },
    }),
  };
  const button = (section: HTMLElement, name: string) =>
    within(section).getByRole("button", { name });
  const expectEditFocused = (section: () => HTMLElement) =>
    waitFor(() => expect(button(section(), "Edit")).toHaveFocus());

  /** Chooses "Enforce 2FA for all users" and presses Save. */
  async function saveEnforcing(user: ReturnType<typeof userEvent.setup>) {
    await editTwoFactor(user, "Enforce 2FA for all users");
    await press(user, button(twoFactorSection(), "Save"));
  }

  /** Checks a sign-in method and presses Save. */
  async function saveMethod(
    user: ReturnType<typeof userEvent.setup>,
    method: string,
  ) {
    await editLoginMethods(user);
    await user.click(checkbox(method));
    await press(user, button(loginMethodSection(), "Save"));
  }

  it("goes to Edit once 2FA is no longer enforced", async () => {
    const { user } = await renderCard(
      "OWNER",
      { is2FARequired: true },
      {
        UpdateIs2FARequiredForOrg: accepted("updateIs2FARequiredForOrg", {
          is2FARequired: false,
        }),
      },
    );
    await editTwoFactor(user, "Do not enforce 2FA");
    await press(user, button(twoFactorSection(), "Save"));
    await expectEditFocused(twoFactorSection);
  });

  it("goes to Edit once 2FA is enforced from its dialog", async () => {
    const { user } = await renderCard(
      "OWNER",
      {},
      {
        ...OWN_2FA,
        UpdateIs2FARequiredForOrg: accepted("updateIs2FARequiredForOrg", {
          is2FARequired: true,
        }),
      },
    );
    await saveEnforcing(user);
    const dialog = await screen.findByRole("alertdialog");
    await press(user, button(dialog, "Enforce two-factor authentication"));
    await expectEditFocused(twoFactorSection);
  });

  it("goes to Edit once a login method is required", async () => {
    const { user } = await renderCard(
      "OWNER",
      {},
      {
        UpdateOrgAllowedLoginMethods: accepted("updateOrgAllowedLoginMethods", {
          allowedLoginMethods: ["pwd"],
        }),
      },
    );
    await saveMethod(user, "Email and password");
    await user.type(
      await screen.findByLabelText("Sudo Command"),
      "sudo require email and password{Enter}",
    );
    await expectEditFocused(loginMethodSection);
  });

  it.each([
    ["confirmation", "alertdialog", OWN_2FA],
    ["precondition", "dialog", {}],
  ])("goes to Edit on Close in the 2FA %s", async (_, role, answers) => {
    const { user } = await renderCard("OWNER", {}, answers);
    await saveEnforcing(user);
    await press(user, button(await screen.findByRole(role), "Close"));
    await expectEditFocused(twoFactorSection);
  });

  it.each([
    ["confirmation", "alertdialog", "Email and password"],
    ["precondition", "dialog", "Sign in with Google"],
  ])("goes to Edit on Close in the login %s", async (_, role, method) => {
    const { user } = await renderCard("OWNER");
    await saveMethod(user, method);
    await press(user, button(await screen.findByRole(role), "Close"));
    await expectEditFocused(loginMethodSection);
  });

  it("comes back to Save when the change is refused", async () => {
    const { user } = await renderCard(
      "OWNER",
      { is2FARequired: true },
      { UpdateIs2FARequiredForOrg: () => refusal("INTERNAL") },
    );
    await editTwoFactor(user, "Do not enforce 2FA");
    await press(user, button(twoFactorSection(), "Save"));
    await within(twoFactorSection()).findByRole("alert");
    await waitFor(() =>
      expect(button(twoFactorSection(), "Save")).toHaveFocus(),
    );
  });

  it.each([
    ["2FA", twoFactorSection],
    ["the login method", loginMethodSection],
  ])(
    "stays with the button clicked, on Edit and Cancel of %s",
    async (_, section) => {
      const { user } = await renderCard("OWNER");
      await user.click(button(section(), "Edit"));
      expect(button(section(), "Cancel")).toHaveFocus();
      await user.click(button(section(), "Cancel"));
      expect(button(section(), "Edit")).toHaveFocus();
    },
  );
});

describe("OrganizationSecurityCard: a Member or Guest (w1/m792)", () => {
  it.each(["MEMBER", "GUEST"] as const)(
    "shows a %s one notice and neither setting",
    async (role) => {
      await renderCard(role, {
        allowedLoginMethods: ["pwd"],
        is2FARequired: true,
      });
      expect(
        screen.getByText("Only Owners can change these settings."),
      ).toBeInTheDocument();
      expect(screen.queryByRole("checkbox")).toBeNull();
      expect(screen.queryByRole("combobox")).toBeNull();
      expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    },
  );
});
