import { useState, type ComponentProps } from "react";
import { renderToStaticMarkup } from "react-dom/server";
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

describe("AutoTextarea's rows on the server (w3-routine/321)", () => {
  // Nothing is measured there, so `rows` is the height of the first paint. At
  // one row, a ten-line command pushed the page down 180 px as it hydrated.
  const lines = (count: number, lineBreak = "\n") =>
    Array.from({ length: count }, (_, i) => `line ${i + 1}`).join(lineBreak);
  const rows = (props: ComponentProps<typeof AutoTextarea>) => {
    const template = document.createElement("template");
    template.innerHTML = renderToStaticMarkup(
      <AutoTextarea onChange={() => {}} {...props} />,
    );
    return template.content.querySelector("textarea")!.rows;
  };

  it.each([
    ["an empty value", "", 1],
    ["one line", lines(1), 1],
    ["five lines", lines(5), 5],
    ["five lines broken as on Windows", lines(5, "\r\n"), 5],
    ["a line and the empty one after it", "one\n", 2],
    ["more lines than it grows to", lines(12), 10],
  ])("draws %s", (_, value, expected) => {
    expect(rows({ value })).toBe(expected);
  });

  it("stops at the caller's maxRows", () => {
    expect(rows({ value: lines(5), maxRows: 3 })).toBe(3);
  });

  it("draws one row for an uncontrolled field", () => {
    expect(rows({})).toBe(1);
  });

  it("follows the value as lines are deleted, so the fit can shrink", () => {
    const field = (value: string) => (
      <AutoTextarea aria-label="Value" value={value} onChange={() => {}} />
    );
    const { rerender } = render(field(lines(5)));
    rerender(field(lines(2)));
    expect(
      screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Value" }).rows,
    ).toBe(2);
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
