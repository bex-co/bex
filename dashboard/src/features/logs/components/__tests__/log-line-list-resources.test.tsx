import type { AnchorHTMLAttributes, ReactNode, Ref } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LogLineList } from "../log-line-list";
import { resourceLabels } from "../../lib/resource-labels";
import { paletteHue } from "@/features/metrics/components/chart-layout";
import type { LogLine } from "../../types";
import { setupVirtualGeometry } from "@/test/virtual-geometry";

// A project view's lines name their resource (w3/m505): Render's colored dot
// and `[name]`, linked to the resource's own page.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    params = {},
    children,
    ...props
  }: AnchorHTMLAttributes<HTMLAnchorElement> & {
    to: string;
    params?: Record<string, string>;
    children: ReactNode;
    ref?: Ref<HTMLAnchorElement>;
  }) => (
    <a
      href={to.replace(/\$(\w+)/g, (_, key: string) => params[key])}
      {...props}
    >
      {children}
    </a>
  ),
}));

function line(over: Partial<LogLine>): LogLine {
  return {
    key: over.key ?? "k",
    timestamp: "2026-11-19T00:40:00Z",
    instance: "",
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
    message: "hello",
    spans: null,
    ...over,
  };
}

const RESOURCES = [
  {
    id: "srv-web",
    name: "storefront",
    type: "web_service",
    environmentId: null,
  },
  { id: "srv-cron", name: "nightly", type: "cron_job", environmentId: null },
  { id: "dpg-db", name: "orders-db", type: "postgres", environmentId: null },
  { id: "red-kv", name: "cache", type: "key_value", environmentId: null },
];

describe("LogLineList resource labels (w3/m505)", () => {
  setupVirtualGeometry();

  it("names each line's resource with its own color and page", () => {
    render(
      <LogLineList
        resourceLabels={resourceLabels(RESOURCES)}
        lines={[
          line({ key: "1", resource: "srv-web", message: "web line" }),
          line({ key: "2", resource: "srv-cron", message: "cron line" }),
          line({ key: "3", resource: "dpg-db", message: "pg line" }),
          line({ key: "4", resource: "red-kv", message: "kv line" }),
        ]}
      />,
    );
    const links = screen.getAllByRole("link");
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["[storefront]", "/services/srv-web"],
      ["[nightly]", "/services/srv-cron"],
      ["[orders-db]", "/databases/dpg-db"],
      ["[cache]", "/keyvalue/red-kv"],
    ]);
    const dots = links.map(
      (a) => a.querySelector<HTMLElement>("[aria-hidden]")?.style,
    );
    RESOURCES.forEach((r, i) =>
      expect(dots[i]?.backgroundColor).toBe(paletteHue(r.id)),
    );
  });

  it("shows an unlisted resource's id, unlinked, until a read names it", () => {
    render(
      <LogLineList
        resourceLabels={resourceLabels(RESOURCES)}
        lines={[line({ resource: "srv-new", message: "joined later" })]}
      />,
    );
    const tag = screen.getByText("[srv-new]").parentElement!;
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    // Its dot is already its own color, which Render picks from the id.
    expect(
      tag.querySelector<HTMLElement>("[aria-hidden]")?.style.backgroundColor,
    ).toBe(paletteHue("srv-new"));
  });

  // Render's LogLineFieldLabel (w4/831): `max-w-[12rem]` and `select-none`,
  // the bracketed name `min-w-0 truncate` beside a dot that keeps its size.
  it("cuts a long name off at 12rem and leaves the label out of a selection", () => {
    const long = "a-resource-name-long-enough-to-push-every-message-right";
    render(
      <LogLineList
        resourceLabels={resourceLabels([
          {
            id: "srv-long",
            name: long,
            type: "web_service",
            environmentId: null,
          },
        ])}
        lines={[
          line({ key: "1", resource: "srv-long", message: "named" }),
          line({ key: "2", resource: "srv-new", message: "not yet named" }),
        ]}
      />,
    );
    const linked = screen.getByRole("link", { name: `[${long}]` });
    const unlinked = screen.getByText("[srv-new]").parentElement!;
    for (const [tag, text] of [
      [linked, `[${long}]`],
      [unlinked, "[srv-new]"],
    ] as const) {
      expect(tag).toHaveClass("max-w-[12rem]", "select-none");
      const name = within(tag).getByText(text);
      expect(name).toHaveClass("min-w-0", "truncate");
      expect(tag.querySelector("[aria-hidden]")).toHaveClass("shrink-0");
    }
    // The message is outside the label: only the label leaves a selection.
    expect(screen.getByText("named").closest(".select-none")).toBeNull();
  });

  it("leaves a single resource's log as it was: no resource label", () => {
    render(
      <LogLineList
        lines={[line({ resource: "srv-web", message: "service line" })]}
      />,
    );
    expect(screen.getByText("service line")).toBeInTheDocument();
    expect(screen.queryByText("[storefront]")).not.toBeInTheDocument();
    expect(screen.queryByText("[srv-web]")).not.toBeInTheDocument();
  });

  // Render's LogLineFieldLabel (w4/822): hovering a label shows the
  // resource's name and id, which tells apart two resources of one name.
  it("shows the resource's name and id on hover, keeping its link", async () => {
    const user = userEvent.setup();
    render(
      <LogLineList
        resourceLabels={resourceLabels(RESOURCES)}
        lines={[line({ resource: "srv-web", message: "web line" })]}
      />,
    );
    const link = screen.getByRole("link", { name: "[storefront]" });
    // No tooltip machinery in a row until its label is hovered.
    expect(link).not.toHaveAttribute("data-state");
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
    await user.hover(link);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      /^storefront \(srv-web\)$/,
    );
    expect(screen.getByRole("link", { name: "[storefront]" })).toHaveAttribute(
      "href",
      "/services/srv-web",
    );
  });

  it.each([
    ["a resource with no name", "srv-1", [{ id: "srv-1", name: "" }]],
    ["a resource the page has not named", "srv-new", []],
  ])("shows %s by its id alone", async (_, id, named) => {
    const user = userEvent.setup();
    render(
      <LogLineList
        resourceLabels={resourceLabels(
          named.map((r) => ({
            ...r,
            type: "web_service",
            environmentId: null,
          })),
        )}
        lines={[line({ resource: id, message: "a line" })]}
      />,
    );
    await user.hover(screen.getByText(`[${id}]`));
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      new RegExp(`^${id}$`),
    );
  });

  it("opens the tooltip for the keyboard and keeps the label focused", async () => {
    render(
      <LogLineList
        resourceLabels={resourceLabels(RESOURCES)}
        lines={[line({ resource: "srv-web", message: "web line" })]}
      />,
    );
    act(() => screen.getByRole("link", { name: "[storefront]" }).focus());
    // The focused line opens its time card too, so the label's own tooltip
    // is the one it is described by. Mounting the tooltip remounted the
    // label: the focus is on the new one.
    const link = screen.getByRole("link", { name: "[storefront]" });
    const described = await waitFor(() => {
      expect(link).toHaveAttribute("aria-describedby");
      return link.getAttribute("aria-describedby")!;
    });
    expect(document.getElementById(described)).toHaveTextContent(
      /^storefront \(srv-web\)$/,
    );
    expect(link).toHaveFocus();
  });

  // Render's LogLineFieldLabel tooltip is `position: "auto"`: floating-ui's
  // `autoPlacement`, the side with the most room (w4/856).
  describe("on a phone, the label low on the screen", () => {
    let restore: () => void;
    beforeEach(() => {
      restore = phoneLayout();
    });
    afterEach(() => restore());

    const labelTooltip = async () => {
      const link = screen.getByRole("link", { name: "[storefront]" });
      const id = await waitFor(() => {
        expect(link).toHaveAttribute("aria-describedby");
        return link.getAttribute("aria-describedby")!;
      });
      return document.getElementById(id)!;
    };

    it("opens the tooltip above, where the room is", async () => {
      const user = userEvent.setup();
      render(
        <LogLineList
          resourceLabels={resourceLabels(RESOURCES)}
          lines={[line({ resource: "srv-web", message: "web line" })]}
        />,
      );
      await user.hover(screen.getByRole("link", { name: "[storefront]" }));
      const tooltip = await labelTooltip();
      await waitFor(() => expect(tooltip).toHaveAttribute("data-side", "top"));
    });

    it("opens it below the time card the keyboard's line opens above", async () => {
      render(
        <LogLineList
          resourceLabels={resourceLabels(RESOURCES)}
          lines={[line({ resource: "srv-web", message: "web line" })]}
        />,
      );
      act(() => screen.getByRole("link", { name: "[storefront]" }).focus());
      const card = await screen.findByText("Timestamp:");
      expect(card.closest("[data-side]")).toHaveAttribute("data-side", "top");
      const tooltip = await labelTooltip();
      await waitFor(() =>
        expect(tooltip).toHaveAttribute("data-side", "bottom"),
      );
    });
  });

  it("names a resource without a name by its id", () => {
    const labels = resourceLabels([
      { id: "srv-1", name: "", type: "web_service", environmentId: null },
    ]);
    expect(labels.get("srv-1")?.name).toBe("srv-1");
  });
});

