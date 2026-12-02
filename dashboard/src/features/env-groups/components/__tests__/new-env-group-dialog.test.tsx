import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

const createGroup = vi.fn();

vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroupMutations: () => ({ createGroup, busy: false }),
}));

import { NewEnvGroupDialog } from "@/features/env-groups/components/new-env-group-dialog";

beforeEach(() => {
  createGroup.mockReset().mockResolvedValue("eg-new");
});

describe("NewEnvGroupDialog", () => {
  it("blocks a blank name, then returns the created group id", async () => {
    const onCreated = vi.fn();
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={onCreated} />);

    const submit = screen.getByRole("button", {
      name: "Create Environment Group",
    });
    expect(submit).toBeDisabled();

    await user.type(screen.getByLabelText("Group name"), "   ");
    expect(submit).toBeDisabled();
    expect(createGroup).not.toHaveBeenCalled();

    await user.clear(screen.getByLabelText("Group name"));
    await user.type(screen.getByLabelText("Group name"), "Shared production");
    await user.click(submit);

    expect(createGroup).toHaveBeenCalledWith({
      name: "Shared production",
      envVars: [],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
    expect(onCreated).toHaveBeenCalledWith("eg-new");
  });

  it("submits initial variables, secret files, and service links once", async () => {
    const user = userEvent.setup();
    render(
      <NewEnvGroupDialog
        open
        onCreated={vi.fn()}
        services={[
          { id: "srv-web", name: "Web API" } as never,
          { id: "srv-worker", name: "Worker" } as never,
        ]}
      />,
    );

    await user.type(screen.getByLabelText("Group name"), "Shared production");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(screen.getByLabelText("Key"), "API_TOKEN");
    await user.type(screen.getByLabelText("Value"), "secret");
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    await user.type(screen.getByLabelText("File name"), "ca.pem");
    await user.type(screen.getByLabelText("Contents"), "CERT");
    await user.click(screen.getByLabelText(/Web API/));
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    expect(createGroup).toHaveBeenCalledTimes(1);
    expect(createGroup).toHaveBeenCalledWith({
      name: "Shared production",
      envVars: [
        { key: "API_TOKEN", value: "secret", generateValue: undefined },
      ],
      secretFiles: [{ name: "ca.pem", content: "CERT" }],
      serviceIds: ["srv-web"],
      environmentId: null,
    });
  });

  // At 390px an ordinary service name and its ID sat side by side in the
  // service label and set the dialog's implicit grid track to 392px in a 308px
  // column, so fields, cards and Create ran past the frame. The dialog and the
  // service grid now bound their columns and each label stacks name over a
  // truncating ID; geometry itself is verified in a real browser.
  it("bounds its columns and stacks each service's name over its id", () => {
    render(
      <NewEnvGroupDialog
        open
        onCreated={vi.fn()}
        services={[
          {
            id: "srv-d9bj8s3eg85c7390eb9g",
            name: "beancount-cms-v2",
          } as never,
        ]}
      />,
    );

    const checkbox = screen.getByRole("checkbox", {
      name: /beancount-cms-v2\s*srv-d9bj8s3eg85c7390eb9g/,
    });
    const label = document.querySelector(`label[for="${checkbox.id}"]`)!;
    expect(label).toHaveClass("min-w-0", "flex-1", "flex-col", "items-stretch");
    for (const text of label.querySelectorAll("span")) {
      expect(text).toHaveClass("block", "truncate");
    }
    expect(label.parentElement!.parentElement).toHaveClass("grid-cols-1");
    expect(screen.getByRole("dialog")).toHaveClass("grid-cols-[minmax(0,1fr)]");
  });

  // w5/m149: Render lets a group set PORT, so bex accepts it like any key.
  it("creates a group with PORT like any other key", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} services={[]} />);

    await user.type(screen.getByLabelText("Group name"), "Shared production");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(screen.getByLabelText("Key"), "PORT");
    await user.type(screen.getByLabelText("Value"), "8080");

    expect(screen.getByLabelText("Key")).not.toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(createGroup).toHaveBeenCalledWith({
      name: "Shared production",
      envVars: [{ key: "PORT", value: "8080", generateValue: undefined }],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
  });

  // w2/m95 t002: the value field was a single-line `type="password"` input, so
  // a pasted PEM key lost its newlines on the way into state. It is now a
  // masked auto-growing textarea — still dots, but it keeps what was pasted.
  it("keeps a pasted multi-line value and stays masked", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} services={[]} />);

    await user.type(screen.getByLabelText("Group name"), "Shared production");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(screen.getByLabelText("Key"), "PEM");
    const value = screen.getByLabelText("Value");
    expect(value.tagName).toBe("TEXTAREA");
    // jsdom ignores -webkit-text-security, so the mask is checked as the class
    // that sets it.
    expect(value).toHaveClass("[-webkit-text-security:disc]");

    await user.click(value);
    await user.paste("-----BEGIN KEY-----\nline-one\n-----END KEY-----");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    expect(createGroup).toHaveBeenCalledWith({
      name: "Shared production",
      envVars: [
        {
          key: "PEM",
          value: "-----BEGIN KEY-----\nline-one\n-----END KEY-----",
          generateValue: undefined,
        },
      ],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
  });

  it("sends generateValue without a conflicting literal", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} />);

    await user.type(screen.getByLabelText("Group name"), "Generated secrets");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(screen.getByLabelText("Key"), "SESSION_SECRET");
    await user.click(
      screen.getByRole("button", { name: "Generate value for variable 1" }),
    );
    expect(screen.getByLabelText("Value")).toBeDisabled();
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    expect(createGroup).toHaveBeenCalledWith({
      name: "Generated secrets",
      envVars: [
        { key: "SESSION_SECRET", value: undefined, generateValue: true },
      ],
      secretFiles: [],
      serviceIds: [],
      environmentId: null,
    });
  });

  it("imports dotenv entries into the unsaved create draft", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} />);

    await user.type(screen.getByLabelText("Group name"), "Imported values");
    await user.click(screen.getByRole("button", { name: "Import from .env" }));
    await user.type(
      screen.getByRole("textbox", { name: "Dotenv contents" }),
      "API_URL=https://example.test\nTOKEN=opaque",
    );
    await user.click(screen.getByRole("button", { name: "Add variables" }));

    expect(screen.getByDisplayValue("API_URL")).toBeInTheDocument();
    expect(screen.getByDisplayValue("TOKEN")).toBeInTheDocument();
    expect(createGroup).not.toHaveBeenCalled();
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({
        envVars: [
          {
            key: "API_URL",
            value: "https://example.test",
            generateValue: undefined,
          },
          { key: "TOKEN", value: "opaque", generateValue: undefined },
        ],
      }),
    );
  });

  it("blocks invalid variable keys before calling create", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} />);

    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(screen.getByLabelText("Key"), "bad key");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    expect(createGroup).not.toHaveBeenCalled();
    // The row names Render's rule, and the form says why nothing was sent.
    const alerts = screen
      .getAllByRole("alert")
      .map((alert) => alert.textContent);
    expect(alerts).toEqual([
      expect.stringContaining("Environment variable keys must consist of"),
      "Fix the variables and files marked above before creating the group.",
    ]);
  });

  it("marks duplicate keys on both rows and disables Create (w21/015)", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} />);

    await user.type(screen.getByLabelText("Group name"), "shared");
    const add = screen.getByRole("button", {
      name: "Add Environment Variable",
    });
    await user.click(add);
    await user.click(add);
    const [first, second] = screen.getAllByLabelText("Key");
    await user.type(first, "ALPHA");
    await user.type(second, "ALPHA");

    const submit = screen.getByRole("button", {
      name: "Create Environment Group",
    });
    expect(submit).toBeDisabled();
    expect(
      screen.getAllByText("Each variable key must be unique."),
    ).toHaveLength(2);

    await user.clear(second);
    await user.type(second, "Alpha");
    expect(submit).toBeEnabled();
  });

  it("refuses a 101-character group name inline before submit (w21/036)", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} />);
    const submit = screen.getByRole("button", {
      name: "Create Environment Group",
    });
    await user.click(screen.getByLabelText("Group name"));
    await user.paste("a".repeat(101));
    expect(submit).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent("up to 100 characters");

    await user.clear(screen.getByLabelText("Group name"));
    await user.paste("受".repeat(100));
    expect(submit).toBeEnabled();
  });

  it("stays open and does not navigate when creation fails", async () => {
    createGroup.mockResolvedValue(null);
    const onCreated = vi.fn();
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={onCreated} />);

    await user.type(screen.getByLabelText("Group name"), "shared");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    expect(onCreated).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByLabelText("Group name")).toHaveValue("shared");
  });

  // --- w4/m111: scope-filtered link candidates ---
  //
  // Live on 2026-09-17 this dialog listed every workspace service with no
  // scope control at all, so checking a service that lives in an Environment
  // produced a create the backend deterministically refused:
  // "linked services must have the same Environment scope as the environment
  // group". The only way through was create-unlinked -> Move -> link.

  const ENVIRONMENTS = [
    { id: "evm-qa", name: "qa-env" },
    { id: "evm-prod", name: "prod-env" },
  ] as never;
  const SERVICES = [
    { id: "srv-ws", name: "workspace-svc" },
    { id: "srv-qa", name: "qa-svc" },
  ] as never;
  const SERVICE_ENVIRONMENTS = new Map([["srv-qa", "evm-qa"]]);

  function renderScoped(props: Record<string, unknown> = {}) {
    return render(
      <NewEnvGroupDialog
        open
        onCreated={vi.fn()}
        services={SERVICES}
        environments={ENVIRONMENTS}
        serviceEnvironmentById={SERVICE_ENVIRONMENTS}
        {...props}
      />,
    );
  }

  it("offers every service under Workspace scope (w8/179)", () => {
    renderScoped();

    expect(
      screen.getByRole("checkbox", { name: /workspace-svc/ }),
    ).toBeTruthy();
    // A workspace group links to a service in an Environment too, as on Render.
    expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeTruthy();
  });

  it("offers only that Environment's services once one is picked", async () => {
    const user = userEvent.setup();
    renderScoped();

    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "qa-env" }));

    expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeTruthy();
    expect(
      screen.queryByRole("checkbox", { name: /workspace-svc/ }),
    ).toBeNull();
  });

  it("creates in the picked Environment with its links attached", async () => {
    const user = userEvent.setup();
    renderScoped();

    await user.type(screen.getByLabelText("Group name"), "qa-evg");
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "qa-env" }));
    await user.click(screen.getByRole("checkbox", { name: /qa-svc/ }));
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    expect(createGroup).toHaveBeenCalledWith({
      name: "qa-evg",
      envVars: [],
      secretFiles: [],
      serviceIds: ["srv-qa"],
      environmentId: "evm-qa",
    });
  });

  it("drops checks the new scope has made incompatible", async () => {
    const user = userEvent.setup();
    renderScoped();

    await user.type(screen.getByLabelText("Group name"), "qa-evg");
    await user.click(screen.getByRole("checkbox", { name: /workspace-svc/ }));
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "qa-env" }));
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );

    // The workspace service must not ride along into the qa-env create.
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({ serviceIds: [], environmentId: "evm-qa" }),
    );
  });

  it("opens on the initial scope the service page hands it", () => {
    renderScoped({ initialEnvironmentId: "evm-qa" });

    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("qa-env");
    expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeTruthy();
  });

  it.each(["before", "after"])(
    "initializes the first controlled opening when scope resolves %s opening",
    async (resolution) => {
      const user = userEvent.setup();
      const props = {
        onCreated: vi.fn(),
        services: SERVICES,
        initialServiceIds: ["srv-qa"],
      };
      const { rerender } = render(
        <NewEnvGroupDialog {...props} open={false} scopeLoading />,
      );
      if (resolution === "after") {
        rerender(<NewEnvGroupDialog {...props} open scopeLoading />);
        expect(screen.getByRole("status")).toHaveTextContent(
          "Loading environments and services",
        );
        expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
        expect(
          screen.getByRole("button", { name: "Create Environment Group" }),
        ).toBeDisabled();
      }
      const resolved = {
        ...props,
        environments: ENVIRONMENTS,
        serviceEnvironmentById: SERVICE_ENVIRONMENTS,
        initialEnvironmentId: "evm-qa",
      };
      rerender(
        <NewEnvGroupDialog {...resolved} open={resolution === "after"} />,
      );
      rerender(<NewEnvGroupDialog {...resolved} open />);

      expect(
        screen.getByRole("combobox", { name: "Environment" }),
      ).toHaveTextContent("qa-env");
      expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeChecked();
      expect(
        screen.queryByRole("checkbox", { name: /workspace-svc/ }),
      ).not.toBeInTheDocument();
      await user.type(screen.getByLabelText("Group name"), "first-open");
      await user.click(
        screen.getByRole("button", { name: "Create Environment Group" }),
      );
      expect(createGroup).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "first-open",
          environmentId: "evm-qa",
          serviceIds: ["srv-qa"],
        }),
      );
    },
  );

  it("keeps an edited draft through refresh and a failed retry", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    const props = {
      open: true,
      onCreated: vi.fn(),
      onRetry,
      services: SERVICES,
      environments: ENVIRONMENTS,
      serviceEnvironmentById: SERVICE_ENVIRONMENTS,
      initialEnvironmentId: "evm-qa",
      initialServiceIds: ["srv-qa"],
      scopeReady: true,
    };
    const { rerender } = render(<NewEnvGroupDialog {...props} />);
    await user.type(screen.getByLabelText("Group name"), "edited-draft");
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(
      screen.getByRole("option", { name: "Workspace (no Environment)" }),
    );
    await user.click(screen.getByRole("checkbox", { name: /workspace-svc/ }));
    await user.click(
      screen.getByRole("button", { name: "Add Environment Variable" }),
    );
    await user.type(screen.getByLabelText("Key"), "TOKEN");
    await user.type(screen.getByLabelText("Value"), "draft-value");

    rerender(<NewEnvGroupDialog {...props} scopeLoading servicesLoading />);
    expect(screen.getByLabelText("Group name")).toHaveValue("edited-draft");
    expect(
      screen.getByRole("checkbox", { name: /workspace-svc/ }),
    ).toBeChecked();
    expect(
      screen.getByRole("button", { name: "Create Environment Group" }),
    ).toBeDisabled();
    rerender(
      <NewEnvGroupDialog {...props} scopeError={new Error("timeout")} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't load the environment or services",
    );
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledOnce();
    rerender(
      <NewEnvGroupDialog
        {...props}
        serviceEnvironmentById={new Map(SERVICE_ENVIRONMENTS)}
      />,
    );
    expect(screen.getByLabelText("Value")).toHaveValue("draft-value");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "edited-draft",
        environmentId: null,
        // The Environment's service stays selected: a workspace group links
        // to it too (w8/179).
        serviceIds: expect.arrayContaining(["srv-qa", "srv-ws"]),
        envVars: [
          { key: "TOKEN", value: "draft-value", generateValue: undefined },
        ],
      }),
    );
  });

  it("never submits a selection hidden by a membership refresh", async () => {
    const user = userEvent.setup();
    const props = {
      open: true,
      onCreated: vi.fn(),
      services: SERVICES,
      environments: ENVIRONMENTS,
      initialEnvironmentId: "evm-qa",
      initialServiceIds: ["srv-qa"],
    };
    const { rerender } = render(
      <NewEnvGroupDialog
        {...props}
        serviceEnvironmentById={SERVICE_ENVIRONMENTS}
      />,
    );
    expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeChecked();
    await user.type(screen.getByLabelText("Group name"), "moved-service");
    rerender(
      <NewEnvGroupDialog
        {...props}
        serviceEnvironmentById={new Map([["srv-qa", "evm-prod"]])}
      />,
    );
    expect(
      screen.queryByRole("checkbox", { name: /qa-svc/ }),
    ).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({ environmentId: "evm-qa", serviceIds: [] }),
    );
  });

  it.each(["forbidden", "timeout"])(
    "blocks unresolved scope after %s and initializes from a successful retry",
    async (message) => {
      const user = userEvent.setup();
      const onRetry = vi.fn();
      const props = {
        open: true,
        onCreated: vi.fn(),
        onRetry,
        services: SERVICES,
        initialServiceIds: ["srv-qa"],
      };
      const { rerender } = render(
        <NewEnvGroupDialog
          {...props}
          scopeReady={false}
          scopeError={new Error(message)}
        />,
      );
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Retry before creating",
      );
      expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
      await user.click(
        screen.getByRole("button", { name: "Create Environment Group" }),
      );
      expect(createGroup).not.toHaveBeenCalled();
      await user.click(screen.getByRole("button", { name: "Try again" }));
      expect(onRetry).toHaveBeenCalledOnce();
      rerender(
        <NewEnvGroupDialog
          {...props}
          scopeReady
          environments={ENVIRONMENTS}
          serviceEnvironmentById={SERVICE_ENVIRONMENTS}
          initialEnvironmentId="evm-qa"
        />,
      );
      expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeChecked();
      expect(
        screen.getByRole("combobox", { name: "Environment" }),
      ).toHaveTextContent("qa-env");
    },
  );

  it("waits for a known workspace and the preselected service", () => {
    const props = {
      open: true,
      onCreated: vi.fn(),
      initialServiceIds: ["srv-qa"],
    };
    const { rerender } = render(
      <NewEnvGroupDialog {...props} scopeReady={false} servicesLoading />,
    );
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Create Environment Group" }),
    ).toBeDisabled();
    rerender(<NewEnvGroupDialog {...props} scopeReady servicesLoading />);
    expect(screen.getByRole("status")).toHaveTextContent(
      "Loading environments and services",
    );
    rerender(<NewEnvGroupDialog {...props} scopeReady />);
    expect(screen.getByRole("alert")).toHaveTextContent("Couldn't load");
  });

  it("reopens a controlled dialog with fresh defaults and an empty draft", async () => {
    const user = userEvent.setup();
    const props = {
      onCreated: vi.fn(),
      services: SERVICES,
      environments: ENVIRONMENTS,
      serviceEnvironmentById: SERVICE_ENVIRONMENTS,
      initialServiceIds: ["srv-qa"],
      initialEnvironmentId: "evm-qa",
    };
    const { rerender } = render(<NewEnvGroupDialog {...props} open />);
    await user.type(screen.getByLabelText("Group name"), "discard-me");
    await user.click(screen.getByRole("checkbox", { name: /qa-svc/ }));
    rerender(<NewEnvGroupDialog {...props} open={false} />);
    rerender(<NewEnvGroupDialog {...props} open />);
    expect(screen.getByLabelText("Group name")).toHaveValue("");
    expect(screen.getByRole("checkbox", { name: /qa-svc/ })).toBeChecked();
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("qa-env");
  });

  it("keeps uncontrolled Workspace creation and resets an explicit-environment draft on reopen", async () => {
    const user = userEvent.setup();
    render(
      <NewEnvGroupDialog
        onCreated={vi.fn()}
        services={SERVICES}
        environments={ENVIRONMENTS}
        serviceEnvironmentById={SERVICE_ENVIRONMENTS}
      />,
    );
    await user.click(
      screen.getByRole("button", { name: "New Environment Group" }),
    );
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "qa-env" }));
    await user.click(screen.getByRole("checkbox", { name: /qa-svc/ }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(
      screen.getByRole("button", { name: "New Environment Group" }),
    );
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Workspace");
    // The reset draft starts unselected; the Environment's service is offered
    // under Workspace scope (w8/179).
    expect(screen.getByRole("checkbox", { name: /qa-svc/ })).not.toBeChecked();
    await user.type(screen.getByLabelText("Group name"), "workspace-group");
    await user.click(screen.getByRole("checkbox", { name: /workspace-svc/ }));
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(createGroup).toHaveBeenCalledWith(
      expect.objectContaining({ environmentId: null, serviceIds: ["srv-ws"] }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("says an Environment has no services rather than pretending none exist", async () => {
    const user = userEvent.setup();
    renderScoped();

    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "prod-env" }));

    expect(
      screen.getByText(/No services live in this Environment/),
    ).toBeTruthy();
  });
  // w4/544: each row's controls are named by their row, as Remove is, so two
  // variables don't read "Key, Value, Generate" twice; visible labels stay.
  it("names each variable and secret file control by its row", async () => {
    const user = userEvent.setup();
    render(<NewEnvGroupDialog open onCreated={vi.fn()} services={[]} />);
    const addVariable = screen.getByRole("button", {
      name: "Add Environment Variable",
    });
    await user.click(addVariable);
    await user.click(addVariable);
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    expect(screen.getByRole("textbox", { name: "Variable 2 key" })).toBe(
      screen.getAllByLabelText("Key")[1],
    );
    expect(
      screen.getByRole("textbox", { name: "Variable 2 value" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Generate value for variable 2" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Remove variable 2" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "File name for secret file 1" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("textbox", { name: "Secret file 1 contents" }),
    ).toBeInTheDocument();
  });
});
