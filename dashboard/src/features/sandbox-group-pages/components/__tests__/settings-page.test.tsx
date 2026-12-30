import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { apolloCacheConfig } from "@/common/apollo/cache";
import {
  DeleteSandboxGroupDocument,
  SandboxGroupDeletionSummaryDocument,
  SandboxGroupDocument,
  SandboxGroupsDocument,
  SetDefaultSandboxGroupDocument,
  UpdateSandboxGroupNameDocument,
} from "@/graphql/definitions";
import {
  useSandboxGroup,
  useSandboxGroups,
} from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { SandboxGroupDetailProvider } from "@/features/sandbox-group-pages/lib/group-detail";

const toasts = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("sonner", () => ({ toast: toasts }));

const router = vi.hoisted(() => ({
  invalidate: vi.fn(() => Promise.resolve()),
  navigate: vi.fn(),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouter: () => router,
  useNavigate: () => router.navigate,
}));

// Every capability answers `denied` and `reason`, except those `held` names,
// each refused with its own reason, as a Developer is refused canManage alone.
const gate = vi.hoisted(() => ({
  denied: false,
  reason: undefined as string | undefined,
  held: {} as Record<string, string>,
}));
vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: (key: string) =>
    key in gate.held ? { denied: true, reason: gate.held[key] } : gate,
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-a" }),
}));

import { SandboxGroupSettingsPage } from "@/features/sandbox-group-pages/components/settings-page";

const GROUP = {
  __typename: "SandboxGroup" as const,
  id: "sbg-dc44tha9086ovmjtv6c0",
  name: "agents",
  region: "oregon",
  dataCenter: {
    __typename: "DataCenter" as const,
    id: "fsn1",
    name: "Falkenstein, Germany",
  },
  isDefault: false,
  environmentId: null as string | null,
  concurrencyLimit: 20,
  ownerId: "tea-a",
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
  credentialCount: 0,
};
const OTHER = { ...GROUP, id: "sbg-dc44tha9086ovmjtv6d0", name: "nightly" };

function nameTaken(name: string) {
  return {
    errors: [
      {
        message: `conflict: a sandbox group named "${name}" already exists in this workspace`,
        extensions: { code: "SANDBOX_GROUP_NAME_TAKEN", field: "name" },
      },
    ],
  };
}

function renameMock(name: string, result: MockLink.MockedResponse["result"]) {
  return {
    request: {
      query: UpdateSandboxGroupNameDocument,
      variables: { id: GROUP.id, ownerId: "tea-a", name },
    },
    result,
  };
}

/** The group's layout as the route draws it: the page head and the Settings
 *  page read the group through useSandboxGroup, as the sidebar does, and the
 *  Sandbox Groups list and an environment's resources read useSandboxGroups. */
function Layout() {
  const { group } = useSandboxGroup(GROUP.id);
  const { groups } = useSandboxGroups();
  if (!group) return null;
  return (
    <>
      <h1>{group.name}</h1>
      <ul aria-label="groups">
        {groups.map((g) => (
          <li key={g.id}>{g.name}</li>
        ))}
      </ul>
      <SandboxGroupDetailProvider value={{ group, refetch: vi.fn() }}>
        <SandboxGroupSettingsPage />
      </SandboxGroupDetailProvider>
    </>
  );
}

/** Renders the page over a real cache; `sent` records each operation's name. */
function setup(
  mocks: MockLink.MockedResponse[],
  listAfter = [GROUP, OTHER],
  group = GROUP,
) {
  const sent: string[] = [];
  const record = new ApolloLink((operation, forward) => {
    sent.push(operation.operationName ?? "");
    return forward(operation);
  });
  const link = new MockLink([
    {
      request: {
        query: SandboxGroupDocument,
        variables: { id: GROUP.id },
      },
      result: { data: { sandboxGroup: group } },
    },
    {
      request: {
        query: SandboxGroupsDocument,
        variables: { ownerId: "tea-a" },
      },
      result: { data: { sandboxGroups: [group, OTHER] } },
    },
    // The rename's refetch of the list.
    {
      request: {
        query: SandboxGroupsDocument,
        variables: { ownerId: "tea-a" },
      },
      result: { data: { sandboxGroups: listAfter } },
      maxUsageCount: Number.POSITIVE_INFINITY,
    },
    ...mocks,
  ]);
  const client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link: ApolloLink.from([record, link]),
  });
  render(
    <ApolloProvider client={client}>
      <Layout />
    </ApolloProvider>,
  );
  return { sent };
}

