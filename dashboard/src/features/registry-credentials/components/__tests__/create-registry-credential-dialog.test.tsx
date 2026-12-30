import { describe, it, expect, vi, beforeEach, beforeAll } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CreateRegistryCredentialDialog } from "@/features/registry-credentials/components/create-registry-credential-dialog";
import { press } from "@/test/press";

// Radix Select uses the Pointer Capture API and scrollIntoView jsdom lacks.
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

const create = vi.fn();
vi.mock(
  "@/features/registry-credentials/hooks/use-create-registry-credential",
  () => ({
    useCreateRegistryCredential: () => ({ create, busy: false }),
  }),
);

beforeEach(() => {
  create.mockReset();
});

type User = ReturnType<typeof userEvent.setup>;

async function openDialog(onCreated = vi.fn()) {
  const user = userEvent.setup();
  render(<CreateRegistryCredentialDialog onCreated={onCreated} />);
  await user.click(screen.getByRole("button", { name: "Add credential" }));
  const dialog = await screen.findByRole("dialog");
  return { user, dialog, onCreated };
}

async function chooseRegistry(user: User, dialog: HTMLElement, label: string) {
  await user.click(within(dialog).getByRole("combobox", { name: "Registry" }));
  await user.click(await screen.findByRole("option", { name: label }));
}

async function fill(user: User, input: HTMLElement, value: string) {
  await user.clear(input);
  await user.click(input);
  await user.paste(value);
  return input;
}

/** Name, the registry, Username and token: what every create needs. */
async function fillRequired(
  user: User,
  dialog: HTMLElement,
  registry = "GitHub",
) {
  await fill(user, within(dialog).getByLabelText("Name"), "Private GHCR");
  await chooseRegistry(user, dialog, registry);
  await fill(user, within(dialog).getByLabelText("Username"), "alice");
  await fill(
    user,
    within(dialog).getByLabelText(/^Personal Access Token/),
    "hunter2",
  );
}

