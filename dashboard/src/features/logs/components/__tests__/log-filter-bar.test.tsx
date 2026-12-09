import { describe, it, expect, vi, beforeEach, beforeAll } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { LogFilterBar } from "../log-filter-bar";
import { serverRendered } from "@/test/hydration";
import type { RangeBound } from "@/features/metrics/lib/range";
import {
  EMPTY_LOG_FILTERS,
  LOG_TYPE_APP,
  LOG_TYPE_REQUEST,
  type LogFilters,
  withoutRequestFilters,
} from "../../types";
import type { LogLineFilters } from "../../hooks/use-log-label-values";

// Radix Select uses the Pointer Capture API jsdom doesn't implement — same
// polyfill the registry-credential and create-wizard select tests carry.
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

// The dropdowns discover values over Apollo — stub the hook.
const discovered = vi.fn(
  (
    _label: string,
    _options?: { skip?: boolean; lineFilters?: LogLineFilters },
  ) => [] as string[],
);
// Whether discovery ANSWERED. Default false = the store is unavailable, which
// is the state the pre-existing cases were written against (fallbacks shown).
let discoveryResolved = false;
const resolvedDiscovery = () => discoveryResolved;
vi.mock("../../hooks/use-log-label-values", () => ({
  useLogLabelDiscovery: (
    _resource: string,
    label: string,
    options?: { skip?: boolean; lineFilters?: LogLineFilters },
  ) => ({
    values: options?.skip ? [] : discovered(label, options),
    resolved: resolvedDiscovery(),
  }),
  useLogLabelValues: (
    _resource: string,
    label: string,
    options?: { skip?: boolean },
  ) => (options?.skip ? [] : discovered(label, options)),
}));

// The locked Request logs tooltip links to the plan page (w3/122); render the
// router Link as its anchor.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));

// The plan's log window (w9/m389) is its own query; the bar asks for it.
const retention: { bound: RangeBound | undefined } = { bound: undefined };
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => retention.bound,
}));

function renderBar(
  over: {
    filters?: Partial<LogFilters>;
    lineFilters?: LogLineFilters;
    liveTailDisabled?: boolean;
    servesRequests?: boolean;
    requestLogsLocked?: boolean;
  } = {},
) {
  const onChange = vi.fn();
  const onRangeChange = vi.fn();
  const filters: LogFilters = { ...EMPTY_LOG_FILTERS, ...over.filters };
  render(
    <>
      <LogFilterBar
        resource="web"
        filters={filters}
        lineFilters={over.lineFilters}
        onChange={onChange}
        onRangeChange={onRangeChange}
        liveTailDisabled={over.liveTailDisabled}
        liveTailReasonId={over.liveTailDisabled ? "why" : undefined}
        servesRequests={over.servesRequests}
        requestLogsLocked={over.requestLogsLocked}
      />
      <p id="why">the reason</p>
    </>,
  );
  return { onChange, onRangeChange };
}

beforeEach(() => {
  discovered.mockReturnValue([]);
  discoveryResolved = false;
  retention.bound = undefined;
});