async function startEditing(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("button", { name: "Edit name" }));
  return screen.getByRole("textbox", { name: "Name" });
}

describe("SandboxGroupSettingsPage: the name row (w1/m760)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    gate.denied = false;
    gate.reason = undefined;
    gate.held = {};
  });

  it("shows the name as Render's row, with its help", async () => {
    setup([]);
    const input = await screen.findByRole("textbox", { name: "Name" });
    expect(input).toHaveValue("agents");
    expect(input).toBeDisabled();
    expect(
      screen.getByText("A unique name for your sandbox group."),
    ).toBeInTheDocument();
  });

  // w6/m865: Render's Settings holds General and Delete only; the rules
  // have their own Credentials page. The page asks for no credentials.
  it("carries no brokered credentials, as Render's Settings does not", async () => {
    const { sent } = setup([]);
    await screen.findByRole("textbox", { name: "Name" });
    expect(sent).not.toContain("SandboxGroupCredentials");
    expect(screen.queryByText("Rules")).toBeNull();
    expect(screen.queryByText("Add rule")).toBeNull();
  });

  it("saves the trimmed name, and the page head and lists read it", async () => {
    const user = userEvent.setup();
    const { sent } = setup(
      [
        renameMock("renamed", {
          data: {
            updateSandboxGroup: {
              __typename: "SandboxGroup",
              id: GROUP.id,
              name: "renamed",
            },
          },
        }),
      ],
      [{ ...GROUP, name: "renamed" }, OTHER],
    );
    const input = await startEditing(user);
    await user.clear(input);
    await user.type(input, "  renamed  ");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    // The field closes last: the answer is in the cache, and so in the head and
    // the lists, before the save is through.
    await waitFor(() =>
      expect(screen.getByRole("textbox", { name: "Name" })).toHaveValue(
        "renamed",
      ),
    );
    expect(
      screen.getByRole("heading", { level: 1, name: "renamed" }),
    ).toBeInTheDocument();
    expect(sent).toContain("UpdateSandboxGroupName");
    expect(
      within(screen.getByRole("list", { name: "groups" })).getByText("renamed"),
    ).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Name" })).toBeDisabled();
    expect(toasts.success).toHaveBeenCalledWith("Saved the name");
    // The route loader re-runs, for the document title.
    expect(router.invalidate).toHaveBeenCalled();
  });

  it("refuses an empty name with Required, without a request", async () => {
    const user = userEvent.setup();
    const { sent } = setup([]);
    const input = await startEditing(user);
    await user.clear(input);
    await user.type(input, "   {Enter}");

    expect(screen.getByRole("alert")).toHaveTextContent("Required");
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(sent).not.toContain("UpdateSandboxGroupName");
  });

  it("refuses an over-long name with create's message, without a request", async () => {
    const user = userEvent.setup();
    const { sent } = setup([]);
    const input = await startEditing(user);
    await user.clear(input);
    await user.click(input);
    await user.paste("a".repeat(101));

    expect(screen.getByRole("alert")).toHaveTextContent(
      "A group name must be 1 to 100 characters",
    );
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(sent).not.toContain("UpdateSandboxGroupName");
  });

  it("shows Name already in use under the field and keeps the draft", async () => {
    const user = userEvent.setup();
    setup([renameMock("nightly", nameTaken("nightly"))]);
    const input = await startEditing(user);
    await user.clear(input);
    await user.type(input, "nightly");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Name already in use",
    );
    expect(input).toHaveValue("nightly");
    expect(input).toBeEnabled();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "agents",
    );
    expect(toasts.error).not.toHaveBeenCalled();
    // A different draft clears it.
    await user.type(input, "-2");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows any other refusal as the page's other actions do", async () => {
    const user = userEvent.setup();
    setup([
      renameMock("renamed", {
        errors: [{ message: "forbidden", extensions: { code: "FORBIDDEN" } }],
      }),
    ]);
    const input = await startEditing(user);
    await user.clear(input);
    await user.type(input, "renamed");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(toasts.error).toHaveBeenCalledWith("Forbidden"));
    expect(input).toHaveValue("renamed");
  });

  it("holds every change, with the reason, for a member who cannot change the group", async () => {
    gate.denied = true;
    gate.reason = "Your role can view this workspace but not change it.";
    setup([]);

    const input = await screen.findByRole("textbox", { name: "Name" });
    expect(input).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit name" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText("Your role can view this workspace but not change it."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Make default" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Delete sandbox group" }),
    ).toBeDisabled();
    // The limit reads as it does for everyone.
    expect(
      screen.getByRole("textbox", { name: "Concurrency limit" }),
    ).toHaveValue("20");
  });
});

