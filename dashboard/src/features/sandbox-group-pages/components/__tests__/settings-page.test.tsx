import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { apolloCacheConfig } from "@/common/apollo/cache";
import {
  SandboxGroupDocument,
  SandboxGroupsDocument,
  UpdateSandboxGroupLimitDocument,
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

const gate = vi.hoisted(() => ({
  denied: false,
  reason: undefined as string | undefined,
}));
vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => gate,
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-a" }),
}));
vi.mock(
  "@/features/sandbox-groups/components/sandbox-group-credentials-panel",
  () => ({ SandboxGroupCredentialsPanel: () => null }),
);

import { SandboxGroupSettingsPage } from "@/features/sandbox-group-pages/components/settings-page";

const GROUP = {
  __typename: "SandboxGroup" as const,
  id: "sbg-dc44tha9086ovmjtv6c0",
  name: "agents",
  region: "oregon",
  isDefault: false,
  environmentId: null,
  concurrencyLimit: 20,
  ownerId: "tea-a",
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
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
function setup(mocks: MockLink.MockedResponse[], listAfter = [GROUP, OTHER]) {
  const sent: string[] = [];
  const record = new ApolloLink((operation, forward) => {
    sent.push(operation.operationName ?? "");
    return forward(operation);
  });
  const link = new MockLink([
    {
      request: {
        query: SandboxGroupDocument,
        variables: { id: GROUP.id, ownerId: "tea-a" },
      },
      result: { data: { sandboxGroup: GROUP } },
    },
    {
      request: {
        query: SandboxGroupsDocument,
        variables: { ownerId: "tea-a" },
      },
      result: { data: { sandboxGroups: [GROUP, OTHER] } },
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

    await waitFor(() =>
      expect(
        screen.getByRole("heading", { level: 1, name: "renamed" }),
      ).toBeInTheDocument(),
    );
    expect(sent).toContain("UpdateSandboxGroupName");
    expect(
      within(screen.getByRole("list", { name: "groups" })).getByText("renamed"),
    ).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Name" })).toHaveValue(
      "renamed",
    );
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
    expect(screen.getByRole("spinbutton")).toBeDisabled();
  });

  it("shows the limit the API answered when it caps the one typed", async () => {
    // w22/039: a Hobby group is held to Render's 100 per group, so a 500
    // saves as 100 and the field says so.
    const user = userEvent.setup();
    setup([
      {
        request: {
          query: UpdateSandboxGroupLimitDocument,
          variables: { id: GROUP.id, ownerId: "tea-a", concurrencyLimit: 500 },
        },
        result: {
          data: {
            updateSandboxGroup: {
              __typename: "SandboxGroup",
              id: GROUP.id,
              concurrencyLimit: 100,
            },
          },
        },
      },
    ]);
    const limit = await screen.findByRole("spinbutton");
    await user.clear(limit);
    await user.type(limit, "500");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(toasts.success).toHaveBeenCalledWith(
        "Saved the concurrency limit",
      ),
    );
    expect(limit).toHaveValue(100);
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("shows a refused limit as a toast", async () => {
    const user = userEvent.setup();
    setup([
      {
        request: {
          query: UpdateSandboxGroupLimitDocument,
          variables: { id: GROUP.id, ownerId: "tea-a", concurrencyLimit: 5 },
        },
        result: {
          errors: [{ message: "forbidden", extensions: { code: "FORBIDDEN" } }],
        },
      },
    ]);
    const limit = await screen.findByRole("spinbutton");
    await user.clear(limit);
    await user.type(limit, "5");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(toasts.error).toHaveBeenCalledWith("Forbidden"));
  });
});
