import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DisplayNameRow } from "@/features/services/components/display-name-row";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

const setDisplayName = vi.fn(async () => true);

vi.mock("@/features/services/hooks/use-display-name", () => ({
  useDisplayName: () => ({ setDisplayName, busy: false }),
}));

beforeEach(() => {
  setDisplayName.mockClear();
  setDisplayName.mockResolvedValue(true);
});

describe("DisplayNameRow", () => {
  it("falls back to the service name, never the id, when no display name is set (w5/m48)", () => {
    render(<DisplayNameRow serviceId="srv-stable-id" name="docs-site" />);

    // Render prefills its Name field with the service name (in a disabled
    // input); the opaque id stays in the hint only.
    const input = screen.getByRole("textbox", { name: "Service Name" });
    expect(input).toHaveValue("docs-site");
    expect(input).toBeDisabled();
    expect(input).not.toHaveValue("srv-stable-id");
    expect(
      screen.getByText(
        "The service ID remains srv-stable-id; URLs and infrastructure do not change.",
      ),
    ).toBeInTheDocument();
  });

  it("falls back to the immutable id only while the name is unknown", () => {
    render(<DisplayNameRow serviceId="stable-id" />);

    expect(screen.getByRole("textbox", { name: "Service Name" })).toHaveValue(
      "stable-id",
    );
    expect(
      screen.getByText(
        "The service ID remains stable-id; URLs and infrastructure do not change.",
      ),
    ).toBeInTheDocument();
  });

  it("refuses an empty name in the row, before the server does (w34-routine/599), and no other", async () => {
    const user = userEvent.setup();
    render(<DisplayNameRow serviceId="srv-1" name="docs-site" />);
    await user.click(screen.getByRole("button", { name: "Edit service name" }));
    const input = screen.getByRole("textbox", { name: "Service Name" });
    await user.clear(input);

    expect(screen.getByText("Enter a name.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    await user.keyboard("{Enter}");
    expect(setDisplayName).not.toHaveBeenCalled();

    await user.click(input);
    await user.paste("a".repeat(101));
    await user.keyboard("{Enter}");
    expect(setDisplayName).toHaveBeenCalledWith("srv-1", "a".repeat(101));
  });

  it("saves the name as typed without changing the service id (w6/465)", async () => {
    const user = userEvent.setup();
    render(<DisplayNameRow serviceId="stable-id" />);

    await user.click(screen.getByRole("button", { name: "Edit service name" }));
    const input = screen.getByRole("textbox", { name: "Service Name" });
    await user.clear(input);
    await user.type(input, "  Customer API  ");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(setDisplayName).toHaveBeenCalledWith(
      "stable-id",
      "  Customer API  ",
    );
  });

  it("edits a name of spaces as it is stored (w6/465)", async () => {
    const user = userEvent.setup();
    render(<DisplayNameRow serviceId="stable-id" name=" " />);
    const input = screen.getByRole("textbox", { name: "Service Name" });
    expect(input).toHaveValue(" ");
    await user.click(screen.getByRole("button", { name: "Edit service name" }));
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    await user.type(input, "x");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(setDisplayName).toHaveBeenCalledWith("stable-id", " x");
  });
});

// A rename is a service setting: can_create, as Render's role table gives a
// Contributor no "Modify service configuration" (w9/m619).
describe("DisplayNameRow role gating (w9/m619)", () => {
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("holds the rename for a contributor with the role's reason", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    render(<DisplayNameRow serviceId="srv-1" name="API" />);
    expect(
      screen.queryByRole("button", { name: "Edit service name" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText(CREATE_REASON)).toBeInTheDocument();
  });

  it("offers the rename to a developer", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    render(<DisplayNameRow serviceId="srv-1" name="API" />);
    expect(
      screen.getByRole("button", { name: "Edit service name" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/can’t make this change/)).toBeNull();
  });

  it("holds the row without claiming a role while the check runs", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false, loading: true, loaded: false }),
    );
    render(<DisplayNameRow serviceId="srv-1" name="API" />);
    expect(
      screen.queryByRole("button", { name: "Edit service name" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText(/can’t make this change/)).toBeNull();
  });
});