describe("SandboxGroupSettingsPage: only an Admin renames (w2/143)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    gate.denied = false;
    gate.reason = undefined;
    gate.held = {};
  });

  it("holds the name, with an Admin's reason, for a Developer, who can still make the group the default", async () => {
    gate.held = { canManage: "This action is limited to admins." };
    const { sent } = setup([]);

    const input = await screen.findByRole("textbox", { name: "Name" });
    expect(input).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit name" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText("This action is limited to admins."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Make default" })).toBeEnabled();
    expect(sent).not.toContain("updateSandboxGroupName");
  });
});

describe("SandboxGroupSettingsPage: the concurrency limit (w1/229)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    gate.denied = false;
    gate.reason = undefined;
    gate.held = {};
  });

  it("shows the limit as Render's read-only row, with its help, right under the name", async () => {
    setup([]);
    const limit = await screen.findByRole("textbox", {
      name: "Concurrency limit",
    });
    expect(limit).toHaveValue("20");
    expect(limit).toHaveAttribute("readonly");
    // Read-only, not disabled: it can be focused and its value selected.
    expect(limit).toBeEnabled();
    expect(limit).toHaveAccessibleDescription(
      "The maximum number of sandboxes that can run at the same time in this group.",
    );
    // Render's order: the name row, then the limit, then where the group's
    // sandboxes run: the data center, where Render's has Region (w10/m1021).
    const name = screen.getByRole("textbox", { name: "Name" });
    const dataCenter = screen.getByText("Data center", { selector: "dt" });
    expect(dataCenter.nextElementSibling).toHaveTextContent(
      "Falkenstein, Germany",
    );
    expect(screen.queryByText("Region")).not.toBeInTheDocument();
    const rows = [name, limit, dataCenter];
    for (let k = 1; k < rows.length; k++) {
      expect(
        rows[k - 1].compareDocumentPosition(rows[k]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    expect(screen.queryByRole("spinbutton")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Save" }),
    ).not.toBeInTheDocument();
  });
});

describe("SandboxGroupSettingsPage: Make default (w6/299)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    gate.denied = false;
    gate.reason = undefined;
    gate.held = {};
  });

  // Render's set-default-sandbox-group refuses a group in an environment
  // (409 default_sandbox_group_not_allowed_in_environment); the page shows
  // bex-api's words, as its other refusals, and the group stays not default.
  it("shows bex-api's refusal for a group in an environment", async () => {
    const user = userEvent.setup();
    const placed = { ...GROUP, environmentId: "evm-dc44tha9086ovmjtv6e0" };
    const refusal =
      "The group is in an environment. The default group can't be in one.";
    const { sent } = setup(
      [
        {
          request: {
            query: SetDefaultSandboxGroupDocument,
            variables: { id: GROUP.id, ownerId: "tea-a" },
          },
          result: {
            errors: [
              {
                message: refusal,
                extensions: {
                  code: "default_sandbox_group_not_allowed_in_environment",
                  errorCode: "default_sandbox_group_not_allowed_in_environment",
                  id: GROUP.id,
                },
              },
            ],
          },
        },
      ],
      [placed, OTHER],
      placed,
    );
    await user.click(
      await screen.findByRole("button", { name: "Make default" }),
    );

    await waitFor(() => expect(toasts.error).toHaveBeenCalledWith(refusal));
    expect(sent).toContain("SetDefaultSandboxGroup");
    expect(toasts.success).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Make default" })).toBeEnabled();
  });
});

