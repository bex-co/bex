import { useState } from "react";
import { describe, expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { BlueprintSecretInput } from "@/features/blueprints/components/blueprint-secret-input";

function Harness({
  initial = "",
  label = "SENTRY_DSN",
}: {
  initial?: string;
  label?: string;
}) {
  const [value, setValue] = useState(initial);
  return (
    <div>
      <label htmlFor="secret-input">{label}</label>
      <BlueprintSecretInput
        id="secret-input"
        fieldLabel={label}
        value={value}
        onChange={setValue}
      />
      <button type="button">Outside</button>
    </div>
  );
}

describe("BlueprintSecretInput", () => {
  it("reveals while focused, masks on blur, and reveals on hover", async () => {
    const user = userEvent.setup();
    render(<Harness />);

    const input = screen.getByLabelText("SENTRY_DSN");
    expect(input).toHaveAttribute("type", "password");
    expect(input).toHaveClass("font-mono");

    await user.type(input, "https://public@example.ingest.sentry.io/1");
    expect(input).toHaveAttribute("type", "text");
    expect(input).toHaveValue("https://public@example.ingest.sentry.io/1");

    await user.click(screen.getByRole("button", { name: "Outside" }));
    expect(input).toHaveAttribute("type", "password");

    await user.hover(input);
    expect(input).toHaveAttribute("type", "text");

    await user.unhover(input);
    expect(input).toHaveAttribute("type", "password");
  });

  it("reveals and hides via the toggle button on click and keyboard", async () => {
    const user = userEvent.setup();
    render(<Harness initial="https://app.example.com" />);

    const input = screen.getByLabelText("SENTRY_DSN");
    expect(input).toHaveAttribute("type", "password");
    expect(
      screen.queryByRole("button", { name: /generate/i }),
    ).not.toBeInTheDocument();

    const showBtn = screen.getByRole("button", { name: "Show SENTRY_DSN" });
    expect(showBtn).toHaveAttribute("aria-pressed", "false");
    expect(showBtn).toHaveAttribute("aria-controls", "secret-input");

    await user.click(showBtn);
    expect(input).toHaveAttribute("type", "text");

    const hideBtn = screen.getByRole("button", { name: "Hide SENTRY_DSN" });
    expect(hideBtn).toHaveAttribute("aria-pressed", "true");

    // Keyboard toggle (Enter) re-masks the value.
    hideBtn.focus();
    await user.keyboard("{Enter}");
    expect(input).toHaveAttribute("type", "password");
    expect(
      screen.getByRole("button", { name: "Show SENTRY_DSN" }),
    ).toHaveAttribute("aria-pressed", "false");

    // Keyboard toggle (Space) reveals again.
    await user.keyboard(" ");
    expect(input).toHaveAttribute("type", "text");
  });

  it("ignores synthetic mouseenter after touch input so blur always masks on touch devices", async () => {
    render(<Harness initial="secret-value" />);

    const input = screen.getByLabelText("SENTRY_DSN");
    fireEvent.touchStart(input);
    fireEvent.mouseEnter(input);
    fireEvent.focus(input);
    expect(input).toHaveAttribute("type", "text");

    fireEvent.blur(input);
    expect(input).toHaveAttribute("type", "password");
  });

  it("generates a non-empty random value, hides Generate, and restores it when cleared", async () => {
    const user = userEvent.setup();
    render(<Harness label="SECRET_KEY" />);

    const input = screen.getByLabelText("SECRET_KEY") as HTMLInputElement;
    const generateBtn = screen.getByRole("button", {
      name: "Generate value for SECRET_KEY",
    });
    expect(generateBtn).toHaveTextContent("Generate");

    await user.click(generateBtn);

    const first = input.value;
    expect(first.length).toBeGreaterThanOrEqual(32);
    expect(
      screen.queryByRole("button", { name: /generate/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Show SECRET_KEY" }),
    ).toBeInTheDocument();

    // Pin visible, then clear: Generate returns and pinned visibility resets.
    await user.click(screen.getByRole("button", { name: "Show SECRET_KEY" }));
    expect(input).toHaveAttribute("type", "text");

    await user.clear(input);
    expect(input).toHaveValue("");

    const regenerateBtn = screen.getByRole("button", {
      name: "Generate value for SECRET_KEY",
    });
    await user.click(regenerateBtn);
    expect(input.value.length).toBeGreaterThanOrEqual(32);
    expect(input.value).not.toBe(first);
    expect(input).toHaveAttribute("type", "password");
  });
});
