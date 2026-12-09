import type { ReactElement } from "react";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { shape } from "@/test/card-shape";
import { WorkspaceLoginRequirementCard } from "@/features/workspaces/components/workspace-login-requirement-card";
import { WorkspaceLoginRequirementCardSkeleton } from "@/features/workspaces/components/workspace-login-requirement-card-skeleton";
import type { WorkspaceView } from "@/features/workspaces/types";

// The two-factor requirement of the shared login-requirement card (w22/m402);
// its Google login sibling is pinned in
// workspace-login-requirement-card-google-login.test.tsx.
function WorkspaceTwoFactorCard(props: {
  workspace: WorkspaceView;
  onChangePlan: () => void;
}) {
  return <WorkspaceLoginRequirementCard requirement="twoFactor" {...props} />;
}

function WorkspaceTwoFactorCardSkeleton() {
  return <WorkspaceLoginRequirementCardSkeleton requirement="twoFactor" />;
}

const mutate = vi.hoisted(() => vi.fn());
// What the admin's own read, `user { otpEnabled }` (w1/m755), answers:
// undefined is a read that has not answered or failed.
const own = vi.hoisted(() => ({
  otpEnabled: undefined as boolean | undefined,
}));
// The confirmation's read (w7/m471) answers nothing yet: its list is pinned
// in workspace-login-requirement-confirm.test.tsx. The mutation reports
// itself in flight as Apollo's does, so the confirmation's pending state is
// the card's own.
vi.mock("@apollo/client/react", async () => {
  const { useState } = await import("react");
  const { UserOtpEnabledDocument } = await import("@/graphql/definitions");
  return {
    useMutation: () => {
      const [loading, setLoading] = useState(false);
      const run = async (options: unknown) => {
        setLoading(true);
        try {
          return await mutate(options);
        } finally {
          setLoading(false);
        }
      };
      return [run, { loading }];
    },
    useQuery: (document: unknown, options?: { skip?: boolean }) =>
      document === UserOtpEnabledDocument &&
      !options?.skip &&
      own.otpEnabled !== undefined
        ? { data: { user: { id: "usr-1", otpEnabled: own.otpEnabled } } }
        : { data: undefined, error: undefined },
  };
});

const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());
const changePlan = vi.fn();
vi.mock("sonner", () => ({
  toast: { success: toastSuccess, error: toastError },
}));

// `role` is "admin" for every membership the workspace list returns, whatever
// the member's real role (a live developer's workspace says "admin"), so the
// card must decide from the capability check, never from this field.
const WORKSPACE: WorkspaceView = {
  id: "tea-acme",
  name: "Acme",
  slug: "acme",
  plan: "pro",
  role: "admin",
  createdAt: null,
  requireTwoFactor: false,
  requireGoogleLogin: false,
  organization: null,
  primary: false,
  privacy: null,
};

const CONFIRM_TITLE =
  "Confirm two-factor authentication requirement across team";
const PRECONDITION_TITLE = "You do not have two-factor authentication enabled";

/** Turns the requirement on: the switch, then the confirmation (w7/m471). */
async function turnOn(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("switch"));
  await user.click(
    await screen.findByRole("button", { name: "Confirm and enforce" }),
  );
}

/** The confirmation, open. */
function confirmation() {
  return screen.getByRole("alertdialog", { name: CONFIRM_TITLE });
}

/** The card links to account security, so it renders under a real router. */
async function renderCard(ui: ReactElement) {
  const rootRoute = createRootRoute();
  const route = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => ui,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  return render(<RouterProvider router={router} />);
}

function asAdmin() {
  vi.mocked(useCapabilities).mockReturnValue(
    mockCapabilities({ role: "ADMIN", canManage: true }),
  );
}

function asRole(role: string) {
  vi.mocked(useCapabilities).mockReturnValue(
    mockCapabilities({ role: role.toUpperCase(), canManage: false }),
  );
}

