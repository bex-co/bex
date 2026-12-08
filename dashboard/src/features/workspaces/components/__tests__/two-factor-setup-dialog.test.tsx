import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { memoryStorage } from "@/test/mocks/storage";
import {
  SessionHasGoogleLoginDocument,
  UserOtpEnabledDocument,
} from "@/graphql/definitions";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import { TwoFactorSetupDialog } from "@/features/workspaces/components/two-factor-setup-dialog";
import {
  clearLoginBlocks,
  reportLoginRefusal,
} from "@/features/workspaces/lib/workspace-login-block";
import type {
  WorkspaceOrganizationRef,
  WorkspaceView,
} from "@/features/workspaces/types";
import { switchLanguage } from "@/i18n/init";

/** bex-api's two own-account answers; `undefined` is a read not answered. */
const own = vi.hoisted(() => ({
  otpEnabled: false as boolean | undefined,
  hasGoogleLogin: false as boolean | undefined,
  reads: [] as unknown[],
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: (document: unknown, options: { skip: boolean }) => {
    if (options.skip) return { data: undefined };
    own.reads.push(document);
    if (document === UserOtpEnabledDocument) {
      return own.otpEnabled === undefined
        ? { data: undefined }
        : { data: { user: { id: "usr-1", otpEnabled: own.otpEnabled } } };
    }
    return own.hasGoogleLogin === undefined
      ? { data: undefined }
      : { data: { session: { hasGoogleLogin: own.hasGoogleLogin } } };
  },
}));

const TITLE = "It’s time to set up two-factor authentication for your account";
const DISMISSED_KEY = "bex-required-2fa-dismissed";

function workspace(
  id: string,
  name: string,
  over: Partial<WorkspaceView> = {},
): WorkspaceView {
  return {
    id,
    name,
    slug: name.toLowerCase(),
    plan: "pro",
    role: "developer",
    createdAt: null,
    requireTwoFactor: false,
    requireGoogleLogin: false,
    organization: null,
    primary: false,
    privacy: null,
    ...over,
  };
}

const ORG: WorkspaceOrganizationRef = {
  id: "org-1",
  name: "Acme Corp",
  primaryWorkspaceId: "tea-gamma",
  requireTwoFactor: true,
  requireGoogleLogin: false,
};

const HOME = workspace("tea-home", "Home");
const ACME = workspace("tea-acme", "Acme", { requireTwoFactor: true });
const BETA = workspace("tea-beta", "Beta", { requireTwoFactor: true });
const GAMMA = workspace("tea-gamma", "Gamma", { organization: ORG });

