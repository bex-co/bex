import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ProtectedConfirmationDialog } from "../protected-confirmation-dialog";

const base = {
  open: true,
  resourceName: "api",
  requiredConfirmation: "sudo delete service api",
  actionLabel: "Delete",
  busy: false,
  onOpenChange: vi.fn(),
  onConfirm: vi.fn(async () => {}),
};

describe("ProtectedConfirmationDialog", () => {
  it("keeps the protected-environment copy by default", () => {
    render(<ProtectedConfirmationDialog {...base} />);
    expect(
      screen.getByText("Protected environment confirmation required"),
    ).toBeInTheDocument();
  });

  // w4/189: a Blueprint takeover shares the typed-phrase contract but must say
  // what it transfers, not that a protected environment was involved.
  it("lets a takeover replace the title and body", () => {
    render(
      <ProtectedConfirmationDialog
        {...base}
        requiredConfirmation="takeover blueprint blp-1"
        title="Take over “docs”?"
        description="Service “docs” is managed by Blueprint blp-1."
      />,
    );
    expect(screen.getByText("Take over “docs”?")).toBeInTheDocument();
    expect(
      screen.queryByText("Protected environment confirmation required"),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText(/is managed by Blueprint blp-1/),
    ).toBeInTheDocument();
  });

  // bex-api compares the phrase exactly, so extra spaces the dialog accepts
  // (w1/294) must not reach it.
  it("hands on the server's phrase, not what was typed", async () => {
    const onConfirm = vi.fn(async () => {});
    render(<ProtectedConfirmationDialog {...base} onConfirm={onConfirm} />);
    await userEvent.type(
      screen.getByLabelText("Sudo Command"),
      " sudo  delete service api ",
    );
    await userEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(
      "sudo delete service api",
    );
  });

  it("retries on Enter once the phrase matches and nothing holds the retry", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn(async () => {});
    const props = { ...base, onConfirm };
    const { rerender } = render(
      <ProtectedConfirmationDialog {...props} busy />,
    );
    const field = screen.getByLabelText("Sudo Command");
    await user.type(field, "sudo delete service api{Enter}");
    rerender(<ProtectedConfirmationDialog {...props} confirmDisabled />);
    await user.type(field, "{Enter}");
    rerender(<ProtectedConfirmationDialog {...props} />);
    await user.type(field, "x{Enter}");
    expect(onConfirm).not.toHaveBeenCalled();

    await user.type(field, "{Backspace}{Enter}");
    expect(onConfirm).toHaveBeenCalledExactlyOnceWith(
      "sudo delete service api",
    );
  });

  // The field is focused on open (w6/492), so a phrase left from the last
  // refusal would let Enter alone retry the next one.
  it("opens empty for the next refusal of the same phrase", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn(async () => {});
    const props = { ...base, onConfirm };
    const { rerender } = render(<ProtectedConfirmationDialog {...props} />);
    await user.type(
      screen.getByLabelText("Sudo Command"),
      "sudo delete service api",
    );
    rerender(<ProtectedConfirmationDialog {...props} open={false} />);
    rerender(<ProtectedConfirmationDialog {...props} />);

    expect(screen.getByLabelText("Sudo Command")).toHaveValue("");
    expect(screen.getByLabelText("Sudo Command")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(onConfirm).not.toHaveBeenCalled();
  });
});
