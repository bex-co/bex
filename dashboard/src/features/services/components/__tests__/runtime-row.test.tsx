import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { RuntimeRow } from "@/features/services/components/runtime-row";

// Stub the mutation hook so tests don't need an Apollo context.
const mockSetRuntime = vi.fn().mockResolvedValue(true);
vi.mock("@/features/services/hooks/use-runtime", () => ({
  useRuntime: () => ({ setRuntime: mockSetRuntime, saving: false }),
}));

function picker() {
  return screen.getByRole("combobox", { name: "Runtime" });
}

describe("RuntimeRow", () => {
  beforeEach(() => {
    mockSetRuntime.mockClear();
  });

  it("shows the current runtime and the rebuild note", () => {
    render(<RuntimeRow serviceId="web" runtime="node" builder="native" />);
    expect(picker()).toHaveTextContent("Node");
    expect(
      screen.getByText(
        "Changing the runtime rebuilds and redeploys the service. Native runtimes use the Build Command and Start Command below.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save runtime" })).toBeDisabled();
  });

  it("offers Render's runtimes in Render's order", async () => {
    const user = userEvent.setup();
    render(<RuntimeRow serviceId="web" runtime="node" builder="native" />);
    await user.click(picker());
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
      "Docker",
      "Elixir",
      "Go",
      "Node",
      "Python 3",
      "Ruby",
      "Rust",
    ]);
  });

  it("reads a legacy Dockerfile build with no runtime as Docker", () => {
    render(<RuntimeRow serviceId="web" runtime="" builder="dockerfile" />);
    expect(picker()).toHaveTextContent("Docker");
  });

  it("calls setRuntime with the selected runtime only after confirming", async () => {
    const user = userEvent.setup();
    render(<RuntimeRow serviceId="web" runtime="docker" builder="docker" />);

    await user.click(picker());
    await user.click(screen.getByRole("option", { name: "Python 3" }));
    const save = screen.getByRole("button", { name: "Save runtime" });
    expect(save).toBeEnabled();

    await user.click(save);
    // The confirmation appears first; nothing is saved yet.
    expect(mockSetRuntime).not.toHaveBeenCalled();
    expect(
      screen.getByRole("heading", {
        name: "Change the runtime to Python 3?",
      }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Change runtime" }));
    expect(mockSetRuntime).toHaveBeenCalledWith("web", "python", {
      buildCommand: "pip install -r requirements.txt",
      startCommand: "gunicorn app:app",
    });
  });

  // w33/028: Render's runtime change asks for the build and start commands
  // unless the new runtime is Docker, so a Docker service with no Docker
  // Command can move to a native runtime from Settings.
  it("asks a native runtime's build and start commands, prefilled with its defaults", async () => {
    const user = userEvent.setup();
    render(
      <RuntimeRow serviceId="web" runtime="docker" builder="dockerfile" />,
    );

    await user.click(picker());
    await user.click(screen.getByRole("option", { name: "Node" }));
    await user.click(screen.getByRole("button", { name: "Save runtime" }));

    const build = screen.getByRole("textbox", { name: "Build Command" });
    const start = screen.getByRole("textbox", { name: "Start Command" });
    expect(build).toHaveValue("npm install");
    expect(start).toHaveValue("npm start");
    await user.clear(start);
    await user.type(start, "node server.js");
    await user.click(screen.getByRole("button", { name: "Change runtime" }));

    expect(mockSetRuntime).toHaveBeenCalledWith("web", "node", {
      buildCommand: "npm install",
      startCommand: "node server.js",
    });
  });

  it("requires both commands, as Render's dialog does", async () => {
    const user = userEvent.setup();
    render(
      <RuntimeRow serviceId="web" runtime="docker" builder="dockerfile" />,
    );

    await user.click(picker());
    await user.click(screen.getByRole("option", { name: "Go" }));
    await user.click(screen.getByRole("button", { name: "Save runtime" }));
    const change = screen.getByRole("button", { name: "Change runtime" });
    expect(change).toBeEnabled();

    for (const name of ["Start Command", "Build Command"]) {
      const field = screen.getByRole("textbox", { name });
      const value = (field as HTMLInputElement).value;
      await user.clear(field);
      expect(change).toBeDisabled();
      expect(field).toHaveAttribute("aria-invalid", "true");
      expect(field).toHaveAccessibleDescription("Cannot be blank");
      await user.type(field, value);
      expect(change).toBeEnabled();
    }
  });

  it("asks for no commands on a switch to Docker", async () => {
    const user = userEvent.setup();
    render(<RuntimeRow serviceId="web" runtime="node" builder="native" />);

    await user.click(picker());
    await user.click(screen.getByRole("option", { name: "Docker" }));
    await user.click(screen.getByRole("button", { name: "Save runtime" }));

    expect(screen.queryByRole("textbox")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Change runtime" }));
    expect(mockSetRuntime).toHaveBeenCalledWith("web", "docker", undefined);
  });

  it("asks a cron job for its Command, as its Settings name it", async () => {
    const user = userEvent.setup();
    render(
      <RuntimeRow serviceId="job" runtime="docker" builder="dockerfile" cron />,
    );

    await user.click(picker());
    await user.click(screen.getByRole("option", { name: "Ruby" }));
    await user.click(screen.getByRole("button", { name: "Save runtime" }));
    expect(screen.getByRole("textbox", { name: "Command" })).toHaveValue(
      "bundle exec puma",
    );
    await user.click(screen.getByRole("button", { name: "Change runtime" }));
    expect(mockSetRuntime).toHaveBeenCalledWith("job", "ruby", {
      buildCommand: "bundle install",
      startCommand: "bundle exec puma",
    });
  });

  it("saves nothing when the confirmation is cancelled", async () => {
    const user = userEvent.setup();
    render(<RuntimeRow serviceId="web" runtime="docker" builder="docker" />);

    await user.click(picker());
    await user.click(screen.getByRole("option", { name: "Go" }));
    await user.click(screen.getByRole("button", { name: "Save runtime" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(mockSetRuntime).not.toHaveBeenCalled();
  });
});
