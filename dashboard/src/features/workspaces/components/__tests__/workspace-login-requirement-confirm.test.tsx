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
import { mockCapabilities } from "@/test/mocks/capabilities";
import { shape } from "@/test/card-shape";
import { stubGravatar } from "@/test/gravatar";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { LoginRequirementImpactList } from "@/features/workspaces/components/login-requirement-impact-list";
import { WorkspaceLoginRequirementCard } from "@/features/workspaces/components/workspace-login-requirement-card";
import type { LoginRequirementImpactState } from "@/features/workspaces/hooks/use-login-requirement-impact";
import type { WorkspaceView } from "@/features/workspaces/types";
import {
  SessionHasGoogleLoginDocument,
  UserOtpEnabledDocument,
  WorkspaceLoginRequirementImpactDocument,
} from "@/graphql/definitions";

// The confirmation before an admin turns a workspace login requirement on
// (w7/m471, docs/ADR012-auth.md 9c): who it would block, from bex-api's
// workspaceLoginRequirementImpact, as Render's SSO enforcement lists them,
// in Render's own words around the list (w1/m755).

const mutate = vi.hoisted(() => vi.fn());
type QueryResult = { data?: unknown; error?: Error };
const impactQuery = vi.hoisted(() =>
  vi.fn<(document: unknown, options: Record<string, unknown>) => QueryResult>(),
);
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate, { loading: false }],
  useQuery: impactQuery,
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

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

/** One unenrolled member with a key of each kind and an uploaded avatar, a
 *  member with no avatar who keeps access, and a key nobody made. */
const LISTED = {
  workspaceLoginRequirementImpact: {
    __typename: "LoginRequirementImpact",
    members: [
      {
        __typename: "LoginRequirementImpactMember",
        userId: "own-1",
        email: "two@acme.test",
        name: "Two",
        avatarDownload: {
          __typename: "PresignedDownload",
          url: "https://api.bex.test/v1/avatars/k1",
        },
        losesAccess: true,
        apiKeys: [
          {
            __typename: "LoginRequirementImpactApiKey",
            id: "key-1",
            name: "deploy bot",
          },
        ],
        sshKeys: [
          {
            __typename: "LoginRequirementImpactSshKey",
            id: "ssk-1",
            name: "laptop",
            fingerprint: "SHA256:abc",
          },
        ],
      },
      {
        __typename: "LoginRequirementImpactMember",
        userId: "own-2",
        email: "dev@acme.test",
        name: "",
        avatarDownload: null,
        losesAccess: false,
        apiKeys: [
          {
            __typename: "LoginRequirementImpactApiKey",
            id: "key-2",
            name: "ci",
          },
        ],
        sshKeys: [],
      },
    ],
    unattributedApiKeys: [
      {
        __typename: "LoginRequirementImpactApiKey",
        id: "key-3",
        name: "legacy",
      },
    ],
  },
};

const NOBODY = {
  workspaceLoginRequirementImpact: {
    __typename: "LoginRequirementImpact",
    members: [],
    unattributedApiKeys: [],
  },
};

let answer: QueryResult = {};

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

function card(requirement: "twoFactor" | "googleLogin", workspace = WORKSPACE) {
  return (
    <WorkspaceLoginRequirementCard
      requirement={requirement}
      workspace={workspace}
      onChangePlan={vi.fn()}
    />
  );
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(
    mockCapabilities({ role: "ADMIN", canManage: true }),
  );
  mutate.mockReset();
  mutate.mockResolvedValue({ data: {} });
  answer = {};
  impactQuery.mockReset();
  // The admin's own read (w1/m755) has no answer, so the switch opens the
  // confirmation; the card tests pin what it does with one.
  impactQuery.mockImplementation((document, options) =>
    options.skip || document !== WorkspaceLoginRequirementImpactDocument
      ? {}
      : answer,
  );
});

const TITLE = {
  twoFactor: "Confirm two-factor authentication requirement across team",
  googleLogin: "Confirm single sign-on with Google requirement across team",
};

