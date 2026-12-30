import { describe, it, expect, vi, beforeEach, beforeAll } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EditRegistryCredentialDialog } from "@/features/registry-credentials/components/edit-registry-credential-dialog";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

// Radix Dialog uses the Pointer Capture API jsdom doesn't implement.
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

const detail = {
  credential: null as RegistryCredentialView | null,
  loading: false,
  error: false,
};
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credential",
  () => ({
    useRegistryCredential: () => detail,
  }),
);

const update = vi.fn();
vi.mock(
  "@/features/registry-credentials/hooks/use-update-registry-credential",
  () => ({
    useUpdateRegistryCredential: () => ({ update, busy: false }),
  }),
);

const entry: RegistryCredentialView = {
  id: "rgc-1",
  name: "GHCR prod",
  registry: "GITHUB",
  host: "ghcr.io",
  username: "alice",
  expiresAt: null,
  status: "active",
  createdByEmail: null,
  createdAt: null,
  updatedAt: null,
};

const onOpenChange = vi.fn();

beforeEach(() => {
  detail.credential = {
    ...entry,
    name: "GHCR prod (detail)",
    username: "alice-detail",
  };
  detail.loading = false;
  detail.error = false;
  update.mockReset();
  update.mockResolvedValue(true);
  onOpenChange.mockReset();
});

// The row's overflow menu opens it (w1/222), so the test opens it the same way:
// by its controlled `open`.
async function openDialog() {
  const user = userEvent.setup();
  render(
    <EditRegistryCredentialDialog
      entry={entry}
      open
      onOpenChange={onOpenChange}
    />,
  );
  return user;
}

describe("EditRegistryCredentialDialog", () => {
  it("prefills the editable fields from the detail read and shows the registry read-only", async () => {
    await openDialog();
    // Seeded from the registryCredential detail read, not the list row.
    expect(screen.getByDisplayValue("alice-detail")).toBeInTheDocument();
    expect(screen.getByDisplayValue("GHCR prod (detail)")).toBeInTheDocument();
    // w4/m670: Render's Update Credential order, the registry read-only.
    const registry = screen.getByLabelText("Registry");
    expect(registry).toHaveValue("GitHub (ghcr.io)");
    expect(registry).toBeDisabled();
    expect(
      screen
        .getAllByText(/^(Name|Registry|Username|Personal Access Token)$/)
        .map((el) => el.textContent),
    ).toEqual(["Name", "Registry", "Username", "Personal Access Token"]);
  });

  // w27/m1136: no empty parentheses for a credential without a host.
  it("shows the registry alone when the credential names no host", async () => {
    detail.credential = { ...entry, registry: "AWS_ECR", host: "" };
    await openDialog();
    expect(screen.getByLabelText("Registry")).toHaveValue("AWS ECR");
  });

  // A credential created through the API for any other host still opens and
  // saves here (w2/m14); the dialog offers Render's five registries only.
  it("opens a self-hosted registry's credential with its host and saves it", async () => {
    detail.credential = {
      ...entry,
      registry: null,
      host: "registry.example.com:5000",
      name: "Self-hosted",
      username: "robot",
    };
    const user = await openDialog();
    expect(screen.getByLabelText("Registry")).toHaveValue(
      "registry.example.com:5000",
    );
    const username = screen.getByDisplayValue("robot");
    await user.clear(username);
    await user.type(username, "robot2");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(update).toHaveBeenCalledWith({
      id: "rgc-1",
      name: "Self-hosted",
      username: "robot2",
      authToken: undefined,
    });
  });

  it("labels a Docker credential's secret Personal Access Token or Password", async () => {
    detail.credential = { ...entry, registry: "DOCKER", host: "docker.io" };
    await openDialog();
    expect(
      screen.getByLabelText("Personal Access Token or Password"),
    ).toBeInTheDocument();
  });

  it("refuses an over-long or blank name inline (w21/036)", async () => {
    const user = await openDialog();
    const name = screen.getByDisplayValue("GHCR prod (detail)");
    name.removeAttribute("maxlength");
    const save = screen.getByRole("button", { name: "Save changes" });
    await user.clear(name);
    expect(save).toBeDisabled();
    await user.click(name);
    await user.paste("a".repeat(101));
    expect(save).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent("up to 100 characters");
  });

  // w21/053: the username and token the server refuses are marked in place and
  // hold Save before any request (the host is immutable).
  it("marks a username over 253 bytes or with a control character and holds Save", async () => {
    const user = await openDialog();
    const username = screen.getByDisplayValue("alice-detail");
    const save = screen.getByRole("button", { name: "Save changes" });
    await user.clear(username);
    await user.click(username);
    await user.paste("u".repeat(300));
    expect(username).toHaveAttribute("aria-invalid", "true");
    expect(username).toHaveAccessibleDescription("At most 253 bytes");
    expect(save).toBeDisabled();

    await user.clear(username);
    await user.click(username);
    await user.paste("qa\tuser");
    expect(username).toHaveAccessibleDescription(
      "Must not contain control characters",
    );
    expect(save).toBeDisabled();
    expect(update).not.toHaveBeenCalled();

    await user.clear(username);
    await user.type(username, "alice");
    expect(username).not.toHaveAttribute("aria-invalid", "true");
    expect(save).toBeEnabled();
  });

  it("stops the name at 100 characters (w21/035)", async () => {
    await openDialog();
    expect(screen.getByDisplayValue("GHCR prod (detail)")).toHaveAttribute(
      "maxlength",
      "100",
    );
  });

  it("keeps the stored token when the token field is left blank, and closes once saved", async () => {
    const user = await openDialog();
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(update).toHaveBeenCalledWith({
      id: "rgc-1",
      name: "GHCR prod (detail)",
      username: "alice-detail",
      authToken: undefined,
    });
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  // w3-routine/344
  it.each(["Name", "Username", "Personal Access Token"])(
    "saves once by Enter in %s",
    async (field) => {
      const user = await openDialog();
      await user.type(screen.getByLabelText(field), "{Enter}");
      expect(update).toHaveBeenCalledExactlyOnceWith(
        expect.objectContaining({ id: "rgc-1", username: "alice-detail" }),
      );
    },
  );

  it("stays open when the save fails", async () => {
    update.mockResolvedValue(false);
    const user = await openDialog();
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(update).toHaveBeenCalled();
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it("rotates the token when a new value is entered", async () => {
    const user = await openDialog();
    await user.type(
      screen.getByPlaceholderText("Leave blank to keep the current token"),
      "ghp_rotated",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(update).toHaveBeenCalledWith(
      expect.objectContaining({ id: "rgc-1", authToken: "ghp_rotated" }),
    );
  });
});