beforeEach(() => {
  asAdmin();
  own.otpEnabled = undefined;
  mutate.mockReset();
  mutate.mockResolvedValue({ data: {} });
  toastSuccess.mockReset();
  toastError.mockReset();
  changePlan.mockReset();
});

describe("WorkspaceTwoFactorCard — admin (w22/m402)", () => {
  it("explains the enforcement in Render's terms", async () => {
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    expect(
      screen.getByRole("heading", { name: "Two-factor authentication" }),
    ).toBeInTheDocument();
    const description = document.querySelector(
      '[data-slot="card-description"]',
    );
    expect(description).toHaveTextContent(
      "Members without two-factor authentication (2FA) can't access this workspace's resources or settings until they enable it.",
    );
    expect(description).toHaveTextContent(
      "Their API keys and SSH keys are blocked until then too.",
    );
    expect(description).toHaveTextContent(
      "Only workspace admins can change this setting.",
    );
  });

  // Render confirms the change by the switch and its notice alone: no
  // toast either way (w1/216).
  it("turns the requirement on with the switch, without a toast", async () => {
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    const toggle = screen.getByRole("switch", {
      name: "Enforce two-factor authentication (2FA)",
    });
    expect(toggle).not.toBeChecked();
    await user.click(toggle);
    // It asks first, and writes nothing until confirmed.
    expect(mutate).not.toHaveBeenCalled();
    await user.click(
      await screen.findByRole("button", { name: "Confirm and enforce" }),
    );

    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-acme", enabled: true },
    });
    // Written, the confirmation closes.
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });

  // Render's confirmation stays open while the setting is written, its
  // Confirm disabled; Cancel stays available, as on Render.
  it("keeps the confirmation open and pending until the setting is written", async () => {
    let written!: (value: unknown) => void;
    mutate.mockReturnValue(
      new Promise((resolve) => {
        written = resolve;
      }),
    );
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await turnOn(user);

    const dialog = confirmation();
    expect(
      within(dialog).getByRole("button", { name: "Confirm and enforce" }),
    ).toBeDisabled();
    expect(
      within(dialog).getByRole("button", { name: "Cancel" }),
    ).toBeEnabled();
    written({ data: {} });
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );
  });

  // w1/m755: Render's switch checks the admin first. An admin without 2FA of
  // their own reads why they cannot, instead of a confirmation they could
  // not complete, and nothing is written.
  it("opens Render's precondition dialog when the admin has no second factor", async () => {
    own.otpEnabled = false;
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await user.click(screen.getByRole("switch"));

    const dialog = await screen.findByRole("dialog", {
      name: PRECONDITION_TITLE,
    });
    expect(dialog).toHaveTextContent(
      "You cannot enforce two-factor authentication for your team until you've enabled it for yourself.",
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    ).toHaveAttribute("href", "/settings#two-factor-authentication");
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(mutate).not.toHaveBeenCalled();
    expect(screen.getByRole("switch")).not.toBeChecked();
  });

  // An admin with 2FA gets the confirmation; so does one whose read has not
  // answered or failed (bex's choice, where Render opens the precondition
  // dialog): the server's own guard then decides.
  it.each([
    ["has a second factor", true],
    ["has no answer yet", undefined],
  ])("opens the confirmation when the admin %s", async (_case, otpEnabled) => {
    own.otpEnabled = otpEnabled;
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await user.click(screen.getByRole("switch"));

    expect(
      await screen.findByRole("alertdialog", { name: CONFIRM_TITLE }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("dialog", { name: PRECONDITION_TITLE }),
    ).not.toBeInTheDocument();
  });

  it("turns it off from the on state, without a toast", async () => {
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={{ ...WORKSPACE, requireTwoFactor: true }}
        onChangePlan={changePlan}
      />,
    );

    const toggle = screen.getByRole("switch");
    expect(toggle).toBeChecked();
    await user.click(toggle);

    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-acme", enabled: false },
    });
    // Written: the switch is no longer busy.
    await waitFor(() => expect(screen.getByRole("switch")).toBeEnabled());
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });

  // The refusals are decided by their codes: the server's wording
  // ("reworded by the server") is never what the admin reads. The lock-out
  // guard's 409 opens the precondition dialog its read would have (w1/m755).
  it("opens the precondition dialog for the admin-not-enrolled refusal", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError("WORKSPACE_2FA_ADMIN_NOT_ENROLLED"),
    );
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await turnOn(user);

    const dialog = await screen.findByRole("dialog", {
      name: PRECONDITION_TITLE,
    });
    expect(dialog).not.toHaveTextContent("reworded by the server");
    expect(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    ).toHaveAttribute("href", "/settings#two-factor-authentication");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    // The card no longer shows its inline lock-out alert.
    expect(
      screen.queryByText("Couldn't change the two-factor setting"),
    ).not.toBeInTheDocument();
    // The write did not happen, so the switch still shows the stored value.
    expect(screen.getByRole("switch")).not.toBeChecked();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  // Any other refusal of turning it on stays in the confirmation: a coded one
  // in its own words, which say why.
  it("keeps the unavailable refusal in the confirmation, without an enroll link", async () => {
    mutate.mockRejectedValue(codedGraphQLError("WORKSPACE_2FA_UNAVAILABLE"));
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await turnOn(user);

    expect(await within(confirmation()).findByRole("alert")).toHaveTextContent(
      "Two-factor enforcement is unavailable on this installation, so it can't be turned on.",
    );
    expect(
      screen.queryByRole("link", { name: "Go to settings" }),
    ).not.toBeInTheDocument();
  });

  it("shows Render's apology in the confirmation for a failure with no code", async () => {
    mutate.mockRejectedValue(new Error("Failed to fetch"));
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await turnOn(user);

    const alert = await within(confirmation()).findByRole("alert");
    expect(alert).toHaveTextContent(
      "We're sorry. We weren't able to enforce two-factor authentication for this team. Try again?",
    );
    expect(alert).not.toHaveTextContent("Failed to fetch");
    expect(
      within(confirmation()).getByRole("button", {
        name: "Confirm and enforce",
      }),
    ).toBeEnabled();
  });

  it("clears a refusal when the next attempt starts", async () => {
    mutate.mockRejectedValueOnce(
      codedGraphQLError("WORKSPACE_2FA_UNAVAILABLE"),
    );
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await turnOn(user);
    expect(
      await within(confirmation()).findByRole("alert"),
    ).toBeInTheDocument();
    await user.click(
      within(confirmation()).getByRole("button", {
        name: "Confirm and enforce",
      }),
    );

    await waitFor(() =>
      expect(screen.queryByRole("alert")).not.toBeInTheDocument(),
    );
  });

  // Turning it off writes at once, so a failure is Render's error toast,
  // which stays until it is dismissed, in Render's apology whatever the
  // server said or whether it answered; nothing shows under the switch
  // (w1/216).
  it.each([
    ["the server refuses it", codedGraphQLError("FORBIDDEN")],
    ["the server cannot be reached", new Error("Failed to fetch")],
  ])(
    "shows Render's error toast when turning it off fails: %s",
    async (_case, failure) => {
      mutate.mockRejectedValue(failure);
      const user = userEvent.setup();
      await renderCard(
        <WorkspaceTwoFactorCard
          workspace={{ ...WORKSPACE, requireTwoFactor: true }}
          onChangePlan={changePlan}
        />,
      );

      await user.click(screen.getByRole("switch"));

      await waitFor(() =>
        expect(toastError).toHaveBeenCalledWith(
          "We're sorry. We weren't able to remove enforced two-factor authentication for this team. Try again?",
          { duration: Infinity, closeButton: true },
        ),
      );
      expect(toastError).toHaveBeenCalledOnce();
      expect(toastSuccess).not.toHaveBeenCalled();
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      // Not written: the switch still shows it on, and can be tried again.
      expect(screen.getByRole("switch")).toBeChecked();
      expect(screen.getByRole("switch")).toBeEnabled();
    },
  );
});