describe("LogFilterBar (w5/008, simplified w7/m42)", () => {
  it("keeps the primary toolbar minimal: type + search + range + Filters, no Live switch", () => {
    renderBar();
    expect(screen.getByLabelText("Log type")).toBeInTheDocument();
    expect(screen.getByLabelText("Search logs")).toBeInTheDocument();
    expect(screen.getByLabelText("Log history range")).toBeInTheDocument();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.getByRole("button", { name: "Filters" })).toBeInTheDocument();
    // The structured filters are behind the popover, not always visible.
    expect(screen.queryByLabelText("Level")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Method")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Status code")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Instance")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Request path")).not.toBeInTheDocument();
  });

  // w6/m131/t003. The request-log outage was invisible because the Method
  // dropdown kept offering GET/POST/PUT/PATCH/DELETE from the static fallback
  // while discovery authoritatively returned []. Every one of those five
  // selected to an empty page that read as "this service had no traffic".
  // A value the store says was never produced must not be offered.
  // w4/607: the panel was an unnamed dialog.
  it("names the Filters panel for assistive technology", async () => {
    const user = userEvent.setup();
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByRole("dialog", { name: "Filters" })).toBeInTheDocument();
  });

  it("drops the static fallbacks once discovery answers with no values", async () => {
    const user = userEvent.setup();
    discoveryResolved = true; // the store answered: this App produced none
    discovered.mockReturnValue([]);
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Method"));
    for (const method of ["GET", "POST", "PUT", "PATCH", "DELETE"]) {
      expect(
        screen.queryByRole("option", { name: method }),
      ).not.toBeInTheDocument();
    }
  });

  it("keeps the static fallbacks when discovery is unavailable, not empty", async () => {
    const user = userEvent.setup();
    discoveryResolved = false; // no store wired => 503, so we could not ask
    discovered.mockReturnValue([]);
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Method"));
    expect(screen.getByRole("option", { name: "GET" })).toBeInTheDocument();
  });

  it("offers exactly the discovered values when the store answers with some", async () => {
    const user = userEvent.setup();
    discoveryResolved = true;
    discovered.mockImplementation((label: string) =>
      label === "method" ? ["GET", "POST"] : [],
    );
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Method"));
    expect(screen.getByRole("option", { name: "GET" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "POST" })).toBeInTheDocument();
    // Still merged on top of the fallback list, which GET/POST already cover.
    expect(screen.queryByRole("option", { name: "PATCH" })).toBeInTheDocument();
  });

  // w4/m883: as Render's pickers do, they list the values of the lines the
  // search matches — here only the 500 line says boom.
  it("lists only the status codes of the request lines a search matches", async () => {
    const user = userEvent.setup();
    discoveryResolved = true;
    discovered.mockImplementation((label, options) => {
      if (label !== "statusCode") return [];
      return options?.lineFilters?.text === "boom"
        ? ["500"]
        : ["200", "404", "500"];
    });
    renderBar({ lineFilters: { text: "boom", path: "", host: "" } });
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Status code"));
    expect(screen.getByRole("option", { name: "500" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "200" })).toBeNull();
    expect(screen.queryByRole("option", { name: "404" })).toBeNull();
    // Every picker narrows by the same search; the host hint does not.
    for (const label of ["level", "method", "statusCode", "instance"]) {
      expect(discovered).toHaveBeenCalledWith(
        label,
        expect.objectContaining({
          lineFilters: { text: "boom", path: "", host: "" },
        }),
      );
    }
    expect(discovered).not.toHaveBeenCalledWith(
      "host",
      expect.objectContaining({ lineFilters: expect.anything() }),
    );
  });

  it("keeps a picked value the search's lines no longer carry", async () => {
    const user = userEvent.setup();
    discoveryResolved = true;
    discovered.mockImplementation((label) =>
      label === "method" ? ["POST"] : [],
    );
    renderBar({
      filters: { method: "OPTIONS" },
      lineFilters: { text: "boom", path: "", host: "" },
    });
    await user.click(screen.getByRole("button", { name: /Filters/ }));
    expect(screen.getByLabelText("Method")).toHaveTextContent("OPTIONS");
  });

  it("reveals the structured filter controls inside the Filters popover", async () => {
    const user = userEvent.setup();
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByLabelText("Level")).toBeInTheDocument();
    expect(screen.getByLabelText("Method")).toBeInTheDocument();
    expect(screen.getByLabelText("Status code")).toBeInTheDocument();
    expect(screen.getByLabelText("Instance")).toBeInTheDocument();
    expect(screen.getByLabelText("Request path")).toBeInTheDocument();
  });

  it("emits a path patch as the user types in the popover", async () => {
    const user = userEvent.setup();
    const { onChange } = renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    fireEvent.change(screen.getByLabelText("Request path"), {
      target: { value: "/api" },
    });
    expect(onChange).toHaveBeenCalledWith({ path: "/api" });
  });

  it("emits a level patch from the popover's dropdown", async () => {
    const user = userEvent.setup();
    const { onChange } = renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Level"));
    await user.click(screen.getByRole("option", { name: "error" }));
    expect(onChange).toHaveBeenCalledWith({ level: "error" });
  });

  // w3/086: an App line stores Render's eight levels, so the Level choices
  // are Render's eight, in its order, with a discovered `unknown` after them.
  it("offers Render's eight levels, then the discovered ones", async () => {
    const user = userEvent.setup();
    discoveryResolved = true;
    discovered.mockImplementation((label: string) =>
      label === "level" ? ["info", "unknown", "notice"] : [],
    );
    const { onChange } = renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Level"));
    const options = screen
      .getAllByRole("option")
      .map((option) => option.textContent);
    expect(options.slice(options.indexOf("debug"))).toEqual([
      "debug",
      "info",
      "notice",
      "warning",
      "error",
      "critical",
      "alert",
      "emergency",
      "unknown",
    ]);
    await user.click(screen.getByRole("option", { name: "notice" }));
    expect(onChange).toHaveBeenCalledWith({ level: "notice" });
  });

  it("shows an active-filter count badge on the Filters trigger", () => {
    renderBar({ filters: { level: "error", path: "/api" } });
    const trigger = screen.getByRole("button", { name: /Filters/ });
    expect(trigger).toHaveTextContent("2");
  });

  it("renders active structured filters as chips and clears one via its ✕", () => {
    const { onChange } = renderBar({
      filters: { level: "error", statusCode: "5xx" },
    });
    expect(screen.getByText("Level: error")).toBeInTheDocument();
    expect(screen.getByText("Status code: 5xx")).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText("Remove Level filter"));
    expect(onChange).toHaveBeenCalledWith({ level: "" });
    expect(onChange).not.toHaveBeenCalledWith({ statusCode: "" });
  });

  it("keeps a long chip's full value inspectable and removes only it (w4/324)", () => {
    const instance = "srv-db8tm129cl7s73ae4cm0-n0dcsp78kvbge9eodeos";
    const { onChange } = renderBar({ filters: { level: "error", instance } });
    // The chip ellipsizes on a phone (a real-browser measurement: 406px → the
    // 358px row); the value itself is never shortened.
    const label = screen.getByText(`Instance: ${instance}`);
    expect(label).toHaveAttribute("title", `Instance: ${instance}`);
    fireEvent.click(screen.getByLabelText("Remove Instance filter"));
    expect(onChange).toHaveBeenCalledWith({ instance: "" });
    expect(onChange).not.toHaveBeenCalledWith({ level: "" });
  });

  it("emits a text patch from the search box", () => {
    const { onChange } = renderBar();
    fireEvent.change(screen.getByLabelText("Search logs"), {
      target: { value: "boom" },
    });
    expect(onChange).toHaveBeenCalledWith({ text: "boom" });
  });

  // Live tail is the range picker's first entry (w3/m537), and the presets
  // are Render's log ranges, without Metrics' 30m and 12h (w3/100).
  it("lists Live tail first in the range, then Render's log ranges and Custom, and picks it", async () => {
    const user = userEvent.setup();
    const { onRangeChange } = renderBar();
    await user.click(screen.getByLabelText("Log history range"));
    const options = screen.getAllByRole("option").map((o) => o.textContent);
    expect(options).toEqual([
      "Live tail",
      "Last hour",
      "Last 4 hours",
      "Last 24 hours",
      "Last 2 days",
      "Last 7 days",
      "Last 14 days",
      "Last 30 days",
      "Custom…",
    ]);
    await user.click(screen.getByRole("option", { name: "Live tail" }));
    expect(onRangeChange).toHaveBeenCalledWith({ id: "live" });
  });

  it("disables Live tail, described by its reason, where the tail cannot run", async () => {
    const user = userEvent.setup();
    renderBar({ liveTailDisabled: true });
    await user.click(screen.getByLabelText("Log history range"));
    const live = screen.getByRole("option", { name: "Live tail" });
    expect(live).toHaveAttribute("aria-disabled", "true");
    expect(live).toHaveAccessibleDescription("the reason");
  });
});

