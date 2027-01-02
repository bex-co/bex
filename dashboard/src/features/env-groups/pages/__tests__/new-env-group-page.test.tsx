import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const navigate = vi.hoisted(() => vi.fn());
// The history entry's state, which a service's Export → Create environment
// group fills (w4/m739).
const historyState = vi.hoisted(() => ({
  current: {} as Record<string, unknown>,
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
  useRouterState: ({
    select,
  }: {
    select: (state: {
      location: { pathname: string; state: unknown };
    }) => unknown;
  }) =>
    select({
      location: { pathname: "/new/env-group", state: historyState.current },
    }),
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
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useEnvGroupMutations: (next: () => Promise<unknown>) => {
    refetch.current = next;
    return { createGroup, busy: false };
  },
}));

import {
  forgetHandedEnvGroupContents,
  newEnvGroupWith,
} from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";
import { EnvGroupsDocument, EnvironmentsDocument } from "@/graphql/definitions";
import { expectEnterCreatesOnce, held } from "@/test/enter-creates-once";
import { press } from "@/test/press";
import { expectPressMarksFields } from "@/test/press-marks-fields";

const scope = { projectId: "prj-1", environmentId: "evm-staging" };
const submit = () =>
  screen.getByRole("button", { name: "Create Environment Group" });