/** The description's form a reader sees: the other is held invisible. */
function shownDescription(dialog: HTMLElement): string {
  const description = document.getElementById(
    dialog.getAttribute("aria-describedby") ?? "",
  )!;
  const forms = description.querySelectorAll(":scope > span > span");
  expect(forms).toHaveLength(2);
  const shown = [...forms].filter((form) => !form.hasAttribute("aria-hidden"));
  expect(shown).toHaveLength(1);
  expect(shown[0]).not.toHaveClass("invisible");
  return shown[0].textContent ?? "";
}

describe("WorkspaceLoginRequirementCard — the enable confirmation (w7/m471)", () => {
  it("lists each member it would block, with their keys, before anything is written", async () => {
    answer = { data: LISTED };
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));

    // Closed, it reads nothing.
    expect(impactQuery).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({ skip: true }),
    );
    await user.click(screen.getByRole("switch"));

    const dialog = await screen.findByRole("alertdialog", {
      name: TITLE.twoFactor,
    });
    expect(impactQuery).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: { workspaceId: "tea-acme", requirement: "TWO_FACTOR" },
        skip: false,
        fetchPolicy: "network-only",
      }),
    );
    expect(mutate).not.toHaveBeenCalled();
    const list = within(dialog).getByRole("region", {
      name: "Who would lose access",
    });
    expect(list).toHaveTextContent(
      "Each listed member will lose access until they turn on two-factor authentication.",
    );
    const [two, dev] = within(list).getAllByRole("listitem").slice(0, 2);
    // Each member reads by their email, as on Render, not their name.
    expect(two).toHaveTextContent("two@acme.test");
    expect(two).not.toHaveTextContent("Two");
    expect(two).toHaveTextContent("Loses access");
    expect(two).toHaveTextContent("API key deploy bot");
    expect(two).toHaveTextContent("SSH key laptop SHA256:abc");
    expect(dev).toHaveTextContent("dev@acme.test");
    expect(dev).toHaveTextContent("Keeps access");
    expect(dev).toHaveTextContent("API key ci");
    expect(list).toHaveTextContent(
      "API keys with no recorded creator, or whose creator is no longer a member, will stop working:",
    );
    expect(list).toHaveTextContent("API key legacy");
    // 2FA has no sign-in to explain.
    expect(dialog).not.toHaveTextContent(/asked to sign in with Google/);

    await user.click(
      within(dialog).getByRole("button", { name: "Confirm and enforce" }),
    );
    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-acme", enabled: true },
    });
  });

  it("says nobody would be blocked when every member meets it", async () => {
    answer = { data: NOBODY };
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));
    await user.click(screen.getByRole("switch"));

    const list = await screen.findByRole("region", {
      name: "Who would lose access",
    });
    expect(list).toHaveTextContent(
      "Nobody would lose access: every member meets this requirement, and no API key or SSH key would stop working.",
    );
    expect(within(list).queryAllByRole("listitem")).toHaveLength(0);
  });

  it("keeps confirm open while it checks", async () => {
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));
    await user.click(screen.getByRole("switch"));

    const list = await screen.findByRole("region", {
      name: "Who would lose access",
    });
    expect(list).toHaveAttribute("aria-busy", "true");
    expect(list).toHaveTextContent("Checking who would lose access…");
    expect(
      screen.getByRole("button", { name: "Confirm and enforce" }),
    ).toBeEnabled();
  });

  // A check that cannot answer is never shown as nobody.
  it("says it could not check, and still lets the admin confirm", async () => {
    answer = { error: new Error("authorization service unavailable") };
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));
    await user.click(screen.getByRole("switch"));

    const list = await screen.findByRole("region", {
      name: "Who would lose access",
    });
    expect(within(list).getByRole("status")).toHaveTextContent(
      "Couldn't check who would lose access. You can still turn it on.",
    );
    expect(list).not.toHaveTextContent(/Nobody would lose access/);
    await user.click(
      screen.getByRole("button", { name: "Confirm and enforce" }),
    );
    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-acme", enabled: true },
    });
  });

  it("writes nothing and leaves the switch off when cancelled", async () => {
    answer = { data: LISTED };
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));
    await user.click(screen.getByRole("switch"));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(mutate).not.toHaveBeenCalled();
    expect(screen.getByRole("switch")).not.toBeChecked();
  });

  it("asks for Google login with its own words and the sign-in line", async () => {
    answer = {
      data: {
        workspaceLoginRequirementImpact: {
          ...NOBODY.workspaceLoginRequirementImpact,
        },
      },
    };
    const user = userEvent.setup();
    await renderCard(card("googleLogin"));
    await user.click(screen.getByRole("switch"));

    const dialog = await screen.findByRole("alertdialog", {
      name: TITLE.googleLogin,
    });
    expect(impactQuery).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({
        variables: { workspaceId: "tea-acme", requirement: "GOOGLE_LOGIN" },
      }),
    );
    expect(dialog).toHaveTextContent(
      "Members who meet it but are signed in another way right now will be asked to sign in with Google.",
    );
  });

  // Render's description: members without it will **lose access**, or, once
  // the list answers with nobody losing access, they will need it going
  // forward. Until then, and when it could not answer, "lose access".
  const LOSE = {
    twoFactor:
      "Members who do not have two-factor authentication enabled will lose access to the workspace and its resources.",
    googleLogin:
      "Members who have not signed in with Google will lose access to the workspace and its resources.",
  };
  const FORWARD = {
    twoFactor:
      "Members will need to enable two-factor authentication to access this team and its resources going forward.",
    googleLogin:
      "Members will need to sign in with Google to access this team and its resources going forward.",
  };
  it.each([
    ["twoFactor", "checking", {}, LOSE.twoFactor],
    ["twoFactor", "listed", { data: LISTED }, LOSE.twoFactor],
    [
      "twoFactor",
      "failed",
      { error: new Error("unavailable") },
      LOSE.twoFactor,
    ],
    ["twoFactor", "nobody", { data: NOBODY }, FORWARD.twoFactor],
    ["googleLogin", "checking", {}, LOSE.googleLogin],
    ["googleLogin", "nobody", { data: NOBODY }, FORWARD.googleLogin],
  ] as const)(
    "describes %s in Render's words while the list is %s",
    async (requirement, _state, result, description) => {
      answer = result;
      const user = userEvent.setup();
      await renderCard(card(requirement));
      await user.click(screen.getByRole("switch"));
      const dialog = await screen.findByRole("alertdialog", {
        name: TITLE[requirement],
      });

      expect(shownDescription(dialog)).toBe(description);
      if (description === LOSE[requirement]) {
        expect(
          within(dialog).getByText("lose access", { selector: "strong" }),
        ).toBeInTheDocument();
      }
    },
  );

  // Render's count heading over the members who lose access, and for 2FA its
  // reminder line under it, both above bex's list.
  it("heads the list with how many lose access, and for 2FA the reminder", async () => {
    answer = { data: LISTED };
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));
    await user.click(screen.getByRole("switch"));
    const list = await screen.findByRole("region", {
      name: "Who would lose access",
    });

    const heading = within(list).getByText(
      "1 member will be losing access to this workspace",
    );
    const reminder = within(list).getByText(
      "A reminder to enable 2FA will be sent to this member.",
    );
    expect(heading).toHaveClass("font-semibold");
    expect(
      heading.compareDocumentPosition(reminder) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      reminder.compareDocumentPosition(
        within(list).getByText("two@acme.test"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("counts every member who loses access, and Google has no reminder", async () => {
    const [first, second] = LISTED.workspaceLoginRequirementImpact.members;
    answer = {
      data: {
        workspaceLoginRequirementImpact: {
          ...LISTED.workspaceLoginRequirementImpact,
          members: [first, { ...second, losesAccess: true }],
        },
      },
    };
    const user = userEvent.setup();
    await renderCard(card("googleLogin"));
    await user.click(screen.getByRole("switch"));
    const list = await screen.findByRole("region", {
      name: "Who would lose access",
    });

    expect(list).toHaveTextContent(
      "2 members will be losing access to this workspace",
    );
    expect(list).not.toHaveTextContent(/enable 2FA/);
  });

  it("has no count heading when nobody loses access", async () => {
    const [, keepsAccess] = LISTED.workspaceLoginRequirementImpact.members;
    answer = {
      data: {
        workspaceLoginRequirementImpact: {
          members: [keepsAccess],
          unattributedApiKeys: [],
        },
      },
    };
    const user = userEvent.setup();
    await renderCard(card("twoFactor"));
    await user.click(screen.getByRole("switch"));
    const list = await screen.findByRole("region", {
      name: "Who would lose access",
    });

    expect(within(list).getByText("dev@acme.test")).toBeInTheDocument();
    expect(list).not.toHaveTextContent(/will be losing access/);
    expect(list).not.toHaveTextContent(/enable 2FA will be sent/);
  });

  it.each(["twoFactor", "googleLogin"] as const)(
    "turns %s off at once, without asking",
    async (requirement) => {
      const user = userEvent.setup();
      await renderCard(
        card(requirement, {
          ...WORKSPACE,
          requireTwoFactor: true,
          requireGoogleLogin: true,
        }),
      );
      await user.click(screen.getByRole("switch"));

      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(mutate).toHaveBeenCalledWith({
        variables: { workspaceId: "tea-acme", enabled: false },
      });
      // The impact read never runs; the enforced notice's own read may.
      expect(impactQuery).not.toHaveBeenCalledWith(
        WorkspaceLoginRequirementImpactDocument,
        expect.objectContaining({ skip: false }),
      );
    },
  );

  // w1/m755: the admin's own state is read as Render reads it, network-only,
  // and only where the switch can turn the requirement on.
  it.each([
    ["twoFactor", UserOtpEnabledDocument, SessionHasGoogleLoginDocument],
    ["googleLogin", SessionHasGoogleLoginDocument, UserOtpEnabledDocument],
  ] as const)(
    "asks %s's own read only where the switch can turn it on",
    async (requirement, own, other) => {
      const asked = (document: unknown) =>
        impactQuery.mock.calls.some(
          ([doc, options]) =>
            doc === document &&
            options.skip === false &&
            options.fetchPolicy === "network-only",
        );
      const { unmount } = await renderCard(card(requirement));
      expect(asked(own)).toBe(true);
      expect(asked(other)).toBe(false);
      unmount();

      for (const workspace of [
        { ...WORKSPACE, plan: "hobby" },
        { ...WORKSPACE, requireTwoFactor: true, requireGoogleLogin: true },
        {
          ...WORKSPACE,
          organization: {
            id: "org-1",
            name: "Acme Org",
            primaryWorkspaceId: "tea-acme",
            requireTwoFactor: true,
            requireGoogleLogin: true,
          },
        },
      ]) {
        impactQuery.mockClear();
        const { unmount: done } = await renderCard(
          card(requirement, workspace),
        );
        expect(asked(own)).toBe(false);
        done();
      }
      impactQuery.mockClear();
      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ role: "DEVELOPER", canManage: false }),
      );
      await renderCard(card(requirement));
      expect(asked(own)).toBe(false);
    },
  );

  it("never asks on a card below Pro or locked by the org", async () => {
    const user = userEvent.setup();
    await renderCard(card("twoFactor", { ...WORKSPACE, plan: "hobby" }));
    await user.click(screen.getByRole("switch"));
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});

