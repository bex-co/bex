import { useState } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AutoTextarea } from "@/common/components/ui/auto-textarea";

// jsdom lays nothing out: the browser's scrollHeight (the content and padding,
// never the border) is stubbed, and the box's metrics come from inline styles,
// which getComputedStyle reads back.
let scrollHeight = 0;
beforeEach(() => {
  vi.spyOn(
    HTMLTextAreaElement.prototype,
    "scrollHeight",
    "get",
  ).mockImplementation(() => scrollHeight);
});
afterEach(() => {
  vi.restoreAllMocks();
});

/** A phone's one line: 16 px text on a 24 px line, 5 px of padding and a
 *  1 px border, Input's 36 px box. */
const PHONE = {
  lineHeight: "24px",
  paddingTop: "5px",
  paddingBottom: "5px",
  borderStyle: "solid",
  borderTopWidth: "1px",
  borderBottomWidth: "1px",
};

function field(value: string, maxRows?: number) {
  render(
    <AutoTextarea
      aria-label="Value"
      value={value}
      onChange={() => {}}
      maxRows={maxRows}
      style={PHONE}
    />,
  );
  return screen.getByRole("textbox", { name: "Value" });
}

describe("AutoTextarea's fitted height (w1/190)", () => {
  // The server paints the one-row box with its border. Fitting it to
  // scrollHeight alone dropped the border, so on a direct load the
  // Environment Variables card shrank 2 px at 390 px once it hydrated.
  it("keeps the border in the box it fits, as the server painted it", () => {
    scrollHeight = 34; // one 24 px line and 10 px of padding
    expect(field("value").style.height).toBe("36px");
  });

  it("grows a line at a time with nothing clipped", () => {
    scrollHeight = 24 * 3 + 10;
    const textarea = field("one\ntwo\nthree");
    expect(textarea.style.height).toBe("84px");
    expect(textarea.style.overflowY).toBe("hidden");
  });

  it("stops at its rows, border included, and scrolls from there", () => {
    scrollHeight = 24 * 12 + 10;
    const textarea = field("…", 10);
    expect(textarea.style.height).toBe(`${24 * 10 + 10 + 2}px`);
    expect(textarea.style.overflowY).toBe("auto");
  });

  it("leaves the height alone where nothing is laid out", () => {
    scrollHeight = 0;
    expect(field("value").style.height).toBe("");
  });
});

describe("AutoTextarea's fit per keystroke", () => {
  // Each fit forces a layout: it collapses the box, reads scrollHeight and
  // the computed style. A controlled field typed into once fits once.
  function Controlled() {
    const [value, setValue] = useState("");
    return (
      <AutoTextarea
        aria-label="Value"
        value={value}
        onChange={(event) => setValue(event.target.value)}
        style={PHONE}
      />
    );
  }

  it("fits a controlled field once per keystroke, after its value renders", () => {
    scrollHeight = 34;
    render(<Controlled />);
    const textarea = screen.getByRole("textbox", { name: "Value" });
    const styles = vi.spyOn(window, "getComputedStyle");
    scrollHeight = 24 * 2 + 10;
    fireEvent.change(textarea, { target: { value: "one\ntwo" } });
    expect(styles).toHaveBeenCalledTimes(1);
    expect(textarea.style.height).toBe("60px");
  });

  it("still fits an uncontrolled field as it is typed into", () => {
    scrollHeight = 34;
    render(<AutoTextarea aria-label="Value" style={PHONE} />);
    const textarea = screen.getByRole("textbox", { name: "Value" });
    const styles = vi.spyOn(window, "getComputedStyle");
    scrollHeight = 24 * 3 + 10;
    fireEvent.change(textarea, { target: { value: "one\ntwo\nthree" } });
    expect(styles).toHaveBeenCalledTimes(1);
    expect(textarea.style.height).toBe("84px");
  });
});
