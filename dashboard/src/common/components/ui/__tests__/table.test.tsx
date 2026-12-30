import type { ReactNode } from "react";
import { afterEach, describe, it, expect, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../table";

describe("Table", () => {
  it("should render table with overflow-x-auto container", () => {
    const { container } = render(
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Header</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell>Cell</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    const tableContainer = container.querySelector(
      '[data-slot="table-container"]',
    );
    expect(tableContainer).toBeInTheDocument();
    expect(tableContainer).toHaveClass("overflow-x-auto");
  });

  it("should render table head without whitespace-nowrap by default", () => {
    const { container } = render(
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Header</TableHead>
          </TableRow>
        </TableHeader>
      </Table>,
    );

    const tableHead = container.querySelector('[data-slot="table-head"]');
    expect(tableHead).toBeInTheDocument();
    // Should NOT have whitespace-nowrap class
    expect(tableHead?.className).not.toContain("whitespace-nowrap");
  });

  it("should render table cell without whitespace-nowrap by default", () => {
    const { container } = render(
      <Table>
        <TableBody>
          <TableRow>
            <TableCell>Cell content</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    const tableCell = container.querySelector('[data-slot="table-cell"]');
    expect(tableCell).toBeInTheDocument();
    // Should NOT have whitespace-nowrap class
    expect(tableCell?.className).not.toContain("whitespace-nowrap");
  });

  it("should allow custom className on table head", () => {
    const { container } = render(
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="custom-class">Header</TableHead>
          </TableRow>
        </TableHeader>
      </Table>,
    );

    const tableHead = container.querySelector('[data-slot="table-head"]');
    expect(tableHead).toHaveClass("custom-class");
  });

  it("should allow custom className on table cell", () => {
    const { container } = render(
      <Table>
        <TableBody>
          <TableRow>
            <TableCell className="custom-class">Cell</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    const tableCell = container.querySelector('[data-slot="table-cell"]');
    expect(tableCell).toHaveClass("custom-class");
  });

  it("should render complete table structure", () => {
    const { container, getByText } = render(
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Column 1</TableHead>
            <TableHead>Column 2</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell>Data 1</TableCell>
            <TableCell>Data 2</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    // Check structure exists
    expect(container.querySelector('[data-slot="table"]')).toBeInTheDocument();
    expect(
      container.querySelector('[data-slot="table-header"]'),
    ).toBeInTheDocument();
    expect(
      container.querySelector('[data-slot="table-body"]'),
    ).toBeInTheDocument();

    // Check content is rendered
    expect(getByText("Column 1")).toBeInTheDocument();
    expect(getByText("Column 2")).toBeInTheDocument();
    expect(getByText("Data 1")).toBeInTheDocument();
    expect(getByText("Data 2")).toBeInTheDocument();
  });

  // w4/685
  it("keeps words whole in head and body cells", () => {
    const { container } = render(
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell>bex-canary-probes-m96</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    expect(container.querySelector('[data-slot="table-head"]')).toHaveClass(
      "wrap-break-word",
    );
    expect(container.querySelector('[data-slot="table-cell"]')).toHaveClass(
      "wrap-break-word",
    );
  });

  it("no table cell in the dashboard breaks words between any two letters", () => {
    const sources = import.meta.glob(
      ["/src/**/*.tsx", "!/src/**/__tests__/**", "!/src/**/*.test.tsx"],
      { query: "?raw", import: "default", eager: true },
    );
    const offenders = Object.entries(sources).flatMap(([path, source]) =>
      ((source as string).match(/<Table(?:Cell|Head)\b[^>]*>/g) ?? [])
        .filter((tag) =>
          /break-all|wrap-anywhere|overflow-wrap:anywhere/.test(tag),
        )
        .map((tag) => `${path}: ${tag}`),
    );

    expect(offenders).toEqual([]);
  });
});

// w3-routine/322: Tab reaches a table too wide for its box, whose arrow keys
// then scroll it. jsdom measures nothing, so the test sets the widths and
// reports the resize itself.
describe("a table that scrolls sideways", () => {
  afterEach(() => vi.unstubAllGlobals());

  function renderTable(contentWidth: number, cell: ReactNode, hidden = false) {
    const resized: (() => void)[] = [];
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(callback: () => void) {
          resized.push(callback);
        }
        observe() {}
        disconnect() {}
      },
    );
    const { container } = render(
      <div aria-hidden={hidden || undefined}>
        <Table>
          <TableBody>
            <TableRow>
              <TableCell>{cell}</TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>,
    );
    const box = container.querySelector('[data-slot="table-container"]')!;
    let width = contentWidth;
    Object.defineProperties(box, {
      clientWidth: { get: () => 300 },
      scrollWidth: { get: () => width },
    });
    const resize = () => act(() => resized.forEach((report) => report()));
    resize();
    return {
      box,
      resizeTo(next: number) {
        width = next;
        resize();
      },
    };
  }

  it("is a named tab stop while it is wider than its box", () => {
    const { box, resizeTo } = renderTable(600, "10.0.0.1");
    expect(screen.getByRole("group", { name: "Scrollable table" })).toBe(box);
    expect(box).toHaveAttribute("tabindex", "0");

    resizeTo(300);
    expect(screen.queryByRole("group")).toBeNull();
    expect(box).not.toHaveAttribute("tabindex");
    expect(box).not.toHaveAttribute("aria-label");
  });

  it.each([
    ["it fits", 300, "10.0.0.1", false],
    ["Tab reaches a link in it", 600, <a href="/x">x</a>, false],
    ["it is a loading frame", 600, "10.0.0.1", true],
  ])("is no tab stop when %s", (_, width, cell, hidden) => {
    const { box } = renderTable(width, cell, hidden);
    expect(box).not.toHaveAttribute("tabindex");
    expect(box).not.toHaveAttribute("role");
  });
});
