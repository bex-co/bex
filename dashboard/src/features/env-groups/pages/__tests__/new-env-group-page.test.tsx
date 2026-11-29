import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
}));

const query = vi.hoisted(() => vi.fn(async () => ({ data: {} })));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => ({ query }),
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

const createGroup = vi.hoisted(() => vi.fn());
const refetch = vi.hoisted(() => ({
  current: undefined as undefined | (() => Promise<unknown>),
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroupMutations: (next: () => Promise<unknown>) => {
    refetch.current = next;
    return { createGroup, busy: false };
  },
}));

import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";
import { EnvGroupsDocument, EnvironmentsDocument } from "@/graphql/definitions";

const scope = { projectId: "prj-1", environmentId: "evm-staging" };
const submit = () =>
  screen.getByRole("button", { name: "Create Environment Group" });

beforeEach(() => {
  navigate.mockReset();
  query.mockClear();
  createGroup.mockReset().mockResolvedValue("evg-new");
});

describe("NewEnvGroupPage (w1/m684)", () => {
  it("is Render's page: the title, one empty variable row, and no scope or service picker", () => {
    render(<NewEnvGroupPage />);
    expect(
      screen.getByRole("heading", { level: 1, name: "New Environment Group" }),
    ).toBeVisible();
    expect(screen.getAllByRole("textbox", { name: /key/i })).toHaveLength(1);
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(submit()).toBeDisabled();
  });

  it("creates a workspace group, leaving out the blank row, and lands on the list", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "  shared  ");
    await user.click(submit());

    expect(createGroup).toHaveBeenCalledWith({
      name: "shared",
      envVars: [],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({ to: "/env-groups" }),
    );
  });

  it("creates the group in its environment with its contents, and lands on that section", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage scope={scope} />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.type(screen.getByRole("textbox", { name: /key/i }), "TOKEN");
    await user.type(
      screen.getByLabelText(/value/i, { selector: "textarea" }),
      "abc",
    );
    await user.click(screen.getByRole("button", { name: /add secret file/i }));
    await user.type(
      screen.getByRole("textbox", { name: /file.*name|name.*file/i }),
      "cert.pem",
    );
    await user.click(submit());

    expect(createGroup).toHaveBeenCalledWith({
      name: "shared",
      envVars: [{ key: "TOKEN", value: "abc", generateValue: undefined }],
      secretFiles: [{ name: "cert.pem", content: "" }],
      serviceIds: [],
      environmentId: "evm-staging",
    });
    await waitFor(() =>
      expect(navigate).toHaveBeenCalledWith({
        to: "/project/$projectId/environment/$environmentId",
        params: scope,
      }),
    );
  });

  it("refuses a variable the server would, before sending it", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.type(screen.getByRole("textbox", { name: /key/i }), "1 BAD");
    await user.click(submit());
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(createGroup).not.toHaveBeenCalled();
  });

  it("stays on the page, its draft kept, when the create fails", async () => {
    createGroup.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    render(<NewEnvGroupPage scope={scope} />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.click(submit());
    await waitFor(() => expect(createGroup).toHaveBeenCalled());
    expect(navigate).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Group name")).toHaveValue("shared");
  });

  it("re-reads the lists the group joins, so it is there on arrival", async () => {
    const { rerender } = render(<NewEnvGroupPage scope={scope} />);
    await refetch.current?.();
    expect(query.mock.calls.map(([options]: never[]) => options)).toEqual([
      expect.objectContaining({
        query: EnvGroupsDocument,
        variables: { ownerId: "tea-1" },
        fetchPolicy: "network-only",
      }),
      expect.objectContaining({
        query: EnvironmentsDocument,
        variables: { projectId: "prj-1" },
        fetchPolicy: "network-only",
      }),
    ]);

    query.mockClear();
    rerender(<NewEnvGroupPage />);
    await refetch.current?.();
    expect(query).toHaveBeenCalledOnce();
  });
});