// Render's plan table keeps "Enforce 2FA & Google login" to Pro and higher.
describe("WorkspaceTwoFactorCard — below Pro (w7/070)", () => {
  const HOBBY: WorkspaceView = { ...WORKSPACE, plan: "hobby" };
  const PLAN_NOTICE =
    "Enforcing two-factor authentication requires the Pro plan or higher.";

  it("keeps an admin's switch off and offers the plan change", async () => {
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard workspace={HOBBY} onChangePlan={changePlan} />,
    );

    const toggle = screen.getByRole("switch", {
      name: "Enforce two-factor authentication (2FA)",
    });
    expect(toggle).toBeDisabled();
    expect(screen.getByText(new RegExp(PLAN_NOTICE))).toBeInTheDocument();
    await user.click(toggle);
    expect(mutate).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Change plan" }));
    expect(changePlan).toHaveBeenCalledOnce();
  });

  it("lets an admin turn off a requirement the workspace already has", async () => {
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={{ ...HOBBY, requireTwoFactor: true }}
        onChangePlan={changePlan}
      />,
    );

    const toggle = screen.getByRole("switch");
    expect(toggle).toBeChecked();
    expect(toggle).toBeEnabled();
    expect(
      screen.getByText(/keeps it until an admin turns it off/),
    ).toBeInTheDocument();
    await user.click(toggle);
    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-acme", enabled: false },
    });
  });

  it("tells a member why, without the plan change", async () => {
    asRole("developer");
    await renderCard(
      <WorkspaceTwoFactorCard workspace={HOBBY} onChangePlan={changePlan} />,
    );

    expect(screen.getByText(new RegExp(PLAN_NOTICE))).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Change plan" }),
    ).not.toBeInTheDocument();
  });

  it("says nothing about the plan on Pro", async () => {
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    expect(screen.queryByText(new RegExp(PLAN_NOTICE))).not.toBeInTheDocument();
    expect(screen.getByRole("switch")).toBeEnabled();
  });

  it("reads the server's plan refusal by its code", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError("PLAN_FEATURE_REQUIRED", {
        feature: "twoFactorEnforcement",
        plan: "hobby",
        requiredPlan: "pro",
      }),
    );
    const user = userEvent.setup();
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    await turnOn(user);

    const alert = await within(confirmation()).findByRole("alert");
    expect(alert).toHaveTextContent(PLAN_NOTICE);
    expect(alert).not.toHaveTextContent("reworded by the server");
  });
});

