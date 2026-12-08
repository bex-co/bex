import { useEffect, useState, type ReactNode } from "react";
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
import { WorkspaceContext } from "@/features/workspaces/context/context";
import { WorkspaceLoginGate } from "@/features/workspaces/components/workspace-login-gate";
import type {
  LoginRefusalOrganization,
  WorkspaceLoginRequirement,
} from "@/common/apollo/auth-error-link";
import {
  clearLoginBlocks,
  reportLoginRefusal,
  workspaceLoginBlock,
} from "@/features/workspaces/lib/workspace-login-block";
import type { WorkspaceView } from "@/features/workspaces/types";
import { switchLanguage } from "@/i18n/init";

/** bex-api refused `workspaceId`: its own setting, or `organization`'s. */
function reportWorkspaceLoginRequired(
  workspaceId: string,
  requirement: WorkspaceLoginRequirement,
  organization: LoginRefusalOrganization | null = null,
) {
  reportLoginRefusal({ workspaceId, organization, requirement });
}

const endBrowserSession = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/ory/logout", () => ({ endBrowserSession }));

const toastError = vi.hoisted(() => vi.fn());
vi.mock("sonner", () => ({ toast: { error: toastError } }));

function workspace(id: string, name: string): WorkspaceView {
  return {
    id,
    name,
    slug: name.toLowerCase(),
    plan: "pro",
    role: "developer",
    createdAt: null,
    requireTwoFactor: true,
    requireGoogleLogin: false,
    organization: null,
    primary: false,
    privacy: null,
  };
}

const ACME = workspace("tea-acme", "Acme");
const BETA = workspace("tea-beta", "Beta");

/** Answers the workspace list after the first render, as the network does. */
let setWorkspaceList: ((list: WorkspaceView[]) => void) | null = null;

/** WorkspaceProvider's contract with a selection the test controls. */
function Workspaces({
  initial,
  list,
  children,
}: {
  initial: string | null;
  list: WorkspaceView[];
  children: ReactNode;
}) {
  const [selected] = useState(initial);
  const [items, setItems] = useState(list);
  useEffect(() => {
    setWorkspaceList = setItems;
    return () => {
      setWorkspaceList = null;
    };
  }, []);
  return (
    <WorkspaceContext.Provider
      value={{
        workspaces: items,
        currentWorkspaceId: selected,
        currentWorkspace: items.find((w) => w.id === selected) ?? null,
        setCurrentWorkspaceId: vi.fn(),
        loading: false,
        error: undefined,
        refetch: vi.fn(),
      }}
    >
      {children}
    </WorkspaceContext.Provider>
  );
}

