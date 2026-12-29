import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HealthCheckPathRow } from "@/features/services/components/health-check-path-row";

const setHealthCheckPath = vi.fn(async () => true);

vi.mock("@/features/services/hooks/use-health-check-path", () => ({
  useHealthCheckPath: () => ({ setHealthCheckPath, busy: false }),
}));

beforeEach(() => {
  setHealthCheckPath.mockClear();
  setHealthCheckPath.mockResolvedValue(true);
});

describe("HealthCheckPathRow", () => {
  it("persists an explicit path unchanged", async () => {
    const user = userEvent.setup();
    render(<HealthCheckPathRow serviceId="web" healthCheckPath="/healthz" />);

    await user.click(
      screen.getByRole("button", { name: "Edit Health Check Path" }),
    );
    const input = screen.getByRole("textbox", { name: "Health Check Path" });
    await user.clear(input);
    await user.type(input, "/ready");
    await user.click(screen.getByRole("button", { name: /save changes/i }));

    // The save starts a deploy, so it confirms first (w4/616).
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText("Change the Health Check Path to /ready?"),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(/The service redeploys with the new setting/),
    ).toBeInTheDocument();
    expect(setHealthCheckPath).not.toHaveBeenCalled();
    await user.click(
      within(dialog).getByRole("button", { name: /save changes/i }),
    );

    expect(setHealthCheckPath).toHaveBeenCalledWith("web", "/ready");
  });

  // The regression this row shipped with: it coerced an empty draft to "/"
  // before calling the mutation, so clearing the field was impossible from the
  // dashboard and the TCP check — the platform default since w7/m80, and the
  // only mode that works for a service whose "/" is a 404 — was unreachable
  // here even once the API supported it.
  it("clears the path instead of coercing it back to /", async () => {
    const user = userEvent.setup();
    render(<HealthCheckPathRow serviceId="web" healthCheckPath="/healthz" />);

    await user.click(
      screen.getByRole("button", { name: "Edit Health Check Path" }),
    );
    await user.clear(
      screen.getByRole("textbox", { name: "Health Check Path" }),
    );
    await user.click(screen.getByRole("button", { name: /save changes/i }));
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText("Change the Health Check Path to a TCP check?"),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: /save changes/i }),
    );

    expect(setHealthCheckPath).toHaveBeenCalledWith("web", "");
  });

  it("saves nothing when the deploy confirmation is canceled (w4/616)", async () => {
    const user = userEvent.setup();
    render(
      <HealthCheckPathRow
        serviceId="web"
        healthCheckPath="/healthz"
        live={false}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit Health Check Path" }),
    );
    const input = screen.getByRole("textbox", { name: "Health Check Path" });
    await user.clear(input);
    await user.type(input, "/ready");
    await user.click(screen.getByRole("button", { name: /save changes/i }));
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText(/Nothing is serving yet/),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(setHealthCheckPath).not.toHaveBeenCalled();
  });

  it("renders an absent path as empty rather than as /", () => {
    render(<HealthCheckPathRow serviceId="web" healthCheckPath={null} />);

    expect(
      screen.getByRole("textbox", { name: "Health Check Path" }),
    ).toHaveValue("");
  });

  // w21/045: the server refuses a non-empty path with no leading /, so the row
  // marks it and holds Save instead of toasting after the round trip.
  it("marks a path with no leading / and holds Save", async () => {
    const user = userEvent.setup();
    render(<HealthCheckPathRow serviceId="web" healthCheckPath="/healthz" />);

    await user.click(
      screen.getByRole("button", { name: "Edit Health Check Path" }),
    );
    const input = screen.getByRole("textbox", { name: "Health Check Path" });
    await user.clear(input);
    await user.type(input, "healthz");

    expect(input).toHaveAttribute("aria-invalid", "true");
    // After the row's help (w22/170).
    expect(input).toHaveAccessibleDescription(
      expect.stringContaining(
        "Must start with /, or be empty for a port-only check",
      ),
    );
    expect(
      screen.getByRole("button", { name: /save changes/i }),
    ).toBeDisabled();
    expect(setHealthCheckPath).not.toHaveBeenCalled();
  });

  // w3-routine/302: this path used to pass the row, open the redeploy dialog and
  // come back as a toast naming the wire field.
  it("marks a path with a space as it is typed and opens no dialog", async () => {
    const user = userEvent.setup();
    render(<HealthCheckPathRow serviceId="web" healthCheckPath="/healthz" />);

    await user.click(
      screen.getByRole("button", { name: "Edit Health Check Path" }),
    );
    const input = screen.getByRole("textbox", { name: "Health Check Path" });
    await user.clear(input);
    await user.type(input, "/a ");
    // A trailing space is trimmed on save, so it is not an error yet.
    expect(input).not.toHaveAttribute("aria-invalid");
    await user.type(input, "b");

    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription(
      expect.stringContaining("Must not contain a space: write it as %20"),
    );
    const save = screen.getByRole("button", { name: /save changes/i });
    expect(save).toBeDisabled();
    await user.type(input, "{Enter}");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(setHealthCheckPath).not.toHaveBeenCalled();
  });

  it("saves the trimmed path, and treats added surrounding space as no change", async () => {
    const user = userEvent.setup();
    render(<HealthCheckPathRow serviceId="web" healthCheckPath="/healthz" />);

    await user.click(
      screen.getByRole("button", { name: "Edit Health Check Path" }),
    );
    const input = screen.getByRole("textbox", { name: "Health Check Path" });
    await user.type(input, "  ");
    const save = screen.getByRole("button", { name: /save changes/i });
    expect(save).toBeDisabled();

    await user.clear(input);
    await user.type(input, " /ready ");
    await user.click(save);
    const dialog = screen.getByRole("alertdialog");
    expect(
      within(dialog).getByText("Change the Health Check Path to /ready?"),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: /save changes/i }),
    );
    expect(setHealthCheckPath).toHaveBeenCalledWith("web", "/ready");
  });
});