describe("CreateRegistryCredentialDialog (w4/m670: Render's Add Credential)", () => {
  it("asks for Name, Registry, Username and Personal Access Token in Render's order", async () => {
    const { dialog } = await openDialog();
    expect(within(dialog).getByRole("heading")).toHaveTextContent(
      "Add Credential",
    );
    const labels = within(dialog)
      .getAllByText(/^(Name|Registry|Username|Personal Access Token)$/)
      .map((el) => el.textContent);
    expect(labels).toEqual([
      "Name",
      "Registry",
      "Username",
      "Personal Access Token",
    ]);
    expect(within(dialog).getByLabelText("Name")).toHaveAttribute(
      "placeholder",
      "My credential",
    );
    // The help link goes to bex's page on private registries.
    expect(
      within(dialog).getByRole("link", { name: "registry credentials" }),
    ).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/docker-deploys#use-a-private-registry",
    );
  });

  it("offers Render's five registries, in its order and with its labels", async () => {
    const { user, dialog } = await openDialog();
    await user.click(
      within(dialog).getByRole("combobox", { name: "Registry" }),
    );
    expect(
      (await screen.findAllByRole("option")).map((o) => o.textContent),
    ).toEqual(["GitHub", "GitLab", "Docker", "Google Artifact", "AWS ECR"]);
  });

  it.each([
    ["GitHub", "GITHUB"],
    ["GitLab", "GITLAB"],
    ["Docker", "DOCKER"],
    ["Google Artifact", "GOOGLE_ARTIFACT"],
    ["AWS ECR", "AWS_ECR"],
  ])(
    // Render's four fields for every registry: no host (w27/m1136).
    "sends %s as registry %s from Render's four fields, and hands the new id over",
    async (label, registry) => {
      create.mockResolvedValue("rgc-new");
      const { user, dialog, onCreated } = await openDialog();
      await fillRequired(user, dialog, label);
      expect(
        within(dialog)
          .getAllByLabelText(/./, { selector: "input, [role=combobox]" })
          .map((field) => field.id),
      ).toEqual(["rc-name", "rc-registry", "rc-username", "rc-auth-token"]);
      await user.click(
        within(dialog).getByRole("button", { name: "Add Credential" }),
      );

      expect(create).toHaveBeenCalledWith({
        registry,
        username: "alice",
        authToken: "hunter2",
        name: "Private GHCR",
      });
      expect(onCreated).toHaveBeenCalledWith("rgc-new");
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    },
  );

  it("shows Render's help for the chosen registry, its token page prefilled with the name", async () => {
    const { user, dialog } = await openDialog();
    await fill(user, within(dialog).getByLabelText("Name"), "ci pull");
    await chooseRegistry(user, dialog, "GitHub");
    expect(dialog).toHaveTextContent(
      "You’ll need to create a personal access token with the required read:packages permission in GitHub Settings > Developer Settings.",
    );
    expect(
      within(dialog).getByRole("link", { name: "GitHub" }),
    ).toHaveAttribute(
      "href",
      "https://github.com/settings/tokens/new?description=ci+pull&scopes=read%3Apackages",
    );

    await chooseRegistry(user, dialog, "AWS ECR");
    expect(dialog).toHaveTextContent(
      "The Username is the AWS Account ID that owns the ECR repository.",
    );
    expect(
      within(dialog).getByRole("link", { name: "the AWS documentation" }),
    ).toBeInTheDocument();
  });

  it("labels Docker's secret Personal Access Token or Password", async () => {
    const { user, dialog } = await openDialog();
    await chooseRegistry(user, dialog, "Docker");
    expect(
      within(dialog).getByLabelText("Personal Access Token or Password"),
    ).toBeInTheDocument();
  });

  it("holds Add Credential until Name, Registry, Username and token are filled", async () => {
    const { user, dialog } = await openDialog();
    const add = within(dialog).getByRole("button", { name: "Add Credential" });
    expect(add).toBeDisabled();

    await fill(user, within(dialog).getByLabelText("Username"), "alice");
    await fill(
      user,
      within(dialog).getByLabelText("Personal Access Token"),
      "hunter2",
    );
    expect(add).toBeDisabled(); // no name, no registry
    await chooseRegistry(user, dialog, "GitHub");
    expect(add).toBeDisabled(); // Render requires the name
    await fill(user, within(dialog).getByLabelText("Name"), "Private GHCR");
    expect(add).toBeEnabled();
    expect(create).not.toHaveBeenCalled();
  });

  // w21/035, w21/036: the name is a label held to 100 characters.
  it("stops the name at 100 characters and refuses a longer paste inline", async () => {
    const { user, dialog } = await openDialog();
    await fillRequired(user, dialog);
    const name = within(dialog).getByLabelText("Name");
    expect(name).toHaveAttribute("maxlength", "100");
    name.removeAttribute("maxlength"); // the field caps typing; exercise the check
    await fill(user, name, "a".repeat(101));
    expect(
      within(dialog).getByRole("button", { name: "Add Credential" }),
    ).toBeDisabled();
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "up to 100 characters",
    );
  });

  it("a create failure keeps the dialog open with the entered values intact", async () => {
    create.mockResolvedValue(null);
    const { user, dialog, onCreated } = await openDialog();
    await fillRequired(user, dialog);
    await user.click(
      within(dialog).getByRole("button", { name: "Add Credential" }),
    );

    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Name")).toHaveValue("Private GHCR");
    expect(onCreated).not.toHaveBeenCalled();
  });

  it("resets the form when cancelled and reopened", async () => {
    const { user, dialog } = await openDialog();
    await fillRequired(user, dialog);
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    await user.click(screen.getByRole("button", { name: "Add credential" }));
    const reopened = await screen.findByRole("dialog");
    expect(within(reopened).getByLabelText("Name")).toHaveValue("");
    expect(
      within(reopened).getByRole("combobox", { name: "Registry" }),
    ).toHaveTextContent("Select a registry");
  });

  it("controlled, it renders no trigger of its own and reports closing", async () => {
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    render(
      <CreateRegistryCredentialDialog
        open
        onOpenChange={onOpenChange}
        onCreated={vi.fn()}
      />,
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      screen.queryByRole("button", { name: "Add credential" }),
    ).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  // w3-routine/344: Enter in every field is a press of Add Credential.
  describe("by Enter", () => {
    const FIELDS = ["Name", "Username", "Personal Access Token"];

    it.each(FIELDS)("adds the credential once from %s", async (field) => {
      create.mockResolvedValue("rgc-new");
      const { user, dialog } = await openDialog();
      await fillRequired(user, dialog);
      await user.type(within(dialog).getByLabelText(field), "{Enter}");
      expect(create).toHaveBeenCalledExactlyOnceWith({
        registry: "GITHUB",
        username: "alice",
        authToken: "hunter2",
        name: "Private GHCR",
      });
      expect(dialog).not.toBeInTheDocument();
    });

    it("adds nothing while Add Credential is off, nor from Cancel", async () => {
      const { user, dialog } = await openDialog();
      await fillRequired(user, dialog);
      await user.clear(within(dialog).getByLabelText("Name"));
      for (const field of FIELDS) {
        await user.type(within(dialog).getByLabelText(field), "{Enter}");
      }
      await user.type(within(dialog).getByLabelText("Name"), "Private GHCR");
      await press(user, within(dialog).getByRole("button", { name: "Cancel" }));
      expect(dialog).not.toBeInTheDocument();
      expect(create).not.toHaveBeenCalled();
    });
  });

  // w21/053: what the server refuses is marked in the field and holds Add.
  describe("field rules (w21/053)", () => {
    it("marks a username with a tab and a 300-byte username", async () => {
      const { user, dialog } = await openDialog();
      await fillRequired(user, dialog);
      const add = within(dialog).getByRole("button", {
        name: "Add Credential",
      });
      const username = await fill(
        user,
        within(dialog).getByLabelText("Username"),
        "qa\tuser",
      );
      expect(username).toHaveAttribute("aria-invalid", "true");
      expect(username).toHaveAccessibleDescription(
        "Must not contain control characters",
      );
      expect(add).toBeDisabled();

      await fill(user, username, "u".repeat(300));
      expect(username).toHaveAccessibleDescription("At most 253 bytes");
      expect(add).toBeDisabled();
      await fill(user, username, "alice");
      expect(add).toBeEnabled();
    });
  });
});