/** The root shell's shape: the gate around the routed content. */
async function renderApp({
  path = "/",
  initial = "tea-acme",
  list = [ACME, BETA],
}: { path?: string; initial?: string | null; list?: WorkspaceView[] } = {}) {
  const rootRoute = createRootRoute({
    component: () => (
      <Workspaces initial={initial} list={list}>
        <WorkspaceLoginGate>
          <Outlet />
        </WorkspaceLoginGate>
      </Workspaces>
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
      page("/services/srv-1", "Service detail page"),
      page("/settings", "Account settings page"),
      page("/new/workspace", "New workspace page"),
      page("/auth/login", "Sign-in page"),
    ]),
    history: createMemoryHistory({ initialEntries: [path] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  clearLoginBlocks();
  endBrowserSession.mockReset();
  endBrowserSession.mockResolvedValue(undefined);
  toastError.mockReset();
  // The dismissed 2FA setup reminder is kept in localStorage.
  vi.stubGlobal("localStorage", memoryStorage());
});

afterEach(() => {
  clearLoginBlocks();
  vi.unstubAllGlobals();
});

const DISMISSED_KEY = "bex-required-2fa-dismissed";
const TITLE = "Enable two-factor authentication to access this team";

describe("WorkspaceLoginGate — two-factor (w22/m402, w1/259)", () => {
  it("renders the routed content while nothing is blocked", async () => {
    await renderApp();

    expect(await screen.findByText("Services page")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("opens ONE of Render's dialogs in place of the routed content, naming the workspace", async () => {
    await renderApp();
    await screen.findByText("Services page");

    // Many queries fail for the same reason; the dialog opens once.
    act(() => {
      reportWorkspaceLoginRequired("tea-acme", "twoFactor");
      reportWorkspaceLoginRequired("tea-acme", "twoFactor");
      reportWorkspaceLoginRequired("tea-acme", "twoFactor");
    });

    const dialog = await screen.findByRole("dialog", { name: TITLE });
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(dialog).toHaveAccessibleDescription(
      "This team requires two-factor authentication. Until you enable this on your personal account, you won’t be able to access this team.",
    );
    expect(within(dialog).getByRole("listitem")).toHaveTextContent("Acme");
    // Render's one action, which takes the focus.
    expect(within(dialog).queryByRole("button")).not.toBeInTheDocument();
    const settings = within(dialog).getByRole("link", {
      name: "Go to settings",
    });
    expect(within(dialog).getAllByRole("link")).toHaveLength(1);
    expect(settings).toHaveAttribute("href", "/settings#account-security");
    await waitFor(() => expect(settings).toHaveFocus());
    // Unmounted, so nothing under it keeps querying a workspace that refuses.
    expect(screen.queryByText("Services page")).not.toBeInTheDocument();
  });

  it("walls nothing for a refusal from a workspace that is not selected", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() => reportWorkspaceLoginRequired("tea-beta", "twoFactor"));
    expect(screen.getByText("Services page")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it.each([
    [
      "Go to settings",
      async (user: ReturnType<typeof userEvent.setup>) =>
        user.click(screen.getByRole("link", { name: "Go to settings" })),
    ],
    [
      "Escape",
      async (user: ReturnType<typeof userEvent.setup>) =>
        user.keyboard("{Escape}"),
    ],
  ])(
    "goes to account security from %s, and counts the setup reminder as dismissed",
    async (_, leave) => {
      const user = userEvent.setup();
      const router = await renderApp({ path: "/services/srv-1" });
      await screen.findByText("Service detail page");
      act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
      await screen.findByRole("dialog");

      await leave(user);

      expect(
        await screen.findByText("Account settings page"),
      ).toBeInTheDocument();
      expect(router.state.location.hash).toBe("account-security");
      expect(localStorage.getItem(DISMISSED_KEY)).toBe("1");
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );
    },
  );

  it("leaves the account pages open so a blocked member can enroll, and re-probes on leaving them", async () => {
    const router = await renderApp();
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    await screen.findByRole("dialog");

    await act(() => router.navigate({ to: "/settings" }));
    expect(
      await screen.findByText("Account settings page"),
    ).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );

    // Creating another workspace is not a workspace query either.
    await act(() =>
      router.navigate({ to: "/new/workspace", search: { attempt: undefined } }),
    );
    expect(await screen.findByText("New workspace page")).toBeInTheDocument();

    // Back in the workspace the recorded block is dropped (the member may have
    // enrolled), so its own queries decide: no report, no dialog...
    await act(() => router.navigate({ to: "/" }));
    expect(await screen.findByText("Services page")).toBeInTheDocument();
    expect(workspaceLoginBlock("tea-acme")).toBeNull();

    // ...and one more refusal brings it back. Not a loop: each return needs a
    // fresh answer from the server. A dismissed reminder does not hide it.
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    expect(
      await screen.findByRole("dialog", { name: TITLE }),
    ).toBeInTheDocument();
  });

  // As on Render, the row is the workspace in use, even when its org is what
  // requires it (w7/m466).
  it("names the workspace when its org requires 2FA", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() =>
      reportWorkspaceLoginRequired("tea-acme", "twoFactor", {
        id: "org-1",
        name: "Acme Corp",
      }),
    );

    const dialog = await screen.findByRole("dialog", { name: TITLE });
    expect(within(dialog).getByRole("listitem")).toHaveTextContent("Acme");
    expect(within(dialog).queryByText("Acme Corp")).not.toBeInTheDocument();
  });

  it("holds the row's place until the workspace list names the workspace", async () => {
    await renderApp({ initial: "tea-acme", list: [] });
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));

    const pending = await screen.findByRole("dialog", { name: TITLE });
    const row = within(pending).getByRole("listitem");
    expect(row.querySelectorAll('[data-slot="skeleton"]')).toHaveLength(2);
    const rowClass = row.className;

    act(() => setWorkspaceList!([ACME, BETA]));

    await within(pending).findByText("Acme");
    expect(screen.getByRole("dialog")).toBe(pending);
    expect(within(pending).getByRole("listitem").className).toBe(rowClass);
  });

  describe("in every dashboard language", () => {
    afterEach(async () => {
      await act(() => switchLanguage("en"));
    });

    it.each([
      [
        "de",
        "Aktiviere die Zwei-Faktor-Authentifizierung, um auf dieses Team zuzugreifen",
        "Zu den Einstellungen",
      ],
      [
        "es",
        "Activa la autenticación de dos factores para acceder a este equipo",
        "Ir a la configuración",
      ],
      [
        "ja",
        "このチームにアクセスするには二要素認証を有効にしてください",
        "設定に移動",
      ],
      ["ko", "이 팀에 접근하려면 2단계 인증을 켜세요", "설정으로 이동"],
      [
        "pt",
        "Ative a autenticação em duas etapas para acessar esta equipe",
        "Ir para as configurações",
      ],
      [
        "ru",
        "Включите двухфакторную аутентификацию, чтобы получить доступ к этой команде",
        "Перейти в настройки",
      ],
      ["zh", "启用两步验证以访问此团队", "前往设置"],
    ] as const)("%s", async (language, title, settings) => {
      await act(() => switchLanguage(language));
      await renderApp();
      await screen.findByText("Services page");

      act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));

      const dialog = await screen.findByRole("dialog", { name: title });
      expect(
        within(dialog).getByRole("link", { name: settings }),
      ).toBeInTheDocument();
    });
  });
});

