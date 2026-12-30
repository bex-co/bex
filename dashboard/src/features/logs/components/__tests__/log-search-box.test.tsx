import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { applyTouchLayout } from "@/test/touch-layout";
import { LogSearchBox } from "../log-search-box";
import { SEARCH_FIELDS, searchFields } from "../../lib/log-search-operators";
import {
  EMPTY_LOG_FILTERS,
  type LogFilters,
  type StructuredFilterKey,
} from "../../types";

// Render's log search box (`log-filters-*.js`, read 2026-12-09, w4/m887):
// "Add a filter" on focus, chips in the box, "Common filter values" under a
// chip being typed, and "Syntax tips".

function Box({
  initial = {},
  fields = SEARCH_FIELDS,
  values,
  onCommit = () => undefined,
}: {
  initial?: Partial<LogFilters>;
  fields?: readonly StructuredFilterKey[];
  values?: Partial<Record<StructuredFilterKey, readonly string[]>>;
  onCommit?: (patch: Partial<LogFilters>) => void;
}) {
  const [filters, setFilters] = useState({ ...EMPTY_LOG_FILTERS, ...initial });
  return (
    <>
      <LogSearchBox
        onCommit={(patch) => {
          onCommit(patch);
          setFilters((f) => ({ ...f, ...patch }));
        }}
        filters={filters}
        fields={fields}
        values={values}
        placeholder="Search logs"
      />
      <button type="button">elsewhere</button>
    </>
  );
}

const search = () => screen.getByRole("textbox", { name: "Search logs" });
const menu = () => screen.queryByRole("listbox", { name: "Add a filter" });
const fieldNames = () =>
  within(menu()!)
    .getAllByRole("option")
    .map((option) => option.textContent?.split(":")[0]);

describe("LogSearchBox Add a filter (w4/m887)", () => {
  it("submits plain Enter once, preserving composition, chip selection and text", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(<Box onCommit={onCommit} />);
    const input = search();
    expect(input).toHaveAttribute("enterkeyhint", "search");
    await user.type(input, "lev");
    await user.keyboard("{ArrowDown}{Enter}");
    const chip = screen.getByRole("textbox", {
      name: "Value of the level filter",
    });
    await user.type(chip, "error");
    fireEvent.keyDown(chip, { key: "Enter", isComposing: true });
    expect(chip).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(onCommit).toHaveBeenCalledExactlyOnceWith({ level: "error" });
    onCommit.mockClear();
    expect(input).toHaveFocus();
    expect(input).toHaveValue("lev");
    fireEvent.keyDown(input, { key: "Enter", isComposing: true });
    fireEvent.keyDown(input, { key: "Enter", keyCode: 229 });
    fireEvent.keyDown(input, { key: "Enter", repeat: true });
    await user.keyboard("{Shift>}{Enter}{/Shift}{Escape}");
    await user.click(input);
    await user.tab();
    expect(onCommit).not.toHaveBeenCalled();
    await user.click(input);
    await user.keyboard("{Enter}");
    expect(onCommit).toHaveBeenCalledExactlyOnceWith({ text: "lev" });
  });

  it("leaves a field inside a typed expression in the text", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(<Box onCommit={onCommit} />);
    await user.type(search(), "/foo  level:error bar/{Enter}");
    expect(onCommit).toHaveBeenCalledExactlyOnceWith({
      text: "/foo  level:error bar/",
    });
  });

  it("submits even while suggestions are visible if none is highlighted", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(<Box onCommit={onCommit} />);
    await user.type(search(), "lev");
    expect(menu()).toBeInTheDocument();
    await user.keyboard("{Enter}");
    expect(menu()).toBeNull();
    expect(onCommit).toHaveBeenCalledExactlyOnceWith({ text: "lev" });
  });

  it("opens on focus and narrows to the fields whose name holds the text, as Render's does", async () => {
    const user = userEvent.setup();
    render(<Box />);
    expect(menu()).toBeNull();
    await user.click(search());
    expect(fieldNames()).toEqual([
      "level",
      "method",
      "status_code",
      "host",
      "path",
      "instance",
    ]);
    // Render matches the name anywhere: `st` is in status_code, host and
    // instance.
    await user.keyboard("st");
    expect(fieldNames()).toEqual(["status_code", "host", "instance"]);
    await user.keyboard("at");
    expect(fieldNames()).toEqual(["status_code"]);
    // Text no field holds is plain search: no menu.
    await user.keyboard("x");
    expect(menu()).toBeNull();
  });

  it("moves with ↑/↓, wrapping, hints Enter on the highlighted field and picks it", async () => {
    const user = userEvent.setup();
    render(<Box fields={searchFields(false)} />);
    await user.click(search());
    await user.keyboard("{ArrowUp}");
    const options = () => within(menu()!).getAllByRole("option");
    expect(options()[1]).toHaveAttribute("aria-selected", "true");
    expect(options()[1]).toHaveTextContent("Press enter to add as a filter");
    expect(search()).toHaveAttribute("aria-activedescendant", options()[1].id);
    await user.keyboard("{ArrowDown}");
    expect(options()[0]).toHaveAttribute("aria-selected", "true");
    await user.keyboard("{Enter}");
    expect(
      screen.getByRole("textbox", { name: "Value of the level filter" }),
    ).toHaveFocus();
    expect(menu()).toBeNull();
  });

  it("offers no field already a chip, and a click picks one", async () => {
    const user = userEvent.setup();
    render(<Box initial={{ level: "error" }} fields={searchFields(false)} />);
    await user.click(search());
    expect(fieldNames()).toEqual(["instance"]);
    await user.click(within(menu()!).getByRole("option"));
    expect(
      screen.getByRole("textbox", { name: "Value of the instance filter" }),
    ).toHaveFocus();
  });

  it("picks a field typed with : out of the words, the rest staying text", async () => {
    const user = userEvent.setup();
    render(<Box />);
    await user.click(search());
    await user.keyboard("timeout Status_Code:");
    expect(search()).toHaveValue("timeout");
    expect(
      screen.getByRole("textbox", { name: "Value of the status_code filter" }),
    ).toHaveFocus();
    // An unknown name and : is text.
    await user.click(search());
    await user.keyboard(" color:");
    expect(search()).toHaveValue("timeout color:");
  });

  it("links Syntax tips to the search syntax section of bex's logging docs", async () => {
    const user = userEvent.setup();
    render(<Box />);
    await user.click(search());
    const tips = screen.getByRole("link", { name: "Syntax tips" });
    expect(tips).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/logging#wildcards-and-regular-expressions",
    );
    expect(tips).toHaveAttribute("target", "_blank");
  });

  // Render's box (`log-filters-*.js`, read 2026-12-20, w4/856) closes its
  // menu on Tab and lets the focus move on, past Syntax tips.
  it("closes on Tab, the focus moving past the menu", async () => {
    const user = userEvent.setup();
    render(<Box />);
    await user.click(search());
    await user.keyboard("{ArrowDown}");
    expect(menu()).toBeInTheDocument();
    await user.tab();
    expect(menu()).toBeNull();
    expect(screen.queryByRole("link", { name: "Syntax tips" })).toBeNull();
    expect(screen.getByRole("button", { name: "elsewhere" })).toHaveFocus();
    await user.tab({ shift: true });
    expect(search()).toHaveFocus();
    expect(menu()).toBeInTheDocument();
    await user.tab({ shift: true });
    expect(menu()).toBeNull();
  });

  it("closes and leaves the box on Esc, which full screen does not see", async () => {
    const user = userEvent.setup();
    const outside = vi.fn();
    window.addEventListener("keydown", outside);
    try {
      render(<Box />);
      await user.click(search());
      await user.keyboard("{Escape}");
      expect(menu()).toBeNull();
      expect(search()).not.toHaveFocus();
      expect(outside.mock.calls.at(-1)![0].defaultPrevented).toBe(true);
    } finally {
      window.removeEventListener("keydown", outside);
    }
  });
});

