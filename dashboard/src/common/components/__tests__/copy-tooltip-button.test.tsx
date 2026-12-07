import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";

const toasts = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toasts }));

afterEach(() => {
  vi.useRealTimers();
  toasts.success.mockClear();
  toasts.error.mockClear();
});

const copyButton = () => screen.getByRole("button", { name: "Copy" });
const tooltip = () => screen.queryByRole("tooltip");

// w1/250: Render's `CopyableText` (docs/render-artifacts/shell-page.md § The
// header).
describe("CopyTooltipButton", () => {
  const renderButton = () =>
    render(
      <CopyTooltipButton
        value="ssh srv-example@ssh.bex.co"
        errorText="Couldn't copy the SSH command"
      />,
    );

  it("says Copy on hover", async () => {
    const user = userEvent.setup();
    renderButton();
    expect(tooltip()).toBeNull();
    await user.hover(copyButton());
    expect(await screen.findByRole("tooltip")).toHaveTextContent(/^Copy$/);
  });

  it("copies, then says Copied! for 2 s with no toast", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderButton();

    await user.click(copyButton());

    expect(await navigator.clipboard.readText()).toBe(
      "ssh srv-example@ssh.bex.co",
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Copied!");
    // Announced too, as the tooltip's change is not.
    expect(screen.getByRole("status")).toHaveTextContent("Copied!");
    expect(toasts.success).not.toHaveBeenCalled();

    // The pointer leaving does not cut the 2 s short.
    await user.unhover(copyButton());
    expect(tooltip()).not.toBeNull();
    act(() => void vi.advanceTimersByTime(2000));
    expect(screen.queryByText("Copied!")).toBeNull();
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("says why a refused clipboard copied nothing", async () => {
    const user = userEvent.setup();
    renderButton();
    vi.spyOn(navigator.clipboard, "writeText").mockRejectedValue(new Error());

    await user.click(copyButton());

    expect(toasts.error).toHaveBeenCalledExactlyOnceWith(
      "Couldn't copy the SSH command",
    );
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });
});