// w1/219: a sign-in the requirement does not allow (a workspace's Google
// login, w7/m465; an org's allowed login methods, w1/m792) opens Render's
// "Sign in with … to access this team" dialog, over an empty page.
describe("WorkspaceLoginGate — a sign-in the requirement does not allow (w1/219)", () => {
  const ORG = { id: "org-1", name: "Acme Corp" };

  function reportLoginMethods(loginMethods?: readonly string[]) {
    reportLoginRefusal({
      workspaceId: "tea-acme",
      organization: loginMethods ? ORG : null,
      requirement: "googleLogin",
      ...(loginMethods ? { loginMethods } : {}),
    });
  }

  it("opens Render's dialog in place of the routed content, naming the workspace", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() => {
      reportWorkspaceLoginRequired("tea-acme", "googleLogin");
      reportWorkspaceLoginRequired("tea-acme", "googleLogin");
    });

    const dialog = await screen.findByRole("dialog", {
      name: "Sign in with Google to access this team",
    });
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(dialog).toHaveAccessibleDescription(
      "This team requires Google. Until you sign in with the right method, you won’t be able to access this team.",
    );
    expect(within(dialog).getByRole("listitem")).toHaveTextContent("Acme");
    expect(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    ).toHaveAttribute("href", "/settings#account-security");
    expect(
      within(dialog).getByRole("button", {
        name: "Sign out and sign in again",
      }),
    ).toBeEnabled();
    // Render's two actions and nothing of bex's former page.
    expect(within(dialog).getAllByRole("button")).toHaveLength(1);
    expect(within(dialog).getAllByRole("link")).toHaveLength(1);
    expect(screen.queryByText("Services page")).not.toBeInTheDocument();
    expect(screen.queryByTestId("two-factor-required")).not.toBeInTheDocument();
  });

  it.each([
    [["pwd"], "your email and password"],
    [["google", "pwd"], "your email and password or Google"],
    [["pwd", "google"], "your email and password or Google"],
  ] as const)(
    "names an org's methods %j in Render's order and words",
    async (loginMethods, methods) => {
      await renderApp();
      await screen.findByText("Services page");

      act(() => reportLoginMethods(loginMethods));

      const dialog = await screen.findByRole("dialog", {
        name: `Sign in with ${methods} to access this team`,
      });
      expect(dialog).toHaveAccessibleDescription(
        `This team requires ${methods}. Until you sign in with the right method, you won’t be able to access this team.`,
      );
      // As on Render, the row is the refused workspace (its team), even when
      // its org is what requires it.
      expect(within(dialog).getByRole("listitem")).toHaveTextContent("Acme");
      expect(within(dialog).queryByText("Acme Corp")).not.toBeInTheDocument();
    },
  );

  // Each language names the methods in its own words and joins them with
  // its own "or".
  describe("in every dashboard language", () => {
    afterEach(async () => {
      await act(() => switchLanguage("en"));
    });

    it.each([
      [
        "de",
        "Melde dich mit deiner E-Mail und deinem Passwort oder Google an, um auf dieses Team zuzugreifen",
        "Abmelden und erneut anmelden",
      ],
      [
        "es",
        "Inicia sesión con tu correo electrónico y contraseña o Google para acceder a este equipo",
        "Cerrar sesión y volver a iniciarla",
      ],
      [
        "ja",
        "このチームにアクセスするにはメールアドレスとパスワードまたはGoogleでログインしてください",
        "ログアウトして再度ログイン",
      ],
      [
        "ko",
        "이 팀에 접근하려면 이메일과 비밀번호 또는 Google로 로그인하세요",
        "로그아웃 후 다시 로그인",
      ],
      [
        "pt",
        "Faça login com seu e-mail e senha ou Google para acessar esta equipe",
        "Sair e fazer login novamente",
      ],
      [
        "ru",
        "Войдите с помощью электронной почты и пароля или Google, чтобы получить доступ к этой команде",
        "Выйти и войти снова",
      ],
      ["zh", "使用邮箱和密码或Google登录以访问此团队", "退出登录并重新登录"],
    ] as const)("%s", async (language, title, signOut) => {
      await act(() => switchLanguage(language));
      await renderApp();
      await screen.findByText("Services page");

      act(() => reportLoginMethods(["google", "pwd"]));

      const dialog = await screen.findByRole("dialog", { name: title });
      expect(
        within(dialog).getByRole("button", { name: signOut }),
      ).toBeInTheDocument();
    });
  });

  it("draws the one method's mark, or a sign-in arrow for a choice", async () => {
    await renderApp();
    await screen.findByText("Services page");
    const icon = () =>
      screen
        .getByRole("dialog")
        .querySelector('[data-slot="requirement-icon"] > svg')!;

    act(() => reportLoginMethods());
    await screen.findByRole("dialog");
    expect(icon()).toHaveAttribute("data-sso-logo", "google");

    act(() => reportLoginMethods(["pwd"]));
    await waitFor(() => expect(icon()).toHaveClass("lucide-key-round"));

    act(() => reportLoginMethods(["google", "pwd"]));
    await waitFor(() => expect(icon()).toHaveClass("lucide-log-in"));
  });

  it("goes to account security from Go to settings, where nothing is walled, and drops the block on leaving", async () => {
    const user = userEvent.setup();
    const router = await renderApp({ path: "/services/srv-1" });
    await screen.findByText("Service detail page");
    act(() => reportLoginMethods(["pwd"]));
    const dialog = await screen.findByRole("dialog");

    await user.click(
      within(dialog).getByRole("link", { name: "Go to settings" }),
    );

    expect(
      await screen.findByText("Account settings page"),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/settings");
    expect(router.state.location.hash).toBe("account-security");
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );

    await act(() => router.navigate({ to: "/" }));
    expect(await screen.findByText("Services page")).toBeInTheDocument();
    expect(workspaceLoginBlock("tea-acme")).toBeNull();
  });

  // Render's modal focuses its first control; Enter must not sign out.
  it("focuses Go to settings first, not signing out", async () => {
    await renderApp();
    await screen.findByText("Services page");
    act(() => reportLoginMethods(["pwd"]));
    const dialog = await screen.findByRole("dialog");

    await waitFor(() =>
      expect(
        within(dialog).getByRole("link", { name: "Go to settings" }),
      ).toHaveFocus(),
    );
  });

  it("goes to account security when closed with Escape, as Render's does", async () => {
    const user = userEvent.setup();
    const router = await renderApp();
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "googleLogin"));
    await screen.findByRole("dialog");

    await user.keyboard("{Escape}");

    expect(
      await screen.findByText("Account settings page"),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/settings");
    expect(router.state.location.hash).toBe("account-security");
  });

  it("signs out at once and lands on the sign-in page", async () => {
    const user = userEvent.setup();
    const router = await renderApp();
    await screen.findByText("Services page");
    act(() => reportLoginMethods(["google", "pwd"]));
    const dialog = await screen.findByRole("dialog");

    await user.click(
      within(dialog).getByRole("button", {
        name: "Sign out and sign in again",
      }),
    );

    expect(endBrowserSession).toHaveBeenCalledTimes(1);
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/auth/login"),
    );
  });

  it("keeps the member here, with the button back, when the sign-out fails", async () => {
    endBrowserSession.mockRejectedValueOnce(new Error("kratos down"));
    vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    const router = await renderApp();
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "googleLogin"));
    const dialog = await screen.findByRole("dialog");
    const signOut = within(dialog).getByRole("button", {
      name: "Sign out and sign in again",
    });

    await user.click(signOut);

    await waitFor(() => expect(signOut).toBeEnabled());
    expect(toastError).toHaveBeenCalledWith(
      "We couldn't end your session. You may still be signed in — please try again.",
    );
    expect(router.state.location.pathname).toBe("/");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  // A member who fails both requirements is refused for the sign-in first;
  // once signed in the right way, the server names the second factor.
  it("shows the dialog of the requirement the server named last", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() => reportWorkspaceLoginRequired("tea-acme", "googleLogin"));
    expect(
      await screen.findByTestId("login-method-required"),
    ).toBeInTheDocument();

    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    expect(
      await screen.findByTestId("two-factor-required"),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });

  // The loading frame: the dialog's words and actions do not wait for the
  // workspace list, and its row holds the row's place, the avatar's circle at
  // the avatar's size, so nothing moves when the name arrives.
  it("holds the row's place until the workspace list names the workspace", async () => {
    await renderApp({ initial: "tea-acme", list: [] });
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "googleLogin"));

    const pending = await screen.findByRole("dialog");
    const pendingRow = within(pending).getByRole("listitem");
    expect(pendingRow).not.toHaveTextContent(/\S/);
    const placeholders = pendingRow.querySelectorAll('[data-slot="skeleton"]');
    expect(placeholders).toHaveLength(2);
    expect(placeholders[0]).toHaveClass("size-6", "rounded-full");
    expect(
      within(pending).getByRole("button", {
        name: "Sign out and sign in again",
      }),
    ).toBeEnabled();
    const pendingRowClass = pendingRow.className;

    act(() => setWorkspaceList!([ACME, BETA]));

    const name = await within(pending).findByText("Acme");
    // The same dialog, its row now named, in the same box.
    expect(screen.getByRole("dialog")).toBe(pending);
    expect(within(pending).getByRole("listitem").className).toBe(
      pendingRowClass,
    );
    expect(
      name.parentElement!.querySelector('[data-slot="monogram"]'),
    ).toHaveClass("size-6", "rounded-full");
  });
});
