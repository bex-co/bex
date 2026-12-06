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
import { codedGraphQLError } from "@/test/mocks/apollo";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import { WorkspaceLoginGate } from "@/features/workspaces/components/workspace-login-gate";
import { WorkspaceTwoFactorBlockedSkeleton } from "@/features/workspaces/components/workspace-two-factor-blocked-skeleton";
import { shape } from "@/test/card-shape";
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

const leaveMutate = vi.hoisted(() => vi.fn());
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [leaveMutate],
}));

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

const refetch = vi.fn();
const selections: string[] = [];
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
  const [selected, setSelected] = useState(initial);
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
        setCurrentWorkspaceId: (id) => {
          selections.push(id);
          setSelected(id);
        },
        loading: false,
        error: undefined,
        refetch,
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
  leaveMutate.mockReset();
  leaveMutate.mockResolvedValue({ data: { leaveWorkspace: true } });
  refetch.mockReset();
  selections.length = 0;
});

afterEach(() => {
  clearLoginBlocks();
});

describe("WorkspaceLoginGate — two-factor (w22/m402)", () => {
  it("renders the routed content while nothing is blocked", async () => {
    await renderApp();

    expect(await screen.findByText("Services page")).toBeInTheDocument();
    expect(
      screen.queryByTestId("workspace-two-factor-blocked"),
    ).not.toBeInTheDocument();
  });

  it("replaces the routed content with ONE blocked page, naming the workspace and why", async () => {
    await renderApp();
    await screen.findByText("Services page");

    // Many queries fail for the same reason; the page appears once.
    act(() => {
      reportWorkspaceLoginRequired("tea-acme", "twoFactor");
      reportWorkspaceLoginRequired("tea-acme", "twoFactor");
      reportWorkspaceLoginRequired("tea-acme", "twoFactor");
    });

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Acme requires two-factor authentication",
      }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(screen.getAllByTestId("workspace-two-factor-blocked")).toHaveLength(
      1,
    );
    expect(
      screen.getByText(
        /you can't access this workspace's resources or settings/,
      ),
    ).toBeInTheDocument();
    expect(screen.getByText(/API keys and SSH keys/)).toBeInTheDocument();
    // Unmounted, so nothing under it keeps querying a workspace that refuses.
    expect(screen.queryByText("Services page")).not.toBeInTheDocument();
    // A link to account security, where Kratos's settings flow enrolls.
    expect(
      screen.getByRole("link", { name: "Set up two-factor authentication" }),
    ).toHaveAttribute("href", "/settings#security");
  });

  it("walls nothing for a refusal from a workspace that is not selected, until it is", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() => reportWorkspaceLoginRequired("tea-beta", "twoFactor"));
    expect(screen.getByText("Services page")).toBeInTheDocument();
    expect(
      screen.queryByTestId("workspace-two-factor-blocked"),
    ).not.toBeInTheDocument();
  });

  it("leaves the account pages open so a blocked member can enroll, and re-probes on leaving them", async () => {
    const router = await renderApp();
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    await screen.findByTestId("workspace-two-factor-blocked");

    await act(() => router.navigate({ to: "/settings" }));
    expect(
      await screen.findByText("Account settings page"),
    ).toBeInTheDocument();
    expect(
      screen.queryByTestId("workspace-two-factor-blocked"),
    ).not.toBeInTheDocument();

    // Creating another workspace is not a workspace query either.
    await act(() =>
      router.navigate({ to: "/new/workspace", search: { attempt: undefined } }),
    );
    expect(await screen.findByText("New workspace page")).toBeInTheDocument();

    // Back in the workspace the recorded block is dropped (the member may have
    // enrolled), so its own queries decide: no report, no page...
    await act(() => router.navigate({ to: "/" }));
    expect(await screen.findByText("Services page")).toBeInTheDocument();
    expect(workspaceLoginBlock("tea-acme")).toBeNull();

    // ...and one more refusal brings the page back. Not a loop: each return
    // needs a fresh answer from the server.
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    expect(
      await screen.findByTestId("workspace-two-factor-blocked"),
    ).toBeInTheDocument();
  });

  it("'check again' hands the workspace back to its own queries", async () => {
    const user = userEvent.setup();
    await renderApp();
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    await screen.findByTestId("workspace-two-factor-blocked");

    await user.click(
      screen.getByRole("button", { name: "I've turned it on, check again" }),
    );

    expect(await screen.findByText("Services page")).toBeInTheDocument();
    expect(workspaceLoginBlock("tea-acme")).toBeNull();
  });

  describe("leaving the block", () => {
    it("switches to another workspace, off the resource page that belonged to the blocked one", async () => {
      const user = userEvent.setup();
      const router = await renderApp({ path: "/services/srv-1" });
      await screen.findByText("Service detail page");
      act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
      await screen.findByTestId("workspace-two-factor-blocked");

      await user.click(
        screen.getByRole("combobox", { name: "Switch to another workspace" }),
      );
      const options = await screen.findAllByRole("option");
      expect(options.map((option) => option.textContent)).toEqual(["Beta"]);
      await user.click(options[0]);

      expect(selections).toEqual(["tea-beta"]);
      expect(await screen.findByText("Services page")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe("/");
      expect(
        screen.queryByTestId("workspace-two-factor-blocked"),
      ).not.toBeInTheDocument();
    });

    it("says so when there is no other workspace to switch to", async () => {
      await renderApp({ list: [ACME] });
      await screen.findByText("Services page");
      act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
      await screen.findByTestId("workspace-two-factor-blocked");

      const picker = screen.getByRole("combobox", {
        name: "Switch to another workspace",
      });
      expect(picker).toBeDisabled();
      expect(picker).toHaveTextContent("No other workspaces");
    });

    it("leaves the workspace after a confirmation, and lands in one the member still has", async () => {
      const user = userEvent.setup();
      const router = await renderApp();
      await screen.findByText("Services page");
      act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
      await screen.findByTestId("workspace-two-factor-blocked");

      await user.click(screen.getByRole("button", { name: "Leave workspace" }));
      const dialog = await screen.findByRole("alertdialog");
      expect(dialog).toHaveTextContent("Leave this workspace?");
      expect(leaveMutate).not.toHaveBeenCalled();
      await user.click(
        within(dialog).getByRole("button", { name: "Leave workspace" }),
      );

      await waitFor(() =>
        expect(leaveMutate).toHaveBeenCalledWith({
          variables: { workspaceId: "tea-acme" },
        }),
      );
      await waitFor(() => expect(selections).toEqual(["tea-beta"]));
      expect(refetch).toHaveBeenCalled();
      expect(await screen.findByText("Services page")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe("/");
    });

    it("keeps the member here and says why when the server refuses the leave", async () => {
      leaveMutate.mockRejectedValue(
        codedGraphQLError(
          "CONFLICT",
          {},
          "you are the last admin of this workspace",
        ),
      );
      const user = userEvent.setup();
      await renderApp();
      await screen.findByText("Services page");
      act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
      await screen.findByTestId("workspace-two-factor-blocked");

      await user.click(screen.getByRole("button", { name: "Leave workspace" }));
      await user.click(
        within(await screen.findByRole("alertdialog")).getByRole("button", {
          name: "Leave workspace",
        }),
      );

      const alert = await screen.findByRole("alert");
      expect(alert).toHaveTextContent("Could not leave the workspace");
      expect(alert).toHaveTextContent("last admin");
      expect(selections).toEqual([]);
      expect(
        screen.getByTestId("workspace-two-factor-blocked"),
      ).toBeInTheDocument();
    });
  });

  it("holds the page's skeleton until the workspace list names the workspace", async () => {
    await renderApp({ initial: "tea-acme", list: [] });
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));

    expect(
      await screen.findByTestId("workspace-two-factor-blocked-skeleton"),
    ).toBeInTheDocument();
    // No name, no action before its data exists.
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });
});