describe("LogFilterBar active custom range (w4/245)", () => {
  it("edits the custom window in place without touching search", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const onRangeChange = vi.fn();
    const start = new Date("2026-10-10T17:45").toISOString();
    render(
      <LogFilterBar
        resource="web"
        filters={{ ...EMPTY_LOG_FILTERS, text: "qa-a129|alpha|" }}
        onChange={onChange}
        range={{
          id: "custom",
          startTime: start,
          endTime: new Date("2026-10-10T17:46").toISOString(),
          resolutionSeconds: 60,
        }}
        onRangeChange={onRangeChange}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit custom range" }));
    expect(screen.getByLabelText("Start")).toHaveValue("2026-10-10T17:45");
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-10-10T17:47" },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));

    expect(onRangeChange).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "custom",
        startTime: start,
        endTime: new Date("2026-10-10T17:47").toISOString(),
      }),
    );
    expect(onChange).not.toHaveBeenCalled();
  });
});

// w4/m219 (a838): text typed into the server-rendered log search before
// handlers attach is wiped by hydration.
it("keeps the log search uneditable until hydration (w4/m219)", async () => {
  function Bar() {
    const [filters, setFilters] = useState<LogFilters>(EMPTY_LOG_FILTERS);
    return (
      <LogFilterBar
        resource="web"
        filters={filters}
        onChange={(patch) => setFilters((prev) => ({ ...prev, ...patch }))}
      />
    );
  }
  const { hydrate, getByLabelText } = serverRendered(<Bar />);
  const search = () => getByLabelText<HTMLInputElement>("Search logs");
  expect(search().disabled).toBe(true);
  await hydrate();
  expect(search().disabled).toBe(false);
  await userEvent.type(search(), "timeout");
  expect(search().value).toBe("timeout");
});

