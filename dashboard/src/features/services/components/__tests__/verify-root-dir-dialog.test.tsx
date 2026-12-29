import { describe, it, expect, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { VerifyRootDirDialog } from "@/features/services/components/verify-root-dir-dialog";

describe("VerifyRootDirDialog Docker required fields (w35/m1117)", () => {
  it.each([
    ["docker-service", "rootDir-modal-content"],
    ["build-source-docker", "artifactSourceRootDir-modal-content"],
  ] as const)(
    "prefills ./Dockerfile and . and requires non-blank Docker paths for %s",
    async (kind, contentTestId) => {
      const user = userEvent.setup();
      const onSubmit = vi.fn();

      render(
        <VerifyRootDirDialog
          open
          onOpenChange={vi.fn()}
          kind={kind}
          contentTestId={contentTestId}
          initial={{ rootDir: "services/api" }}
          onSubmit={onSubmit}
        />,
      );

      const dialog = screen.getByRole("dialog", { name: "Verify Settings" });
      expect(within(dialog).getByTestId(contentTestId)).toBeInTheDocument();

      const dfInput = within(dialog).getByLabelText("Dockerfile Path");
      const ctxInput = within(dialog).getByLabelText(
        "Docker Build Context Directory",
      );
      const submit = within(dialog).getByRole("button", {
        name: "Update Fields",
      });

      expect(dfInput).toHaveValue("./Dockerfile");
      expect(ctxInput).toHaveValue(".");
      expect(submit).toBeEnabled();

      // Neither Docker path is marked Optional; only Root Directory (and Docker Command on services) is.
      const optionalBadges = within(dialog).getAllByText("Optional");
      expect(optionalBadges).toHaveLength(kind === "docker-service" ? 2 : 1);

      // Clearing Dockerfile Path to blank/whitespace blocks submission.
      await user.clear(dfInput);
      await user.type(dfInput, "   ");
      expect(dfInput).toHaveAttribute("aria-invalid", "true");
      expect(dfInput).toHaveAccessibleDescription("Cannot be blank");
      expect(submit).toBeDisabled();

      await user.clear(dfInput);
      await user.type(dfInput, "deploy/Dockerfile.prod");
      expect(dfInput).not.toHaveAttribute("aria-invalid");
      expect(submit).toBeEnabled();

      // Clearing Docker Build Context Directory to blank/whitespace blocks submission.
      await user.clear(ctxInput);
      await user.type(ctxInput, "  ");
      expect(ctxInput).toHaveAttribute("aria-invalid", "true");
      expect(ctxInput).toHaveAccessibleDescription("Cannot be blank");
      expect(submit).toBeDisabled();

      await user.clear(ctxInput);
      await user.type(ctxInput, "deploy");
      expect(ctxInput).not.toHaveAttribute("aria-invalid");
      expect(submit).toBeEnabled();

      await user.click(submit);
      expect(onSubmit).toHaveBeenCalledTimes(1);
      expect(onSubmit).toHaveBeenCalledWith({
        rootDir: "services/api",
        buildCommand: "",
        startCommand: "",
        publishPath: "",
        dockerfilePath: "deploy/Dockerfile.prod",
        dockerContext: "deploy",
        dockerCommand: "",
      });
    },
  );

  it("preserves explicit GraphQL dockerfilePath and dockerContext values", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();

    render(
      <VerifyRootDirDialog
        open
        onOpenChange={vi.fn()}
        kind="docker-service"
        initial={{
          rootDir: "api",
          dockerfilePath: "docker/Dockerfile.api",
          dockerContext: "docker",
          dockerCommand: "./serve",
        }}
        onSubmit={onSubmit}
      />,
    );

    const dialog = screen.getByRole("dialog", { name: "Verify Settings" });
    expect(within(dialog).getByLabelText("Dockerfile Path")).toHaveValue(
      "docker/Dockerfile.api",
    );
    expect(
      within(dialog).getByLabelText("Docker Build Context Directory"),
    ).toHaveValue("docker");
    expect(within(dialog).getByLabelText("Docker Command")).toHaveValue(
      "./serve",
    );

    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );
    expect(onSubmit).toHaveBeenCalledWith({
      rootDir: "api",
      buildCommand: "",
      startCommand: "",
      publishPath: "",
      dockerfilePath: "docker/Dockerfile.api",
      dockerContext: "docker",
      dockerCommand: "./serve",
    });
  });
});

describe("VerifyRootDirDialog commands of several lines (w3-routine/304)", () => {
  it.each([
    ["native-service", "Build Command", "buildCommand"],
    ["native-service", "Start Command", "startCommand"],
    ["native-cron", "Command", "startCommand"],
    ["docker-service", "Docker Command", "dockerCommand"],
    ["build-source-native", "Build Command", "buildCommand"],
  ] as const)(
    "%s: an edited %s keeps its line breaks, and Enter submits",
    async (kind, label, key) => {
      const user = userEvent.setup();
      const onSubmit = vi.fn();
      render(
        <VerifyRootDirDialog
          open
          onOpenChange={vi.fn()}
          kind={kind}
          initial={{
            buildCommand: "npm ci",
            startCommand: "npm start",
            [key]: "cd app\nnpm start",
          }}
          onSubmit={onSubmit}
        />,
      );
      const field = screen.getByRole("textbox", { name: label });
      expect(field).toHaveValue("cd app\nnpm start");
      await user.type(field, "s{Enter}");
      expect(onSubmit).toHaveBeenCalledTimes(1);
      expect(onSubmit.mock.calls[0][0][key]).toBe("cd app\nnpm starts");
    },
  );

  it("does not submit a blank required command on Enter", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(
      <VerifyRootDirDialog
        open
        onOpenChange={vi.fn()}
        kind="native-service"
        initial={{ buildCommand: "npm ci", startCommand: "npm start" }}
        onSubmit={onSubmit}
      />,
    );
    const field = screen.getByRole("textbox", { name: "Start Command" });
    await user.clear(field);
    await user.type(field, "{Enter}");
    expect(field).toHaveValue("");
    expect(onSubmit).not.toHaveBeenCalled();
  });
});