// A failure with no answer from bex-api has no reason to show, so each action
// says in its own words what did not happen, Render's where it has them. The
// writes resolve with that failure (`errorPolicy: "all"`), so no catch block
// sees it.
describe("SandboxGroupSettingsPage: a change whose request never got through", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    gate.denied = false;
    gate.reason = undefined;
    gate.held = {};
  });

  /** A write of the group whose request the browser could not send. */
  const lost = (
    query: MockLink.MockedRequest["query"],
    patch: Record<string, string> = {},
  ) => ({
    request: { query, variables: { id: GROUP.id, ownerId: "tea-a", ...patch } },
    error: new TypeError("Failed to fetch"),
  });

  it("says the group was not renamed, and keeps the draft", async () => {
    const user = userEvent.setup();
    setup([lost(UpdateSandboxGroupNameDocument, { name: "renamed" })]);
    const input = await startEditing(user);
    await user.clear(input);
    await user.type(input, "renamed");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() =>
      expect(toasts.error).toHaveBeenCalledWith(
        "Unable to rename sandbox group. Try again?",
      ),
    );
    expect(input).toHaveValue("renamed");
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("says the group was not made the default", async () => {
    const user = userEvent.setup();
    setup([lost(SetDefaultSandboxGroupDocument)]);
    await user.click(
      await screen.findByRole("button", { name: "Make default" }),
    );

    await waitFor(() =>
      expect(toasts.error).toHaveBeenCalledWith(
        "Unable to make agents the default sandbox group. Try again?",
      ),
    );
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("says the group was not deleted, and stays on its page", async () => {
    const user = userEvent.setup();
    setup([lost(DeleteSandboxGroupDocument)]);
    await user.click(
      await screen.findByRole("button", { name: "Delete sandbox group" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo delete sandbox group agents",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Delete sandbox group" }),
    );

    await waitFor(() =>
      expect(toasts.error).toHaveBeenCalledWith(
        "Unable to delete sandbox group. Try again?",
      ),
    );
    expect(toasts.success).not.toHaveBeenCalled();
    expect(router.navigate).not.toHaveBeenCalled();
  });
});

describe("SandboxGroupSettingsPage: what a delete takes with it (w6/254)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    gate.denied = false;
    gate.reason = undefined;
    gate.held = {};
  });

  // Render's sidebar and page say "Images", but its delete confirmation
  // still lists "Custom images", so the list reads its own key.
  it("lists Sandboxes, Snapshots, Custom images and Brokered credentials", async () => {
    const user = userEvent.setup();
    setup([]);
    await user.click(
      await screen.findByRole("button", { name: "Delete sandbox group" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    const items = within(dialog)
      .getAllByText(/^• /)
      .map((item) => item.textContent);
    expect(items).toEqual([
      "• Sandboxes",
      "• Snapshots",
      "• Custom images",
      "• Brokered credentials",
    ]);
  });

  // w6/281: Render's SandboxGroupDeletionSummary query counts each part, and
  // the confirmation's rows read its words.
  function summaryMock(deletionSummary: Record<string, number>) {
    return {
      request: {
        query: SandboxGroupDeletionSummaryDocument,
        variables: { id: GROUP.id, ownerId: "tea-a" },
      },
      result: {
        data: {
          sandboxGroup: {
            __typename: "SandboxGroup",
            id: GROUP.id,
            deletionSummary: {
              __typename: "SandboxGroupDeletionSummary",
              ...deletionSummary,
            },
          },
        },
      },
    };
  }

  async function rowsWith(deletionSummary: Record<string, number>) {
    const user = userEvent.setup();
    setup([summaryMock(deletionSummary)]);
    await user.click(
      await screen.findByRole("button", { name: "Delete sandbox group" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await within(dialog).findByText(/^• Sandboxes: /);
    return within(dialog)
      .getAllByText(/^• /)
      .map((item) => item.textContent);
  }

  it("counts each part: active and suspended sandboxes, snapshots, images and credentials", async () => {
    expect(
      await rowsWith({
        activeSandboxCount: 3,
        suspendedSandboxCount: 1,
        snapshotCount: 2,
        imageCount: 4,
        credentialCount: 5,
      }),
    ).toEqual([
      "• Sandboxes: 3 active, 1 suspended",
      "• Snapshots: 2 available",
      "• Custom images: 4 image(s)",
      "• Brokered credentials: 5 credential(s)",
    ]);
  });

  it("reads just the active count when none is suspended", async () => {
    expect(
      await rowsWith({
        activeSandboxCount: 0,
        suspendedSandboxCount: 0,
        snapshotCount: 0,
        imageCount: 0,
        credentialCount: 0,
      }),
    ).toEqual([
      "• Sandboxes: 0 active",
      "• Snapshots: 0 available",
      "• Custom images: 0 image(s)",
      "• Brokered credentials: 0 credential(s)",
    ]);
  });
});