beforeEach(() => {
  historyState.current = {};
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
  });

  // w3-routine/m836: the button was off until there was a name, where Render's
  // takes the press and marks the field. Render has no line by the button.
  it("marks an empty name when pressed, then creates one group however often it is pressed", async () => {
    const landing = held<void>();
    navigate.mockReturnValueOnce(landing.promise);
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await expectPressMarksFields({
      user,
      button: submit,
      create: createGroup,
      fields: { "Group name": { says: "Required", fill: "shared" } },
      line: null,
    });
    expect(screen.queryByRole("alert")).toBeNull();
    await expectEnterCreatesOnce({
      user,
      field: screen.getByLabelText("Group name"),
      create: createGroup,
      created: "evg-new",
    });
    expect(submit()).toBeDisabled();
    landing.release();
    await waitFor(() => expect(submit()).toBeEnabled());
  });

  it("marks an empty name and the rows the server would refuse in one press", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByRole("textbox", { name: /key/i }), "TOKEN");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    await user.type(
      screen.getByRole("textbox", { name: "Secret file 1 contents" }),
      "pem",
    );
    await expectPressMarksFields({
      user,
      button: submit,
      create: createGroup,
      fields: {
        "Group name": { says: "Required", fill: "shared" },
        "Variable 2 key": { says: "Required", fill: "OTHER" },
        "File name for secret file 1": { says: "Required", fill: "cert.pem" },
      },
      line: "Fix the variables and files marked above before creating the group.",
    });
    await user.click(submit());
    expect(createGroup).toHaveBeenCalledTimes(1);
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
      envVars: [{ key: "TOKEN", value: "abc" }],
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
    await user.type(screen.getByRole("textbox", { name: /key/i }), "1BAD");
    // Render's rule shows on the row as it is typed (w4/m739).
    expect(screen.getByRole("alert")).toHaveTextContent(
      "must not start with a digit",
    );
    await user.click(submit());
    expect(screen.getAllByRole("alert")).toHaveLength(2);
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

  // w4/m739: Render's Export → Create environment group opens this page with
  // the service's variables, and no secret files.
  it("opens with the variables a service's Export handed over, and creates the group with them", async () => {
    historyState.current = newEnvGroupWith({
      envVars: [
        { key: "DATABASE_URL", value: "postgres://db" },
        { key: "WIN_PATH", value: "C:\\Users\\me" },
      ],
    }).state;
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    const keys = screen.getAllByRole("textbox", { name: /key/i });
    expect(keys.map((key) => (key as HTMLInputElement).value)).toEqual([
      "DATABASE_URL",
      "WIN_PATH",
    ]);
    expect(screen.queryByRole("textbox", { name: /file/i })).toBeNull();

    await user.type(screen.getByLabelText("Group name"), "from-service");
    await user.click(submit());
    expect(createGroup).toHaveBeenCalledWith({
      name: "from-service",
      envVars: [
        { key: "DATABASE_URL", value: "postgres://db" },
        { key: "WIN_PATH", value: "C:\\Users\\me" },
      ],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
  });

  // w6/211: the Environment page's Create environment group hands the files
  // too. Render's page splits them out and, with no variables, opens no
  // blank variable row.
  it("opens with handed secret files, and no blank variable row when no variable came", () => {
    historyState.current = newEnvGroupWith({
      envVars: [],
      secretFiles: [{ name: "cert.pem", content: "pem" }],
    }).state;
    render(<NewEnvGroupPage />);
    expect(screen.queryByRole("textbox", { name: /key/i })).toBeNull();
    expect(
      screen.getByRole("textbox", { name: "File name for secret file 1" }),
    ).toHaveValue("cert.pem");
    expect(
      screen.getByRole("textbox", { name: "Secret file 1 contents" }),
    ).toHaveValue("pem");
    expect(
      screen.queryByRole("textbox", { name: "File name for secret file 2" }),
    ).toBeNull();
  });

  it("opens the same contents again on Back, and a blank form once they are forgotten", () => {
    historyState.current = newEnvGroupWith({
      envVars: [{ key: "API_KEY", value: "k1" }],
    }).state;
    const firstKey = () => {
      const view = render(<NewEnvGroupPage />);
      const [key] = screen.getAllByRole("textbox", { name: /key/i });
      const { value } = key as HTMLInputElement;
      view.unmount();
      return value;
    };
    expect(firstKey()).toBe("API_KEY");
    expect(firstKey()).toBe("API_KEY");

    forgetHandedEnvGroupContents();
    expect(firstKey()).toBe("");
  });

  it("turns a .env pasted into a Key field into one row per variable", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.click(screen.getByRole("textbox", { name: /key/i }));
    await user.paste("A=1\nB=2\nC=3");
    expect(
      screen
        .getAllByRole("textbox", { name: /key/i })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["A", "B", "C"]);

    await user.type(screen.getByLabelText("Group name"), "pasted");
    await user.click(submit());
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({
        envVars: [
          { key: "A", value: "1" },
          { key: "B", value: "2" },
          { key: "C", value: "3" },
        ],
      }),
    );
  });

  it("replaces a filled row a .env is pasted into", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    const key = screen.getByRole("textbox", { name: /key/i });
    await user.type(key, "TYPED");
    await user.paste("A=1\nB=2");
    expect(
      screen
        .getAllByRole("textbox", { name: /key/i })
        .map((field) => (field as HTMLInputElement).value),
    ).toEqual(["A", "B"]);
  });

  it.each([
    ["_", "x", "Key must not be a single underscore or single period."],
    ["SPACES", " ", "Value cannot be only whitespace"],
  ])("refuses %j = %j with Render's message", async (key, value, message) => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.type(screen.getByRole("textbox", { name: /key/i }), key);
    await user.type(
      screen.getByLabelText(/value/i, { selector: "textarea" }),
      value,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(message);
    await user.click(submit());
    expect(createGroup).not.toHaveBeenCalled();
    expect(document.activeElement).toHaveAttribute("aria-invalid", "true");
  });

  // w4/771: Render's words for a blank and a repeated name. A row nothing was
  // typed into is still left out, with no message.
  it("says Required for a blank key on a row with a value, and sends nothing", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    expect(screen.queryByRole("alert")).toBeNull();
    await user.type(
      screen.getByLabelText(/value/i, { selector: "textarea" }),
      "abc",
    );
    expect(screen.getByRole("alert")).toHaveTextContent(/^Required$/);
    expect(screen.getByRole("textbox", { name: /key/i })).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    await user.click(submit());
    expect(createGroup).not.toHaveBeenCalled();
  });

  // w4/776: Render's create form says Required on a blank key beside other
  // rows once it is submitted; a lone empty row is left out, as above.
  it("refuses a blank variable row beside others with Required on submit, then creates once it is gone", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.type(screen.getByRole("textbox", { name: /key/i }), "TOKEN");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    const blank = screen.getByRole("textbox", { name: "Variable 2 key" });
    // Nothing is marked before a submit, as on Render.
    expect(screen.queryByRole("alert")).toBeNull();
    expect(submit()).toBeEnabled();

    await user.click(submit());
    expect(createGroup).not.toHaveBeenCalled();
    expect(blank).toHaveAttribute("aria-invalid", "true");
    expect(blank).toHaveAccessibleDescription("Required");

    await user.click(screen.getByRole("button", { name: "Remove variable 2" }));
    await user.click(submit());
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({
        envVars: [{ key: "TOKEN", value: "" }],
      }),
    );
  });

  // Render marks each repeat, not the row that held the key first (w4/772).
  it("names a repeated key on the repeat", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.type(screen.getByRole("textbox", { name: /key/i }), "TOKEN");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "Variable 2 key" }),
      " TOKEN",
    );
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual(['Duplicate key "TOKEN" is not allowed.']);
    expect(
      screen.getByRole("textbox", { name: "Variable 1 key" }),
    ).toHaveAttribute("aria-invalid", "false");
    expect(
      screen.getByRole("textbox", { name: "Variable 2 key" }),
    ).toHaveAttribute("aria-invalid", "true");
    await user.click(submit());
    expect(createGroup).not.toHaveBeenCalled();
  });

  // w4/772: Render's page adds every imported or pasted variable as a row of
  // its own, a key the page holds included, and the repeat blocks the create
  // until one is removed.
  it("imports a key the page holds as a second row, marked until one is removed", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.type(screen.getByRole("textbox", { name: /key/i }), "A");
    await user.type(
      screen.getByLabelText(/value/i, { selector: "textarea" }),
      "1",
    );
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.click(screen.getByRole("button", { name: "Import from .env" }));
    await user.click(screen.getByRole("textbox", { name: "Dotenv contents" }));
    await user.paste("A=2");
    await user.click(screen.getByRole("button", { name: "Add variables" }));

    // The blank row the import found is gone, and A is there twice.
    expect(
      screen
        .getAllByRole("textbox", { name: /key/i })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["A", "A"]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "A" is not allowed.',
    );
    await user.click(submit());
    expect(createGroup).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Remove variable 1" }));
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(submit());
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({
        envVars: [{ key: "A", value: "2" }],
      }),
    );
  });

  it("adds a pasted key the page holds as a repeat", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByRole("textbox", { name: /key/i }), "A");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.click(screen.getByRole("textbox", { name: "Variable 2 key" }));
    await user.paste("A=2\nB=3");
    expect(
      screen
        .getAllByRole("textbox", { name: /key/i })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["A", "A", "B"]);
    expect(screen.getByRole("alert")).toHaveTextContent(
      'Duplicate key "A" is not allowed.',
    );
  });

  it("gives a secret file name the same two messages", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    await user.type(
      screen.getByRole("textbox", { name: "Secret file 1 contents" }),
      "pem",
    );
    expect(screen.getByRole("alert")).toHaveTextContent(/^Required$/);

    await user.type(
      screen.getByRole("textbox", { name: "File name for secret file 1" }),
      "cert.pem",
    );
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    await user.type(
      screen.getByRole("textbox", { name: "File name for secret file 2" }),
      "cert.pem",
    );
    expect(
      screen.getAllByRole("alert").map((alert) => alert.textContent),
    ).toEqual(['Duplicate key "cert.pem" is not allowed.']);
    expect(
      screen.getByRole("textbox", { name: "File name for secret file 2" }),
    ).toHaveAttribute("aria-invalid", "true");
  });

  it("generates Render's 32-character lowercase hex value in the browser and sends it as value", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupPage />);
    await user.type(screen.getByLabelText("Group name"), "generated");
    await user.type(screen.getByRole("textbox", { name: /key/i }), "SECRET");
    await user.click(
      screen.getByRole("button", { name: "Generate value for variable 1" }),
    );
    const field = screen.getByLabelText(/value/i, {
      selector: "textarea",
    }) as HTMLTextAreaElement;
    expect(field).toBeEnabled();
    expect(field.value).toMatch(/^[0-9a-f]{32}$/);
    const generated = field.value;

    await user.click(submit());
    expect(createGroup).toHaveBeenCalledWith({
      name: "generated",
      envVars: [{ key: "SECRET", value: generated }],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
  });

  // Render's page is its create form's editors, which go on in the new row
  // whatever the press was made with.
  it.each(["keyboard", "mouse"])(
    "by %s, Add goes on in the row it adds (w3-routine/375)",
    async (by) => {
      const user = userEvent.setup();
      render(<NewEnvGroupPage />);
      for (const [add, field] of [
        ["Add Environment Variable", "Variable 2 key"],
        ["Add Secret File", "File name for secret file 1"],
      ]) {
        const button = screen.getByRole("button", { name: add });
        await (by === "mouse" ? user.click(button) : press(user, button));
        expect(screen.getByRole("textbox", { name: field })).toHaveFocus();
      }
    },
  );

  // w3-routine/227: section headings sit directly under the h1 page header,
  // matching /env-groups/$groupId and /web/new without skipping h2.
  it("renders Environment Variables and Secret Files as h2 headings with no h3 skip", () => {
    render(<NewEnvGroupPage />);
    expect(
      screen.getByRole("heading", { level: 1, name: "New Environment Group" }),
    ).toBeVisible();
    expect(
      screen
        .getAllByRole("heading", { level: 2 })
        .map((heading) => heading.textContent),
    ).toEqual(["Environment Variables", "Secret Files"]);
    expect(screen.queryAllByRole("heading", { level: 3 })).toEqual([]);
  });
});