async function renderDialog({
  path = "/",
  list = [HOME, ACME],
  current = "tea-home",
}: { path?: string; list?: WorkspaceView[]; current?: string } = {}) {
  const rootRoute = createRootRoute({
    component: () => (
      <WorkspaceContext.Provider
        value={{
          workspaces: list,
          currentWorkspaceId: current,
          currentWorkspace: list.find((w) => w.id === current) ?? null,
          setCurrentWorkspaceId: vi.fn(),
          loading: false,
          error: undefined,
          refetch: vi.fn(),
        }}
      >
        <TwoFactorSetupDialog />
        <Outlet />
      </WorkspaceContext.Provider>
    ),
  });
  const page = (path: string, text: string) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path,
      component: () => <p>{text}</p>,
    });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      page("/", "Services page"),
      page("/settings", "Account settings page"),
      page("/org/$orgId/settings", "Org settings page"),
    ]),
    history: createMemoryHistory({ initialEntries: [path] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  const view = render(<RouterProvider router={router} />);
  await screen.findByText(/page$/);
  return { router, ...view };
}

beforeEach(() => {
  clearLoginBlocks();
  own.otpEnabled = false;
  own.hasGoogleLogin = false;
  own.reads.length = 0;
  vi.stubGlobal("localStorage", memoryStorage());
});

afterEach(() => {
  clearLoginBlocks();
  vi.unstubAllGlobals();
});

describe("TwoFactorSetupDialog (w1/259)", () => {
  it("names the one workspace that requires 2FA, with Close focused beside Go to settings", async () => {
    await renderDialog();

    const dialog = await screen.findByRole("dialog", { name: TITLE });
    expect(dialog).toHaveAccessibleDescription(
      "Your team now requires two-factor authentication. Until you enable 2FA, you won’t be able to access the team and its resources.",
    );
    expect(
      within(dialog)
        .getAllByRole("listitem")
        .map((row) => row.textContent),
    ).toEqual([expect.stringContaining("Acme")]);
    const close = within(dialog).getByRole("button", { name: "Close" });
    await waitFor(() => expect(close).toHaveFocus());
    expect(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    ).toHaveAttribute("href", "/settings#account-security");
  });

  it("lists every requiring workspace, an org's included, in the plural", async () => {
    await renderDialog({ list: [HOME, ACME, BETA, GAMMA] });

    const dialog = await screen.findByRole("dialog", { name: TITLE });
    expect(dialog).toHaveAccessibleDescription(
      "Your teams now require two-factor authentication. Until you enable 2FA, you won’t be able to access these teams and their resources.",
    );
    const rows = within(dialog).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(rows[2]).toHaveTextContent("Gamma");
  });

  it.each([
    ["Close", async () => screen.getByRole("button", { name: "Close" })],
    ["Escape", null],
  ])("stays dismissed after %s", async (_, control) => {
    const user = userEvent.setup();
    const first = await renderDialog();
    await screen.findByRole("dialog");

    if (control) await user.click(await control());
    else await user.keyboard("{Escape}");

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(first.router.state.location.pathname).toBe("/");
    expect(localStorage.getItem(DISMISSED_KEY)).toBe("1");
    first.unmount();

    own.reads.length = 0;
    await renderDialog();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(own.reads).toEqual([]);
  });

  it("goes to account security from Go to settings, and stays dismissed", async () => {
    const user = userEvent.setup();
    const { router } = await renderDialog();
    const dialog = await screen.findByRole("dialog");

    await user.click(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    );

    expect(
      await screen.findByText("Account settings page"),
    ).toBeInTheDocument();
    expect(router.state.location.hash).toBe("account-security");
    expect(localStorage.getItem(DISMISSED_KEY)).toBe("1");
    await act(() => router.navigate({ to: "/" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it.each([
    ["the member has 2FA", true],
    ["the read has not answered or failed", undefined],
  ])("stays away when %s", async (_, otpEnabled) => {
    own.otpEnabled = otpEnabled;

    await renderDialog();

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(own.reads).toContain(UserOtpEnabledDocument);
  });

  // Nobody is asked about their account while nothing could be shown.
  it.each([
    ["no workspace requires 2FA", { list: [HOME] }],
    [
      "the workspace in use requires it (its own dialog says so)",
      { current: "tea-acme" },
    ],
    ["the page is account settings", { path: "/settings" }],
    [
      "the page is an org's whose setting requires it",
      { path: "/org/org-1/settings", list: [HOME, GAMMA] },
    ],
  ])("stays away, reading nothing, when %s", async (_, options) => {
    await renderDialog(options);

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(own.reads).toEqual([]);
  });

  it.each([
    ["the workspace in use", { workspaceId: "tea-home", organization: null }],
    [
      "the org whose page this is",
      { workspaceId: null, organization: { id: "org-1", name: "Acme Corp" } },
    ],
  ])("makes way for the dialog of a refusal of %s", async (_, refused) => {
    await renderDialog({ path: "/org/org-1/settings" });
    await screen.findByRole("dialog");

    act(() => reportLoginRefusal({ ...refused, requirement: "googleLogin" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    // Not a dismissal: it returns once the refusal is gone.
    expect(localStorage.getItem(DISMISSED_KEY)).toBeNull();
  });

  // The sign-in dialog comes first, even before the refusal has arrived.
  it.each([
    ["is not Google", false, false],
    ["has not answered", undefined, false],
    ["is Google", true, true],
  ])(
    "where the workspace in use requires Google and the sign-in %s",
    async (_, hasGoogleLogin, shown) => {
      own.hasGoogleLogin = hasGoogleLogin;
      const home = { ...HOME, requireGoogleLogin: true };

      await renderDialog({ list: [home, ACME] });

      expect(own.reads).toContain(SessionHasGoogleLoginDocument);
      expect(screen.queryByRole("dialog") !== null).toBe(shown);
    },
  );

  describe("in every dashboard language", () => {
    afterEach(async () => {
      await act(() => switchLanguage("en"));
    });

    it.each([
      [
        "de",
        "Zeit, die Zwei-Faktor-Authentifizierung für dein Konto einzurichten",
        "Schließen",
      ],
      [
        "es",
        "Es hora de configurar la autenticación de dos factores en tu cuenta",
        "Cerrar",
      ],
      ["ja", "アカウントの二要素認証を設定しましょう", "閉じる"],
      ["ko", "이제 계정에 2단계 인증을 설정할 때입니다", "닫기"],
      [
        "pt",
        "É hora de configurar a autenticação em duas etapas na sua conta",
        "Fechar",
      ],
      [
        "ru",
        "Пора настроить двухфакторную аутентификацию для вашего аккаунта",
        "Закрыть",
      ],
      ["zh", "是时候为你的账户设置两步验证了", "关闭"],
    ] as const)("%s", async (language, title, close) => {
      await act(() => switchLanguage(language));

      await renderDialog();

      const dialog = await screen.findByRole("dialog", { name: title });
      expect(
        within(dialog).getByRole("button", { name: close }),
      ).toBeInTheDocument();
      expect(dialog).toHaveAccessibleDescription(/2FA/);
    });
  });
});