describe("WorkspaceTwoFactorCard — everyone else (w22/m402)", () => {
  it.each(["developer", "viewer", "billing", "contributor"])(
    "shows a %s the state without a control",
    async (role) => {
      asRole(role);
      await renderCard(
        <WorkspaceTwoFactorCard
          workspace={WORKSPACE}
          onChangePlan={changePlan}
        />,
      );

      expect(screen.queryByRole("switch")).not.toBeInTheDocument();
      expect(screen.getByText("Not required")).toBeInTheDocument();
      expect(
        screen.getByText(/Only workspace admins can change this setting/),
      ).toBeInTheDocument();
    },
  );

  it("says when the workspace requires it", async () => {
    asRole("developer");
    await renderCard(
      <WorkspaceTwoFactorCard
        workspace={{ ...WORKSPACE, requireTwoFactor: true }}
        onChangePlan={changePlan}
      />,
    );

    expect(screen.getByText("Required")).toBeInTheDocument();
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    expect(mutate).not.toHaveBeenCalled();
  });

  it("offers no control and no verdict while the capability check is in flight", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: null, canManage: false, loading: true }),
    );
    const { container } = await renderCard(
      <WorkspaceTwoFactorCard
        workspace={WORKSPACE}
        onChangePlan={changePlan}
      />,
    );

    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    expect(screen.queryByText("Not required")).not.toBeInTheDocument();
    expect(
      container.querySelector('[data-skeleton-region="two-factor-control"]'),
    ).toHaveClass("h-5", "w-9");
  });
});