// Shape parity: the preview has the page's own frame,
// card, heading row, explanation and action regions, at the same responsive
// classes, so the swap shifts nothing at desktop or narrow-mobile widths.
describe("WorkspaceTwoFactorBlockedSkeleton matches the blocked page (w22/m402)", () => {
  async function renderReadyPage() {
    await renderApp();
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    return screen.findByTestId("workspace-two-factor-blocked");
  }

  it("has the same frame, card, heading row and explanation", async () => {
    const ready = await renderReadyPage();
    const { getByTestId } = render(<WorkspaceTwoFactorBlockedSkeleton />);
    const pending = getByTestId("workspace-two-factor-blocked-skeleton");

    // The outer bounds, padding and max-width.
    expect(pending.className).toBe(ready.className);
    expect(pending.firstElementChild!.className).toBe(
      ready.firstElementChild!.className,
    );
    const pendingCard = pending.querySelector('[data-slot="card"]')!;
    const readyCard = ready.querySelector('[data-slot="card"]')!;
    expect(pendingCard.className).toBe(readyCard.className);
    // The explanation is static copy: the same element and text.
    expect(
      shape(pendingCard.querySelector('[data-slot="card-description"]')!),
    ).toBe(shape(readyCard.querySelector('[data-slot="card-description"]')!));
    // The heading row keeps its icon and the heading's element and classes;
    // only the workspace's name is a placeholder.
    const pendingTitle = pendingCard.querySelector('[data-slot="card-title"]')!;
    const readyTitle = readyCard.querySelector('[data-slot="card-title"]')!;
    expect(pendingTitle.tagName).toBe("H1");
    expect(pendingTitle.className).toBe(readyTitle.className);
    expect(pendingTitle.querySelector("svg")!.getAttribute("class")).toBe(
      readyTitle.querySelector("svg")!.getAttribute("class"),
    );
  });

  it("has the same three action regions in the same order and spacing", async () => {
    const ready = await renderReadyPage();
    const { getByTestId } = render(<WorkspaceTwoFactorBlockedSkeleton />);
    const pending = getByTestId("workspace-two-factor-blocked-skeleton");

    const regions = (root: Element, attribute: string) =>
      [...root.querySelectorAll(`[${attribute}]`)].map((region) => ({
        name: region.getAttribute(attribute),
        className: region.className,
      }));
    expect(regions(pending, "data-skeleton-region")).toEqual(
      regions(ready, "data-region"),
    );
    expect(regions(ready, "data-region").map((r) => r.name)).toEqual([
      "enroll",
      "switch",
      "leave",
    ]);
    // The picker keeps its responsive width (full on narrow, 18rem from sm).
    const pendingPicker = pending.querySelector(
      '[data-skeleton-region="switch"] [data-slot="skeleton"]',
    )!;
    const readyPicker = ready.querySelector('[data-slot="select-trigger"]')!;
    for (const width of ["w-full", "sm:w-72"]) {
      expect(pendingPicker).toHaveClass(width);
      expect(readyPicker).toHaveClass(width);
    }
    // h-9 is the default select trigger's height (data-size="default").
    expect(pendingPicker).toHaveClass("h-9");
    expect(readyPicker).toHaveAttribute("data-size", "default");
    // The enroll and re-check buttons are one h-9 row that wraps like the page's.
    const pendingRow = pending.querySelector(
      '[data-skeleton-region="enroll"] > div',
    )!;
    const readyRow = ready.querySelector('[data-region="enroll"] > div')!;
    expect(pendingRow.className).toBe(readyRow.className);
    expect(pendingRow.children).toHaveLength(readyRow.children.length);
    for (const box of pendingRow.children) expect(box).toHaveClass("h-9");
    // The static hint is the same text in the same classes.
    expect(
      shape(pending.querySelector('[data-skeleton-region="enroll"] > p')!),
    ).toBe(shape(ready.querySelector('[data-region="enroll"] > p')!));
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
    expect(
      screen.queryByTestId("workspace-two-factor-blocked"),
    ).not.toBeInTheDocument();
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
        .querySelector('[data-slot="login-method-icon"] > svg')!;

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
  it("shows the wall of the requirement the server named last", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() => reportWorkspaceLoginRequired("tea-acme", "googleLogin"));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();

    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor"));
    expect(
      await screen.findByTestId("workspace-two-factor-blocked"),
    ).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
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

// w7/m466: when the workspace's org is what requires 2FA, the refusal names
// the org and the blocked page says so, keeping the workspace's own exits.
describe("WorkspaceLoginGate — an organization's requirement (w7/m466)", () => {
  const ORG = { id: "org-1", name: "Acme Corp" };

  it("names the org on the 2FA page, not the workspace", async () => {
    await renderApp();
    await screen.findByText("Services page");

    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor", ORG));

    const page = await screen.findByTestId("workspace-two-factor-blocked");
    expect(
      within(page).getByRole("heading", {
        level: 1,
        name: "Acme Corp requires two-factor authentication in all of its workspaces",
      }),
    ).toBeInTheDocument();
    expect(
      within(page).getByText(
        /every member to use two-factor authentication \(2FA\) in the organization and all of its workspaces/,
      ),
    ).toBeInTheDocument();
    expect(
      within(page).queryByText(/An admin of this workspace/),
    ).not.toBeInTheDocument();
    // The workspace's own exits stay: the org's setting holds this one too.
    expect(
      within(page).getByRole("button", { name: "Leave workspace" }),
    ).toBeInTheDocument();
  });

  it("previews the org's explanation while the workspace list loads", async () => {
    await renderApp({ initial: "tea-acme", list: [] });
    await screen.findByText("Services page");
    act(() => reportWorkspaceLoginRequired("tea-acme", "twoFactor", ORG));

    const pending = await screen.findByTestId(
      "workspace-two-factor-blocked-skeleton",
    );
    expect(
      pending.querySelector('[data-slot="card-description"]'),
    ).toHaveTextContent(
      "An Owner of this organization requires every member to use two-factor authentication",
    );
  });
});