// w4/613: a worker, cron job or private service gets no public requests, so
// it is offered no request log type and no request-line filters.
describe("LogFilterBar without request logs", () => {
  it("draws no type dropdown and no method, status, path or host filter (w3/122)", async () => {
    renderBar({ servesRequests: false });
    // Render's dropdown is not drawn for a resource with one log type.
    expect(screen.queryByRole("combobox", { name: "Log type" })).toBeNull();
    expect(screen.queryByText("Application logs")).toBeNull();
    // Its search takes the type's column on a phone.
    expect(
      screen.getByLabelText("Search logs").parentElement!.className,
    ).toContain("max-sm:col-span-2");
    await userEvent.click(screen.getByRole("button", { name: /filters/i }));
    expect(screen.getByText("Level")).toBeInTheDocument();
    expect(screen.getByText("Instance")).toBeInTheDocument();
    for (const label of [
      "Method",
      "Status code",
      "Request path",
      "Request host",
    ]) {
      expect(screen.queryByText(label)).toBeNull();
    }
  });

  it("reads a stale request-type link as application logs, without request filters", () => {
    expect(
      withoutRequestFilters({
        ...EMPTY_LOG_FILTERS,
        type: LOG_TYPE_REQUEST,
        level: "error",
        method: "GET",
        statusCode: "500",
        path: "/api",
        host: "web.onbex.co",
      }),
    ).toEqual({ ...EMPTY_LOG_FILTERS, type: LOG_TYPE_APP, level: "error" });
  });
});

