import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { MockLink } from "@apollo/client/testing";
import { ApolloProvider } from "@apollo/client/react";
import {
  SetWorkspaceEmailDocument,
  WorkspaceEmailDocument,
} from "@/graphql/definitions";
import { shape } from "@/test/card-shape";
import { WorkspaceEmailField } from "@/features/workspaces/components/workspace-email-field";
import { WorkspaceEmailFieldSkeleton } from "@/features/workspaces/components/workspace-details-card-skeleton";

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
afterEach(() => vi.clearAllMocks());

type MockedResponse = MockLink.MockedResponse;

const answer = (email: string) => ({
  __typename: "Workspace" as const,
  id: "tea-1",
  email,
});
const read = (email: string): MockedResponse => ({
  request: { query: WorkspaceEmailDocument, variables: { id: "tea-1" } },
  result: { data: { workspace: answer(email) } },
});
const set = (
  email: string,
  result: MockedResponse["result"],
): MockedResponse => ({
  request: {
    query: SetWorkspaceEmailDocument,
    variables: { id: "tea-1", email },
  },
  result,
});
const refusal = (message: string, code: string) => ({
  errors: [new GraphQLError(message, { extensions: { code } })],
});

async function field(
  mocks: MockedResponse[],
  {
    canEdit = true,
    noPermissionReason,
  }: { canEdit?: boolean; noPermissionReason?: string } = {},
) {
  const user = userEvent.setup();
  const client = new ApolloClient({
    link: new MockLink(mocks),
    cache: new InMemoryCache(),
  });
  render(
    <ApolloProvider client={client}>
      <WorkspaceEmailField
        workspaceId="tea-1"
        canEdit={canEdit}
        noPermissionReason={noPermissionReason}
      />
    </ApolloProvider>,
  );
  return {
    user,
    client,
    input: await screen.findByRole("textbox", { name: "Email" }),
  };
}

const save = () => screen.getByRole("button", { name: "Save changes" });
const HELP =
  "Email address for workspace updates, such as system notifications. Notices are sent only to an address a workspace member has verified.";
const edit = (user: ReturnType<typeof userEvent.setup>) =>
  user.click(screen.getByRole("button", { name: "Edit workspace email" }));

// w39/m6: Render's Workspace Settings → Email.
describe("WorkspaceEmailField", () => {
  it("saves a valid address and shows it as the server spells it", async () => {
    const { user, input } = await field([
      read("owner@example.com"),
      set("Team@example.com", {
        data: { setWorkspaceEmail: answer("team@example.com") },
      }),
    ]);
    // Render's RowInput (w22/162): the stored address, read-only until Edit.
    expect(input).toHaveValue("owner@example.com");
    expect(input).toBeDisabled();
    await edit(user);
    expect(save()).toBeDisabled();
    await user.clear(input);
    await user.type(input, "Team");
    expect(save()).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Please enter a valid email address",
    );
    await user.type(input, "@example.com");
    await user.click(save());
    await waitFor(() => expect(input).toHaveValue("team@example.com"));
    expect(input).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();
    expect(screen.getByText(HELP)).toBeInTheDocument();
  });

  // w22/170: a phone opens its email keyboard, and a screen reader reads the
  // help with the field, and the error after it.
  it("is an email input described by its help, then by its error", async () => {
    const { user, input } = await field([read("owner@example.com")]);
    expect(input).toHaveAttribute("type", "email");
    expect(input).toHaveAccessibleDescription(HELP);
    await edit(user);
    await user.clear(input);
    await user.type(input, "team");
    expect(input).toBeInvalid();
    expect(input).toHaveAccessibleDescription(
      `${HELP} Please enter a valid email address`,
    );
  });

  it("keeps the edit when a save fails", async () => {
    const { user, input } = await field([
      read("owner@example.com"),
      set("team@example.com", refusal("nope", "BAD_REQUEST")),
    ]);
    await edit(user);
    await user.clear(input);
    await user.type(input, "team@example.com");
    await user.click(save());
    expect(await screen.findByRole("alert")).toHaveTextContent("Nope");
    expect(input).toHaveValue("team@example.com");
    expect(save()).toBeEnabled();
  });

  it("drops a refused save's message once its edit is cancelled", async () => {
    const { user, input } = await field([
      read("owner@example.com"),
      set("team@example.com", refusal("nope", "BAD_REQUEST")),
    ]);
    await edit(user);
    await user.clear(input);
    await user.type(input, "team@example.com");
    await user.click(save());
    expect(await screen.findByRole("alert")).toHaveTextContent("Nope");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(input).toHaveValue("owner@example.com");
    await edit(user);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  // w22/162: a page left open follows an address saved elsewhere.
  it("shows an address saved elsewhere and offers nothing to save", async () => {
    const { client, input } = await field([read("owner@example.com")]);
    act(() =>
      client.writeQuery({
        query: WorkspaceEmailDocument,
        variables: { id: "tea-1" },
        data: { workspace: answer("ops@example.com") },
      }),
    );
    await waitFor(() => expect(input).toHaveValue("ops@example.com"));
    expect(input).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();
  });

  it("shows every other member the address, disabled with the reason", async () => {
    const { input } = await field([read("team@example.com")], {
      canEdit: false,
      noPermissionReason:
        "Only workspace admins can change the workspace email.",
    });
    expect(input).toHaveValue("team@example.com");
    expect(input).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit workspace email" }),
    ).toBeNull();
    expect(input).toHaveAccessibleDescription(
      `${HELP} Only workspace admins can change the workspace email.`,
    );
  });

  // w22/170: while the role is being checked there is no reason to give.
  it("holds the address with no reason when the card gives none", async () => {
    const { input } = await field([read("team@example.com")], {
      canEdit: false,
    });
    expect(input).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit workspace email" }),
    ).toBeNull();
    expect(input).toHaveAccessibleDescription(HELP);
  });

  it("says a failed read is not an empty address", async () => {
    const { input } = await field([
      {
        request: { query: WorkspaceEmailDocument, variables: { id: "tea-1" } },
        error: new Error("down"),
      },
    ]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "The workspace email could not be loaded.",
    );
    expect(input).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit workspace email" }),
    ).toBeNull();
  });

  it("reserves the row's lines while it loads", async () => {
    const { container: pending } = render(<WorkspaceEmailFieldSkeleton />);
    await field([read("owner@example.com")]);
    const ready = screen
      .getByRole("textbox", { name: "Email" })
      .closest(".space-y-2")!.parentElement!;
    const reserved = pending.firstElementChild!;
    expect(reserved.className).toBe(ready.className);
    expect(shape(reserved)).toBe(shape(ready));
  });
});