// Render's row (w1/217): each member is the avatar, then the email; bex
// keeps its badge beside them and the member's keys under the email.
describe("LoginRequirementImpactList — each member's avatar (w1/217)", () => {
  const gravatar = stubGravatar();
  const listed: LoginRequirementImpactState = {
    status: "ready",
    members: LISTED.workspaceLoginRequirementImpact.members,
    unattributedApiKeys:
      LISTED.workspaceLoginRequirementImpact.unattributedApiKeys,
  };

  function rows() {
    render(
      <LoginRequirementImpactList requirement="twoFactor" state={listed} />,
    );
    return screen.getAllByRole("listitem").slice(0, 2);
  }

  const follows = (a: Node, b: Node) =>
    a.compareDocumentPosition(b) === Node.DOCUMENT_POSITION_FOLLOWING;

  it("draws a member's upload before their email, then the badge and keys", () => {
    const [two] = rows();
    const img = within(two).getByRole("img", {
      name: "User-uploaded Avatar for two@acme.test",
    });
    expect(img).toHaveAttribute("src", "https://api.bex.test/v1/avatars/k1");
    const email = within(two).getByText("two@acme.test");
    expect(follows(img, email)).toBe(true);
    expect(follows(email, within(two).getByText("Loses access"))).toBe(true);
    // The keys line up under the email, past the avatar.
    expect(within(two).getByText("API key deploy bot")).toHaveClass("pl-7");
  });

  it("draws the monogram before the email of a member with no avatar", async () => {
    const [, dev] = rows();
    // Only the member with no upload is looked up on Gravatar; it has none.
    await waitFor(() => expect(gravatar.probes).toHaveLength(1));
    const letter = dev.querySelector('[data-slot="monogram"]')!;
    expect(letter).toHaveTextContent("D");
    expect(within(dev).queryByRole("img")).toBeNull();
    expect(follows(letter, within(dev).getByText("dev@acme.test"))).toBe(true);
  });
});