// w3/122: Render's dropdown disables a type outside its plan's tiers behind
// an upgrade tooltip (`Requires a Pro plan or higher.`, Upgrade your plan).
describe("LogFilterBar on a plan without request logs", () => {
  const upgradeWords = "Requires a Pro plan or higher.";

  it("lists Request logs disabled, its tooltip linking to the plan page", async () => {
    const user = userEvent.setup();
    const { onChange } = renderBar({ requestLogsLocked: true });
    const picker = screen.getByRole("combobox", { name: "Log type" });
    expect(
      screen.getByLabelText("Search logs").parentElement!.className,
    ).not.toContain("max-sm:col-span-2");
    await user.click(picker);
    expect(
      screen
        .getAllByRole("option")
        .map((option) => [
          option.textContent,
          option.getAttribute("aria-disabled") === "true",
        ]),
    ).toEqual([
      ["All logs", false],
      ["Application logs", false],
      ["Request logs", true],
    ]);
    const request = screen.getByRole("option", { name: "Request logs" });
    expect(request).toHaveAccessibleDescription(upgradeWords);
    // Hovering its row opens Render's tooltip.
    await user.hover(request.parentElement!);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip).toHaveTextContent(`${upgradeWords} Upgrade your plan`);
    const upgrade = screen.getAllByRole("link", { name: "Upgrade your plan" });
    expect(upgrade[0]).toHaveAttribute("href", "/billing/update-plan");
    // Choosing it does nothing.
    fireEvent.click(request);
    expect(onChange).not.toHaveBeenCalled();
  });

  it("opens the tooltip on a tap, as a touch screen has no hover", async () => {
    renderBar({ requestLogsLocked: true });
    await userEvent.click(screen.getByRole("combobox", { name: "Log type" }));
    const request = screen.getByRole("option", { name: "Request logs" });
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.click(request.parentElement!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(upgradeWords);
  });

  it("keeps Request logs enabled where the plan has them or is unknown", async () => {
    renderBar();
    await userEvent.click(screen.getByRole("combobox", { name: "Log type" }));
    expect(
      screen.getByRole("option", { name: "Request logs" }),
    ).not.toHaveAttribute("aria-disabled");
  });
});

describe("LogFilterBar Filters panel", () => {
  it("clears every structured filter at once and closes on Done", async () => {
    const user = userEvent.setup();
    const { onChange } = renderBar({
      filters: { level: "error", instance: "web-1", text: "timeout" },
    });
    await user.click(screen.getByRole("button", { name: /Filters/ }));
    const panel = screen.getByRole("dialog", { name: "Filters" });
    expect(panel).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Clear filters" }));
    // The structured filters only: the search and log type stay.
    expect(onChange).toHaveBeenCalledWith({
      level: "",
      instance: "",
      method: "",
      statusCode: "",
      path: "",
      host: "",
    });

    await user.click(screen.getByRole("button", { name: "Done" }));
    expect(
      screen.queryByRole("dialog", { name: "Filters" }),
    ).not.toBeInTheDocument();
  });

  it("has nothing to clear while no structured filter is set", async () => {
    const user = userEvent.setup();
    renderBar();
    await user.click(screen.getByRole("button", { name: /Filters/ }));
    expect(
      screen.getByRole("button", { name: "Clear filters" }),
    ).toBeDisabled();
  });
});

// w3-routine/201: Render's `ServerVerifiedDomains` hints the web service's own
// verified domains in the Request host filter instead of a generic placeholder.
describe("LogFilterBar Request host placeholder (w3-routine/201)", () => {
  it("falls back to the generic placeholder when no verified domains are available", async () => {
    const user = userEvent.setup();
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByLabelText("Request host")).toHaveAttribute(
      "placeholder",
      "Filter by host",
    );
  });

  it("shows a single verified domain as the placeholder", async () => {
    const user = userEvent.setup();
    discovered.mockImplementation((label: string) =>
      label === "host" ? ["web.onbex.co"] : [],
    );
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByLabelText("Request host")).toHaveAttribute(
      "placeholder",
      "web.onbex.co",
    );
  });

  it("joins two verified domains with a comma and ignores blank/duplicate entries", async () => {
    const user = userEvent.setup();
    discovered.mockImplementation((label: string) =>
      label === "host"
        ? ["", "web.onbex.co", "web.onbex.co", "api.example.com"]
        : [],
    );
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByLabelText("Request host")).toHaveAttribute(
      "placeholder",
      "web.onbex.co, api.example.com",
    );
  });

  it("shows the first two verified domains followed by ', ...' when more than two exist", async () => {
    const user = userEvent.setup();
    discovered.mockImplementation((label: string) =>
      label === "host"
        ? ["web.onbex.co", "api.example.com", "www.example.com"]
        : [],
    );
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByLabelText("Request host")).toHaveAttribute(
      "placeholder",
      "web.onbex.co, api.example.com, ...",
    );
  });

  it("skips host discovery for services that do not serve public requests", () => {
    discovered.mockClear();
    renderBar({ servesRequests: false });
    expect(discovered).not.toHaveBeenCalledWith("host", expect.anything());
  });
});