// jsdom lays nothing out. A 390 x 800 screen with the label and its line's
// time 600 px down, the label's tooltip 300 x 28 and the time card 300 x 120;
// everything else keeps the virtual list's geometry.
function phoneLayout(): () => void {
  const root = document.documentElement;
  Object.defineProperties(root, {
    clientWidth: { configurable: true, value: 390 },
    clientHeight: { configurable: true, value: 800 },
  });
  const rect = (left: number, width: number) =>
    DOMRect.fromRect({ x: left, y: 600, width, height: 20 });
  const spies = [
    vi
      .spyOn(Element.prototype, "getBoundingClientRect")
      .mockImplementation(function (this: Element) {
        if (this.matches("a[href='/services/srv-web']")) return rect(150, 100);
        if (this.matches("time")) return rect(60, 80);
        return DOMRect.fromRect();
      }),
    tooltipSize("offsetWidth", { card: 300, label: 300 }),
    tooltipSize("offsetHeight", { card: 120, label: 28 }),
  ];
  return () => {
    spies.forEach((spy) => spy.mockRestore());
    const own = root as unknown as Record<string, unknown>;
    delete own.clientWidth;
    delete own.clientHeight;
  };
}

function tooltipSize(
  prop: "offsetWidth" | "offsetHeight",
  size: { card: number; label: number },
) {
  const base = Object.getOwnPropertyDescriptor(
    HTMLElement.prototype,
    prop,
  )!.get!;
  return vi
    .spyOn(HTMLElement.prototype, prop, "get")
    .mockImplementation(function (this: HTMLElement) {
      if (this.dataset.slot !== "tooltip-content") return base.call(this);
      // The time card lists its rows in a `dl`.
      return this.querySelector("dl") ? size.card : size.label;
    });
}