// Shape parity: the dialog keeps its geometry while
// the answer arrives. Every state draws inside the same fixed-height region,
// and nothing outside it changes.
describe("LoginRequirementImpactList — geometry (w7/m471)", () => {
  const STATES: Record<string, LoginRequirementImpactState> = {
    loading: { status: "loading" },
    error: { status: "error" },
    nobody: { status: "ready", members: [], unattributedApiKeys: [] },
    listed: {
      status: "ready",
      members: LISTED.workspaceLoginRequirementImpact.members,
      unattributedApiKeys:
        LISTED.workspaceLoginRequirementImpact.unattributedApiKeys,
    },
  };

  it.each(["twoFactor", "googleLogin"] as const)(
    "draws %s's loading, failed, empty and listed states in one fixed box",
    (requirement) => {
      const frames = Object.entries(STATES).map(([name, state]) => {
        const { container, unmount } = render(
          <LoginRequirementImpactList
            requirement={requirement}
            state={state}
          />,
        );
        const root = container.firstElementChild!;
        const region = root.querySelector("[data-login-requirement-impact]")!;
        // Everything but the region's own contents: the box and the lines
        // around it.
        const frame = {
          name,
          root: root.className,
          region: region.className,
          siblings: [...root.children].map((child) =>
            child === region ? "region" : shape(child),
          ),
        };
        unmount();
        return frame;
      });
      for (const frame of frames) {
        // The dialog is a grid: without min-w-0 an unbroken fingerprint
        // widened it on dev-7 (w7/m471 t006) instead of truncating.
        expect(frame.root).toContain("min-w-0");
        expect(frame.region).toContain("h-48");
        expect(frame.region).toContain("overflow-y-auto");
        expect({ ...frame, name: "" }).toEqual({ ...frames[0], name: "" });
      }
    },
  );

  it("lists the skeleton's rows where the listed state draws its members", () => {
    const { container } = render(
      <LoginRequirementImpactList
        requirement="twoFactor"
        state={{ status: "loading" }}
      />,
    );
    const rows = container.querySelectorAll("li");
    expect(rows.length).toBeGreaterThan(0);
    for (const row of rows) {
      expect(row.className).toContain("px-3 py-2");
    }
  });
});