// Shape parity: the preview is the ready card's own
// anatomy with only the role-dependent control held as a placeholder.
describe("WorkspaceTwoFactorCardSkeleton matches the card (w22/m402)", () => {
  async function renderReady(workspace: WorkspaceView) {
    const { container } = await renderCard(
      <WorkspaceTwoFactorCard
        workspace={workspace}
        onChangePlan={changePlan}
      />,
    );
    return container.querySelector<HTMLElement>('[data-slot="card"]')!;
  }

  it.each([
    ["an admin", asAdmin],
    ["a non-admin", () => asRole("developer")],
  ])("has the same card, header and row as %s sees", async (_who, as) => {
    as();
    const { container } = render(<WorkspaceTwoFactorCardSkeleton />);
    const pending = container.querySelector<HTMLElement>('[data-slot="card"]')!;
    const ready = await renderReady(WORKSPACE);

    expect(pending.className).toBe(ready.className);
    expect(shape(pending.querySelector('[data-slot="card-header"]')!)).toBe(
      shape(ready.querySelector('[data-slot="card-header"]')!),
    );
    const pendingContent = pending.querySelector('[data-slot="card-content"]')!;
    const readyContent = ready.querySelector('[data-slot="card-content"]')!;
    expect(pendingContent.className).toBe(readyContent.className);
    const pendingRow = pendingContent.firstElementChild!;
    const readyRow = readyContent.firstElementChild!;
    expect(pendingRow.className).toBe(readyRow.className);
    // The label is static copy, so it is the same element with the same text.
    expect(shape(pendingRow.firstElementChild!)).toBe(
      shape(readyRow.firstElementChild!),
    );
  });

  it("holds the switch's own box, and offers no control before its data exists", async () => {
    const { container } = render(<WorkspaceTwoFactorCardSkeleton />);
    const placeholder = container.querySelector<HTMLElement>(
      '[data-skeleton-region="two-factor-control"]',
    )!;
    const ready = await renderReady(WORKSPACE);
    const toggle = ready.querySelector<HTMLElement>('[role="switch"]')!;

    for (const box of ["h-5", "w-9", "shrink-0", "rounded-full"]) {
      expect(placeholder).toHaveClass(box);
      expect(toggle).toHaveClass(box);
    }
    expect(container.querySelector("button, [role='switch'], a")).toBeNull();
  });

  // w7/089: a non-admin's card shows the state badge, which is wider than the
  // switch and at phone width can wrap under the label, so a frame that knows
  // the caller is not an admin holds that badge's own box.
  it.each([false, true])(
    "holds a non-admin's state badge's box (required: %s)",
    async (required) => {
      asRole("developer");
      const { container } = render(
        <WorkspaceLoginRequirementCardSkeleton
          requirement="twoFactor"
          status={required}
        />,
      );
      const placeholder = container.querySelector<HTMLElement>(
        '[data-skeleton-region="two-factor-control"]',
      )!;
      const reserved = placeholder.querySelector('[data-slot="badge"]')!;
      const ready = await renderReady({
        ...WORKSPACE,
        requireTwoFactor: required,
      });
      const badge = ready.querySelector('[data-slot="badge"]')!;

      expect(badge).toHaveTextContent(required ? "Required" : "Not required");
      expect(reserved.textContent).toBe(badge.textContent);
      expect(reserved.className).toBe(`${badge.className} invisible`);
      expect(placeholder.lastElementChild).toHaveAttribute(
        "data-slot",
        "skeleton",
      );
      expect(container.querySelector("button, [role='switch'], a")).toBeNull();
    },
  );
});
