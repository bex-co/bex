import { describe, it, expect, vi, beforeEach, beforeAll } from "vitest";
import { render, screen, fireEvent, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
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

// The service's verified domains (Render's ServerVerifiedDomains, w4/817):
// undefined until the read answers.
let verifiedDomains: readonly string[] | undefined;
const verifiedDomainsAsked = vi.fn();
vi.mock("../../hooks/use-verified-domains", () => ({
  useVerifiedDomains: (id: string, options?: { skip?: boolean }) => {
    verifiedDomainsAsked(id, options);
    return options?.skip ? undefined : verifiedDomains;
  },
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
    displayInstanceId?: boolean;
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
        displayInstanceId={over.displayInstanceId}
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
  verifiedDomains = undefined;
  verifiedDomainsAsked.mockClear();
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

  // w4/607: the panel was an unnamed dialog.
  it("names the Filters panel for assistive technology", async () => {
    const user = userEvent.setup();
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByRole("dialog", { name: "Filters" })).toBeInTheDocument();
  });

  // w6/m131/t003. The request-log outage was invisible because the Method
  // dropdown kept offering GET/POST/PUT/PATCH/DELETE from the static fallback
  // while discovery authoritatively returned []. Every one of those five
  // selected to an empty page that read as "this service had no traffic".
  // A value the store says was never produced must not be offered. Method
  // and level answer Render's fixed lists since w6/344; a status code is
  // still the lines' own.
  it("drops the static fallbacks once discovery answers with no values", async () => {
    const user = userEvent.setup();
    discoveryResolved = true; // the store answered: this App produced none
    discovered.mockReturnValue([]);
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Status code"));
    for (const status of ["2xx", "3xx", "4xx", "5xx"]) {
      expect(
        screen.queryByRole("option", { name: status }),
      ).not.toBeInTheDocument();
    }
  });

  // w6/344: discovery answers Render's nine methods and eight levels, and
  // the pickers list them in Render's order.
  it("lists Render's methods and levels in Render's order", async () => {
    const user = userEvent.setup();
    discoveryResolved = true;
    discovered.mockImplementation((label: string) =>
      label === "method"
        ? [
            "GET",
            "HEAD",
            "POST",
            "PUT",
            "DELETE",
            "CONNECT",
            "OPTIONS",
            "TRACE",
            "PATCH",
          ]
        : label === "level"
          ? [
              "debug",
              "info",
              "notice",
              "warning",
              "error",
              "critical",
              "alert",
              "emergency",
            ]
          : [],
    );
    renderBar();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    await user.click(screen.getByLabelText("Method"));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "All methods",
      "GET",
      "HEAD",
      "POST",
      "PUT",
      "DELETE",
      "CONNECT",
      "OPTIONS",
      "TRACE",
      "PATCH",
    ]);
    await user.keyboard("{Escape}");
    await user.click(screen.getByLabelText("Level"));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "All levels",
      "debug",
      "info",
      "notice",
      "warning",
      "error",
      "critical",
      "alert",
      "emergency",
    ]);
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
    // Every picker narrows by the same search (a host: chip's values too,
    // read only while it is typed: log-filter-bar-discovery.test.tsx).
    for (const label of ["level", "method", "statusCode", "instance"]) {
      expect(discovered).toHaveBeenCalledWith(
        label,
        expect.objectContaining({
          lineFilters: { text: "boom", path: "", host: "" },
        }),
      );
    }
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

  it("draws each active structured filter as a chip in the search box, cleared by its ✕ (w4/m887)", () => {
    const { onChange } = renderBar({
      filters: { level: "error", statusCode: "5xx" },
    });
    const box = screen
      .getByLabelText("Search logs")
      .closest<HTMLElement>("[data-log-search]")!;
    expect(
      within(box).getByRole("button", { name: "level: error" }),
    ).toBeInTheDocument();
    expect(
      within(box).getByRole("button", { name: "status_code: 5xx" }),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText("Remove level filter"));
    expect(onChange).toHaveBeenCalledWith({ level: "" });
    expect(onChange).not.toHaveBeenCalledWith({ statusCode: "" });
  });

  it("names an instance chip by its slug, its full value inspectable, and removes only it (w4/324)", () => {
    const instance = "srv-db8tm129cl7s73ae4cm0-n0dcsp78kvbge9eodeos";
    const { onChange } = renderBar({ filters: { level: "error", instance } });
    // The slug a log row shows (Render's chip shows the id's last part); the
    // whole id stays in the tooltip.
    const chip = screen.getByRole("button", { name: "instance: n0dcs" });
    expect(chip).toHaveAttribute("title", `instance: ${instance}`);
    fireEvent.click(screen.getByLabelText("Remove instance filter"));
    expect(onChange).toHaveBeenCalledWith({ instance: "" });
    expect(onChange).not.toHaveBeenCalledWith({ level: "" });
  });

  it("offers the fields of the picked log type, a request view's host by the service's own domains (w4/m887, w4/817)", async () => {
    const user = userEvent.setup();
    verifiedDomains = ["web.onbex.co", "example.com", "www.example.com"];
    renderBar({ filters: { type: LOG_TYPE_REQUEST } });
    await user.click(screen.getByLabelText("Search logs"));
    expect(
      within(screen.getByRole("listbox", { name: "Add a filter" }))
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual([
      "level:info, debug, warning, error, ...",
      "method:GET, POST, PATCH, DELETE, ...",
      "status_code:200, 404, 500, ...",
      "host:web.onbex.co, example.com, ...",
      "path:/, /index.html, ...",
      "instance:lqtnn, 22nrk, sn5g9, jjfpc, ...",
    ]);
  });

  it("offers only level and instance on Application logs and where request logs are not offered", async () => {
    const user = userEvent.setup();
    const fields = async () => {
      await user.click(screen.getByLabelText("Search logs"));
      return within(screen.getByRole("listbox", { name: "Add a filter" }))
        .getAllByRole("option")
        .map((option) => option.textContent?.split(":")[0]);
    };
    const app = render(
      <LogFilterBar
        resource="web"
        filters={{ ...EMPTY_LOG_FILTERS, type: LOG_TYPE_APP }}
        onChange={vi.fn()}
      />,
    );
    expect(await fields()).toEqual(["level", "instance"]);
    app.unmount();
    // All logs on a plan without request logs carries application lines only.
    const locked = render(
      <LogFilterBar
        resource="web"
        filters={EMPTY_LOG_FILTERS}
        onChange={vi.fn()}
        requestLogsLocked
      />,
    );
    expect(await fields()).toEqual(["level", "instance"]);
    locked.unmount();
    render(
      <LogFilterBar
        resource="worker"
        filters={EMPTY_LOG_FILTERS}
        onChange={vi.fn()}
        servesRequests={false}
      />,
    );
    expect(await fields()).toEqual(["level", "instance"]);
  });

  it("types level:error into a chip that filters the view, and Backspace removes it (w4/m887)", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    function Bar() {
      const [filters, setFilters] = useState(EMPTY_LOG_FILTERS);
      return (
        <LogFilterBar
          resource="web"
          filters={filters}
          onChange={(patch) => {
            onChange(patch);
            setFilters((previous) => ({ ...previous, ...patch }));
          }}
        />
      );
    }
    render(<Bar />);
    const search = screen.getByLabelText("Search logs");
    await user.click(search);
    await user.keyboard("level:");
    // The field left the text for a chip whose value is typed next.
    expect(search).toHaveValue("");
    const value = screen.getByRole("textbox", {
      name: "Value of the level filter",
    });
    expect(value).toHaveFocus();
    // Its menu lists the levels the bar knows.
    expect(
      within(
        screen.getByRole("listbox", { name: "Common filter values" }),
      ).getByRole("option", { name: "error" }),
    ).toBeInTheDocument();
    await user.keyboard("error{Enter}");
    expect(onChange).toHaveBeenLastCalledWith({ level: "error" });
    expect(
      screen.getByRole("button", { name: "level: error" }),
    ).toBeInTheDocument();
    expect(search).toHaveFocus();
    await user.keyboard("{Backspace}");
    expect(onChange).toHaveBeenLastCalledWith({ level: "" });
    expect(screen.queryByRole("button", { name: "level: error" })).toBeNull();
  });

  it("emits a text patch from the search box", () => {
    const { onChange } = renderBar();
    fireEvent.change(screen.getByLabelText("Search logs"), {
      target: { value: "boom" },
    });
    expect(onChange).not.toHaveBeenCalled();
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
    expect(onChange).toHaveBeenCalledExactlyOnceWith({ text: "boom" });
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

  // w3-routine/343: the button turns off once nothing is left to clear.
  it("takes the keyboard to the first filter after Clear filters", async () => {
    const user = userEvent.setup();
    function Bar() {
      const [filters, setFilters] = useState<LogFilters>({
        ...EMPTY_LOG_FILTERS,
        level: "error",
      });
      return (
        <LogFilterBar
          resource="web"
          filters={filters}
          onChange={(patch) => setFilters((now) => ({ ...now, ...patch }))}
        />
      );
    }
    render(<Bar />);
    await user.click(screen.getByRole("button", { name: /Filters/ }));
    const clear = screen.getByRole("button", { name: "Clear filters" });
    await press(user, clear);
    expect(clear).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Level" })).toHaveFocus();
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

// w3-routine/201, w4/817: Render's Logs page reads the service's verified
// domains (`ServerVerifiedDomains`) and names them in the host filter's example
// (`formatLabelValue`), whatever traffic the window holds.
describe("LogFilterBar Request host hint (w3-routine/201, w4/817)", () => {
  const placeholder = async () => {
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Filters" }));
    return screen.getByLabelText("Request host").getAttribute("placeholder");
  };

  it("names a service's domains while its window holds no request lines", async () => {
    discoveryResolved = true;
    discovered.mockReturnValue([]);
    verifiedDomains = ["web.onbex.co"];
    renderBar();
    expect(await placeholder()).toBe("web.onbex.co");
    expect(verifiedDomainsAsked).toHaveBeenCalledWith("web", { skip: false });
  });

  it("names the service's domains, not the hosts its requests used", async () => {
    discoveryResolved = true;
    discovered.mockImplementation((label: string) =>
      label === "host" ? ["198.51.100.7", "stale.example.com"] : [],
    );
    verifiedDomains = ["web.onbex.co"];
    renderBar();
    expect(await placeholder()).toBe("web.onbex.co");
  });

  it("keeps the generic placeholder until the domains are read", async () => {
    renderBar();
    expect(await placeholder()).toBe("Filter by host");
  });

  it("keeps the generic placeholder for a service with no domain", async () => {
    verifiedDomains = [];
    renderBar();
    expect(await placeholder()).toBe("Filter by host");
  });

  it("shows only the first of two domains, as Render's formatLabelValue does", async () => {
    verifiedDomains = ["web.onbex.co", "api.example.com"];
    renderBar();
    expect(await placeholder()).toBe("web.onbex.co");
  });

  it("shows the first two domains and '...' when there are more", async () => {
    verifiedDomains = ["web.onbex.co", "example.com", "www.example.com"];
    renderBar();
    expect(await placeholder()).toBe("web.onbex.co, example.com, ...");
  });

  it("reads no domains or hosts for a service that serves no public requests", () => {
    discovered.mockClear();
    renderBar({ servesRequests: false });
    expect(discovered).not.toHaveBeenCalledWith("host", expect.anything());
    expect(verifiedDomainsAsked).toHaveBeenCalledWith("web", { skip: true });
  });
});

// w35/m935, w38/m1054: cron jobs and one-off jobs pass displayInstanceId={false}
// (Render's `shouldDisplayInstanceId: false`), skipping instance discovery,
// hiding the instance filter from both the search menu and the Filters popover,
// and ignoring any incoming instance filter value.
describe("LogFilterBar without instance filter (w35/m935, w38/m1054)", () => {
  it("skips instance label discovery, offers level: alone, and hides the Instance picker when displayInstanceId is false", async () => {
    const user = userEvent.setup();
    discovered.mockClear();
    renderBar({ servesRequests: false, displayInstanceId: false });

    expect(discovered).not.toHaveBeenCalledWith("instance", expect.anything());
    expect(discovered).toHaveBeenCalledWith("level", expect.anything());

    await user.click(screen.getByPlaceholderText("Search logs"));
    expect(screen.getByRole("option", { name: /^level:/ })).toBeInTheDocument();
    expect(
      screen.queryByRole("option", { name: /^instance:/ }),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(screen.getByRole("combobox", { name: "Level" })).toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Instance" }),
    ).not.toBeInTheDocument();
  });

  it("ignores incoming instance filter state when displayInstanceId is false", () => {
    renderBar({
      servesRequests: false,
      displayInstanceId: false,
      filters: { instance: "pod-hidden" },
    });
    expect(screen.queryByText(/pod-hidden/)).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Filters" })).toHaveTextContent(
      /^Filters$/,
    );
  });
});