describe("LogSearchBox chips (w4/m887)", () => {
  it("lists a chip's known values under it, narrowed as typed, and sets the one picked", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(
      <Box values={{ method: ["GET", "POST", "PATCH"] }} onCommit={onCommit} />,
    );
    await user.click(search());
    await user.keyboard("method:");
    const values = () =>
      screen.queryByRole("listbox", { name: "Common filter values" });
    expect(
      within(values()!)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["GET", "POST", "PATCH"]);
    await user.keyboard("P");
    expect(
      within(values()!)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["POST", "PATCH"]);
    // Values the text rules out leave no menu.
    await user.keyboard("Z");
    expect(values()).toBeNull();
    await user.keyboard("{Backspace}{ArrowDown}{ArrowDown}");
    expect(within(values()!).getAllByRole("option")[1]).toHaveTextContent(
      "Press enter to search",
    );
    await user.keyboard("{Enter}");
    expect(onCommit).toHaveBeenCalledWith({ method: "PATCH" });
    expect(
      screen.getByRole("button", { name: "method: PATCH" }),
    ).toBeInTheDocument();
    expect(search()).toHaveFocus();
  });

  it("shows Render's examples under a field with no known values", async () => {
    const user = userEvent.setup();
    render(<Box />);
    await user.click(search());
    await user.keyboard("path:");
    expect(screen.getByText("/, /index.html, ...")).toBeInTheDocument();
    expect(screen.queryByRole("option")).toBeNull();
  });

  it("keeps what was typed when focus leaves the chip, and drops a chip left empty", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(<Box onCommit={onCommit} />);
    await user.click(search());
    await user.keyboard("host:");
    await user.click(screen.getByRole("button", { name: "elsewhere" }));
    expect(screen.queryByRole("button", { name: /^host/ })).toBeNull();
    expect(onCommit).not.toHaveBeenCalled();

    await user.click(search());
    await user.keyboard("host:*.onbex.co");
    await user.click(screen.getByRole("button", { name: "elsewhere" }));
    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(onCommit).toHaveBeenCalledWith({ host: "*.onbex.co" });
    expect(
      screen.getByRole("button", { name: "host: *.onbex.co" }),
    ).toBeInTheDocument();
  });

  it("edits a chip on a click, Esc leaving it as it was and Backspace in it empty removing it", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(<Box initial={{ level: "error" }} onCommit={onCommit} />);
    await user.click(screen.getByRole("button", { name: "level: error" }));
    const value = screen.getByRole("textbox", {
      name: "Value of the level filter",
    });
    expect(value).toHaveValue("error");
    await user.keyboard("{Backspace}{Backspace}{Escape}");
    expect(
      screen.getByRole("button", { name: "level: error" }),
    ).toBeInTheDocument();
    expect(search()).toHaveFocus();
    expect(onCommit).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "level: error" }));
    await user.keyboard(
      "{Backspace}{Backspace}{Backspace}{Backspace}{Backspace}{Backspace}",
    );
    expect(onCommit).toHaveBeenCalledExactlyOnceWith({ level: "" });
    expect(screen.queryByRole("button", { name: /^level/ })).toBeNull();
    expect(search()).toHaveFocus();
  });

  it("removes the last chip added on Backspace in an empty box", async () => {
    const user = userEvent.setup();
    const onCommit = vi.fn();
    render(<Box onCommit={onCommit} />);
    await user.click(search());
    await user.keyboard("path:/api{Enter}level:warn{Enter}");
    expect(onCommit.mock.calls).toEqual([
      [{ path: "/api" }],
      [{ level: "warn" }],
    ]);
    // Added last, removed first, whatever the filters' own order.
    await user.keyboard("{Backspace}");
    expect(onCommit).toHaveBeenLastCalledWith({ level: "" });
    await user.keyboard("{Backspace}");
    expect(onCommit).toHaveBeenLastCalledWith({ path: "" });
  });

  it("removes a chip on its ✕ and takes the keyboard back to the text", () => {
    const onCommit = vi.fn();
    render(<Box initial={{ statusCode: "5xx" }} onCommit={onCommit} />);
    fireEvent.click(
      screen.getByRole("button", { name: "Remove status_code filter" }),
    );
    expect(onCommit).toHaveBeenCalledWith({ statusCode: "" });
    expect(search()).toHaveFocus();
  });
});

