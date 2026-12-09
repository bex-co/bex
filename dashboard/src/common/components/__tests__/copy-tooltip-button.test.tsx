import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";

const toasts = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toasts }));

afterEach(() => {
  vi.useRealTimers();
  toasts.success.mockClear();
  toasts.error.mockClear();
});

const copyButton = () => screen.getByRole("button", { name: "Copy" });
const tooltip = () => screen.queryByRole("tooltip");
const confirmation = () =>
  document.querySelector('[aria-live="polite"][aria-atomic="true"]');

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
    expect(confirmation()).toHaveTextContent("Copied!");
    expect(toasts.success).not.toHaveBeenCalled();

    // The pointer leaving does not cut the 2 s short.
    await user.unhover(copyButton());
    expect(tooltip()).not.toBeNull();
    act(() => void vi.advanceTimersByTime(2000));
    expect(screen.queryByText("Copied!")).toBeNull();
    expect(confirmation()).toBeEmptyDOMElement();
  });

  it("says why a refused clipboard copied nothing", async () => {
    const user = userEvent.setup();
    renderButton();
    vi.spyOn(navigator.clipboard, "writeText").mockRejectedValue(new Error());

    await user.click(copyButton());

    expect(toasts.error).toHaveBeenCalledExactlyOnceWith(
      "Couldn't copy the SSH command",
    );
    expect(confirmation()).toBeEmptyDOMElement();
  });

  it("copies with Enter and keeps the field's accessible name", async () => {
    const user = userEvent.setup();
    render(
      <CopyTooltipButton
        value="fixture-build"
        label="Copy Build Source ID"
        layout="standalone"
        side="bottom"
        errorText="Couldn't copy the Build Source ID"
      />,
    );
    const button = screen.getByRole("button", { name: "Copy Build Source ID" });

    await user.tab();
    expect(button).toHaveFocus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(/^Copy$/);
    await user.keyboard("{Enter}");

    expect(await navigator.clipboard.readText()).toBe("fixture-build");
    expect(confirmation()).toHaveTextContent("Copied!");
    expect(button).toHaveAccessibleName("Copy Build Source ID");
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it("keeps a containing tooltip open while it announces the copy", async () => {
    const user = userEvent.setup();
    render(
      <Tooltip defaultOpen>
        <TooltipTrigger>Time</TooltipTrigger>
        <TooltipContent>
          <p>Unix milliseconds</p>
          <CopyTooltipButton
            value="1784150490042"
            label="Copy Timestamp"
            layout="timestamp"
            errorText="Couldn't copy the timestamp"
          />
        </TooltipContent>
      </Tooltip>,
    );
    const copy = screen.getByRole("button", { name: "Copy Timestamp" });

    await user.hover(copy);
    expect(
      screen.getByText("Unix milliseconds", { selector: "p" }),
    ).toBeVisible();
    await user.click(copy);

    expect(await navigator.clipboard.readText()).toBe("1784150490042");
    expect(
      screen.getByText("Unix milliseconds", { selector: "p" }),
    ).toBeVisible();
    expect(confirmation()).toHaveTextContent("Copied!");
    expect(toasts.success).not.toHaveBeenCalled();
  });
});
