import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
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
  onFilterChange = () => undefined,
}: {
  initial?: Partial<LogFilters>;
  fields?: readonly StructuredFilterKey[];
  values?: Partial<Record<StructuredFilterKey, readonly string[]>>;
  onFilterChange?: (key: StructuredFilterKey, value: string) => void;
}) {
  const [filters, setFilters] = useState({ ...EMPTY_LOG_FILTERS, ...initial });
  return (
    <>
      <LogSearchBox
        text={filters.text}
        onTextChange={(text) => setFilters((f) => ({ ...f, text }))}
        filters={filters}
        onFilterChange={(key, value) => {
          onFilterChange(key, value);
          setFilters((f) => ({ ...f, [key]: value }));
        }}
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

  it("links Syntax tips to bex's logging docs, the menu staying open while Tab reaches it", async () => {
    const user = userEvent.setup();
    render(<Box />);
    await user.click(search());
    await user.tab();
    const tips = screen.getByRole("link", { name: "Syntax tips" });
    expect(tips).toHaveFocus();
    expect(tips).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/logging",
    );
    expect(tips).toHaveAttribute("target", "_blank");
    await user.tab();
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
    const onFilterChange = vi.fn();
    render(
      <Box
        values={{ method: ["GET", "POST", "PATCH"] }}
        onFilterChange={onFilterChange}
      />,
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
    expect(onFilterChange).toHaveBeenCalledWith("method", "PATCH");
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
    const onFilterChange = vi.fn();
    render(<Box onFilterChange={onFilterChange} />);
    await user.click(search());
    await user.keyboard("host:");
    await user.click(screen.getByRole("button", { name: "elsewhere" }));
    expect(screen.queryByRole("button", { name: /^host/ })).toBeNull();
    expect(onFilterChange).not.toHaveBeenCalled();

    await user.click(search());
    await user.keyboard("host:*.onbex.co");
    await user.click(screen.getByRole("button", { name: "elsewhere" }));
    expect(onFilterChange).toHaveBeenCalledTimes(1);
    expect(onFilterChange).toHaveBeenCalledWith("host", "*.onbex.co");
    expect(
      screen.getByRole("button", { name: "host: *.onbex.co" }),
    ).toBeInTheDocument();
  });

  it("edits a chip on a click, Esc leaving it as it was and Backspace in it empty removing it", async () => {
    const user = userEvent.setup();
    const onFilterChange = vi.fn();
    render(
      <Box initial={{ level: "error" }} onFilterChange={onFilterChange} />,
    );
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
    expect(onFilterChange).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "level: error" }));
    await user.keyboard(
      "{Backspace}{Backspace}{Backspace}{Backspace}{Backspace}{Backspace}",
    );
    expect(onFilterChange).toHaveBeenCalledExactlyOnceWith("level", "");
    expect(screen.queryByRole("button", { name: /^level/ })).toBeNull();
    expect(search()).toHaveFocus();
  });

  it("removes the last chip added on Backspace in an empty box", async () => {
    const user = userEvent.setup();
    const onFilterChange = vi.fn();
    render(<Box onFilterChange={onFilterChange} />);
    await user.click(search());
    await user.keyboard("path:/api{Enter}level:warn{Enter}");
    expect(onFilterChange.mock.calls).toEqual([
      ["path", "/api"],
      ["level", "warn"],
    ]);
    // Added last, removed first, whatever the filters' own order.
    await user.keyboard("{Backspace}");
    expect(onFilterChange).toHaveBeenLastCalledWith("level", "");
    await user.keyboard("{Backspace}");
    expect(onFilterChange).toHaveBeenLastCalledWith("path", "");
  });

  it("removes a chip on its ✕ and takes the keyboard back to the text", () => {
    const onFilterChange = vi.fn();
    render(
      <Box initial={{ statusCode: "5xx" }} onFilterChange={onFilterChange} />,
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Remove status_code filter" }),
    );
    expect(onFilterChange).toHaveBeenCalledWith("statusCode", "");
    expect(search()).toHaveFocus();
  });
});