// The box is as tall as the controls beside it, its magnifier in line with its
// text (w3-routine/328). It measured 54px beside 44px ones on a phone, 34
// beside 32 on a desktop. jsdom has no layout, so these read the rules and
// classes that size it; the measured heights are in the item's record.
describe("LogSearchBox's height and magnifier (w3-routine/328)", () => {
  const box = () => search().parentElement!;
  const minHeight = (el: Element) => getComputedStyle(el).minHeight;

  it("is the 44px target itself on a touch layout, with 36px fields and chips in it", async () => {
    applyTouchLayout();
    render(
      <div data-touch-region="">
        <Box initial={{ level: "error" }} />
      </div>,
    );
    expect(minHeight(screen.getByRole("button", { name: "elsewhere" }))).toBe(
      "44px",
    );
    expect(minHeight(box())).toBe("44px");
    // Its border and padding, 8px, make up the difference.
    expect(box()).toHaveClass("border", "py-[3px]");
    const chip = screen.getByRole("button", { name: "level: error" });
    const remove = screen.getByRole("button", { name: /^Remove/ });
    for (const el of [search(), chip, remove]) {
      expect(minHeight(el)).toBe("36px");
    }
    await userEvent.click(chip);
    expect(
      minHeight(
        screen.getByRole("textbox", { name: "Value of the level filter" }),
      ),
    ).toBe("36px");
  });

  it("is 32px with a 24px line in it on a desktop", () => {
    render(<Box />);
    expect(box()).toHaveClass("min-h-8", "border", "py-[3px]");
    expect(search()).toHaveClass("h-6");
  });

  it.each([
    ["the text", {}],
    ["the first chip", { level: "error", path: "/api" }],
  ])("centres the magnifier on its first line, before %s", (_, initial) => {
    const { container } = render(<Box initial={initial} />);
    const magnifier = container.querySelector("svg");
    expect(box().firstElementChild).toBe(magnifier);
    expect(magnifier).not.toHaveClass("absolute");
    expect(box()).toHaveClass("flex-wrap", "items-center");
  });

  it("asks for no line of its own for an empty field after a chip", async () => {
    render(<Box />);
    expect(search()).toHaveClass("min-w-[min(6rem,100%)]");
    await userEvent.click(search());
    await userEvent.keyboard("level:warn{Enter}");
    expect(search()).toHaveClass("min-w-0.5", "field-sizing-content");
    expect(search()).not.toHaveClass("min-w-[min(6rem,100%)]");
  });
});
