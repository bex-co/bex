import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Popover, PopoverContent, PopoverTrigger } from "../popover";

afterEach(() => {
  vi.restoreAllMocks();
});

// w4/438: Radix flips a popover to the roomier side but cannot shrink it, so
// a tall panel (Logs → Filters, the Events filter) ran off a short window.
// jsdom does no layout; the guard is the cap and the scroll on the panel.
describe("PopoverContent", () => {
  it("caps its height at the space Radix reports and scrolls inside", () => {
    render(
      <Popover open>
        <PopoverTrigger>Open</PopoverTrigger>
        <PopoverContent className="w-80 p-0" aria-label="Details">
          body
        </PopoverContent>
      </Popover>,
    );
    const panel = screen
      .getByText("body")
      .closest('[data-slot="popover-content"]');
    expect(panel).toHaveClass(
      "max-h-(--radix-popover-content-available-height)",
      "overflow-y-auto",
      "w-80",
      "p-0",
    );
  });

  // w4/607: Radix renders the panel as a dialog and names it only from a
  // PopoverTitle, so a panel with neither was announced as just "dialog".
  it("is a dialog with the name it is given", () => {
    render(
      <Popover open>
        <PopoverTrigger>Open</PopoverTrigger>
        <PopoverContent aria-label="Log filters">body</PopoverContent>
      </Popover>,
    );
    expect(
      screen.getByRole("dialog", { name: "Log filters" }),
    ).toBeInTheDocument();
  });

  it("can be named by a heading it points at", () => {
    render(
      <Popover open>
        <PopoverTrigger>Open</PopoverTrigger>
        <PopoverContent aria-labelledby="panel-title">
          <h2 id="panel-title">Cost</h2>
        </PopoverContent>
      </Popover>,
    );
    expect(screen.getByRole("dialog", { name: "Cost" })).toBeInTheDocument();
  });

  it("does not compile without a name", () => {
    render(
      <Popover open>
        <PopoverTrigger>Open</PopoverTrigger>
        {/* @ts-expect-error a popover panel needs aria-label or aria-labelledby */}
        <PopoverContent>body</PopoverContent>
      </Popover>,
    );
  });

  // w3/138: on a 390 px phone, an end-aligned 352 px Connect panel anchored to
  // a left-wrapped trigger sits flush against x=0 unless PopoverContent keeps
  // the 16 px collision gutter (matching DropdownMenuContent).
  function mockPopoverGeometry(opts: {
    viewport: { width: number; height: number };
    trigger: { x: number; y: number; width: number; height: number };
    panel: { width: number; height: number };
  }) {
    const define = (obj: object, prop: string, value: number) =>
      vi.spyOn(obj, prop as never, "get").mockReturnValue(value as never);
    define(document.documentElement, "clientWidth", opts.viewport.width);
    define(document.documentElement, "clientHeight", opts.viewport.height);
    define(window, "innerWidth", opts.viewport.width);
    define(window, "innerHeight", opts.viewport.height);

    const isWrapper = (el: HTMLElement) =>
      el.hasAttribute("data-radix-popper-content-wrapper");
    vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockImplementation(
      function (this: HTMLElement) {
        return isWrapper(this) ? opts.panel.width : 0;
      },
    );
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockImplementation(
      function (this: HTMLElement) {
        return isWrapper(this) ? opts.panel.height : 0;
      },
    );
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
      function (this: HTMLElement) {
        if (this.getAttribute("data-slot") === "popover-trigger") {
          return DOMRect.fromRect(opts.trigger);
        }
        if (isWrapper(this)) {
          return DOMRect.fromRect({ x: 0, y: 0, ...opts.panel });
        }
        return DOMRect.fromRect({ x: 0, y: 0, width: 0, height: 0 });
      },
    );
  }

  it("keeps the 16 px viewport gutter by default and honors an explicit override", async () => {
    mockPopoverGeometry({
      viewport: { width: 390, height: 844 },
      trigger: { x: 130, y: 122, width: 98, height: 32 },
      panel: { width: 352, height: 190 },
    });

    const { rerender } = render(
      <Popover open>
        <PopoverTrigger>Connect</PopoverTrigger>
        <PopoverContent align="end" aria-label="Connect">
          body
        </PopoverContent>
      </Popover>,
    );

    const wrapper = () =>
      document.querySelector<HTMLElement>(
        "[data-radix-popper-content-wrapper]",
      );

    // Floating UI shifts the end-aligned panel rightward to x=16 instead of x=0.
    await waitFor(() => {
      expect(wrapper()?.style.transform).toMatch(/translate(?:3d)?\(16px,/);
    });

    // Callers that opt into a different padding (e.g. Events filter's 8 px) keep it.
    rerender(
      <Popover open>
        <PopoverTrigger>Connect</PopoverTrigger>
        <PopoverContent align="end" collisionPadding={8} aria-label="Connect">
          body
        </PopoverContent>
      </Popover>,
    );

    await waitFor(() => {
      expect(wrapper()?.style.transform).toMatch(/translate(?:3d)?\(8px,/);
    });
  });

  it("does not shift an end-aligned panel that already fits inside the desktop viewport", async () => {
    mockPopoverGeometry({
      viewport: { width: 1440, height: 900 },
      trigger: { x: 1318, y: 82, width: 98, height: 32 },
      panel: { width: 480, height: 190 },
    });

    render(
      <Popover open>
        <PopoverTrigger>Connect</PopoverTrigger>
        <PopoverContent align="end" aria-label="Connect">
          body
        </PopoverContent>
      </Popover>,
    );

    const wrapper = () =>
      document.querySelector<HTMLElement>(
        "[data-radix-popper-content-wrapper]",
      );

    // Trigger right edge is 1416 (24 px from right edge), so 1416 - 480 = 936.
    await waitFor(() => {
      expect(wrapper()?.style.transform).toMatch(/translate(?:3d)?\(936px,/);
    });
  });
});
