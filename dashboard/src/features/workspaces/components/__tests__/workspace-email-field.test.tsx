import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GraphQLError } from "graphql";
import type { MockLink } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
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

async function field(mocks: MockedResponse[], canEdit = true) {
  const user = userEvent.setup();
  render(
    <MockedProvider mocks={mocks}>
      <WorkspaceEmailField workspaceId="tea-1" canEdit={canEdit} />
    </MockedProvider>,
  );
  return { user, input: await screen.findByRole("textbox", { name: "Email" }) };
}

const save = () => screen.getByRole("button", { name: "Save" });

// w39/m6: Render's Workspace Settings → Email.
describe("WorkspaceEmailField", () => {
  it("saves a valid address and shows it as the server spells it", async () => {
    const { user, input } = await field([
      read("owner@example.com"),
      set("Team@example.com", {
        data: { setWorkspaceEmail: answer("team@example.com") },
      }),
    ]);
    expect(input).toHaveValue("owner@example.com");
    expect(save()).toBeDisabled();
    await user.clear(input);
    await user.type(input, "Team");
    expect(save()).toBeDisabled();
    await user.type(input, "@example.com");
    await user.click(save());
    await waitFor(() => expect(input).toHaveValue("team@example.com"));
    expect(save()).toBeDisabled();
    expect(input).toHaveAccessibleDescription(
      "Email address for workspace updates, such as system notifications. Notices are sent only to an address a workspace member has verified.",
    );
  });

  it("keeps the edit when a save fails", async () => {
    const { user, input } = await field([
      read("owner@example.com"),
      set("team@example.com", refusal("nope", "BAD_REQUEST")),
    ]);
    await user.clear(input);
    await user.type(input, "team@example.com");
    await user.click(save());
    expect(await screen.findByRole("alert")).toHaveTextContent("Nope");
    expect(input).toHaveValue("team@example.com");
    expect(save()).toBeEnabled();
  });

  it("shows every other member the address, disabled with the reason", async () => {
    const { user, input } = await field([read("team@example.com")], false);
    expect(input).toHaveValue("team@example.com");
    expect(input).toBeDisabled();
    await user.hover(save().parentElement!);
    expect(
      await screen.findAllByText(
        "Only workspace admins can change the workspace email.",
      ),
    ).not.toHaveLength(0);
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
  });

  it("reserves the row's lines while it loads", async () => {
    const { container: pending } = render(<WorkspaceEmailFieldSkeleton />);
    await field([read("owner@example.com")]);
    const ready = screen
      .getByRole("textbox", { name: "Email" })
      .closest("div")!;
    const reserved = pending.firstElementChild!;
    expect(reserved.className).toBe(ready.className);
    expect(reserved.childElementCount).toBe(ready.childElementCount);
    expect(shape(reserved.lastElementChild!)).toBe(
      shape(ready.lastElementChild!),
    );
  });
});
