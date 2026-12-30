import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MetricsFilters } from "../metrics-filters";
import {
  DEFAULT_RANGE_PRESET,
  type CustomRange,
  type RangeSelection,
} from "../../lib/range";
import {
  DEFAULT_SERVICE_METRICS_EVENT_TYPES,
  SERVICE_METRICS_EVENT_TYPE_IDS,
} from "../../lib/service-event-types";

// w7/m427: the Metrics toolbar's range picker reaches back only as far as the
// service's workspace plan keeps metrics, as bex-api's metricsRetention
// reports it: Hobby 7 days, Pro 14, Scale and Enterprise 30 (Render's
// windows). The real hook and picker run here; only the network is faked.

// Radix Select/Dialog lean on APIs jsdom doesn't implement.
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

afterEach(cleanup);

const CUSTOM_RANGE: CustomRange = {
  id: "custom",
  startTime: "2026-12-10T10:10:20Z",
  endTime: "2026-12-28T22:50:40Z",
  resolutionSeconds: 3600,
};

type Upgrade = { plan: string; days: number };
type Retention = { plan: string; days: number; upgrades: Upgrade[] } | null;

const PRO: Upgrade = { plan: "pro", days: 14 };
const SCALE: Upgrade = { plan: "scale", days: 30 };

function mount(
  retention: Retention,
  {
    range = DEFAULT_RANGE_PRESET,
    events = true,
    pickedTypes = DEFAULT_SERVICE_METRICS_EVENT_TYPES,
    onPickedTypesChange = vi.fn(),
    timelineShown = false,
    logsPath,
  }: {
    range?: RangeSelection;
    events?: boolean;
    pickedTypes?: readonly string[];
    onPickedTypesChange?: (picked: string[]) => void;
    timelineShown?: boolean;
    logsPath?: string;
  } = {},
) {
  const onRangeChange = vi.fn();
  const reads: Record<string, unknown>[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          reads.push(operation.variables);
          observer.next({
            data: {
              metricsRetention: retention && {
                __typename: "MetricsRetention",
                ...retention,
                upgrades: retention.upgrades.map((upgrade) => ({
                  __typename: "MetricsRetentionUpgrade",
                  ...upgrade,
                })),
              },
            },
          });
          observer.complete();
        }),
    ),
  });
  render(
    <ApolloProvider client={client}>
      <MetricsFilters
        resource="srv-1"
        range={range}
        onRangeChange={onRangeChange}
        events={
          events
            ? {
                pickedTypes,
                onPickedTypesChange,
                timelineShown,
                onTimelineShownChange: vi.fn(),
              }
            : undefined
        }
        logsPath={logsPath}
      />
    </ApolloProvider>,
  );
  return { onRangeChange, onPickedTypesChange, reads };
}

const WIDE_PRESETS = ["Last 7 days", "Last 14 days", "Last 30 days"];

/** The wide presets the open picker has disabled. */
function disabledPresets(): string[] {
  return WIDE_PRESETS.filter(
    (name) =>
      screen.getByRole("option", { name }).getAttribute("aria-disabled") ===
      "true",
  );
}

describe("MetricsFilters range picker follows the plan's metrics window", () => {
  it.each([
    {
      plan: "hobby",
      retention: { plan: "hobby", days: 7, upgrades: [PRO, SCALE] },
      disabled: ["Last 14 days", "Last 30 days"],
      hint: "Metrics are kept for 7 days on the Hobby plan. The Pro plan keeps 14 days. The Scale plan keeps 30 days.",
    },
    {
      plan: "pro",
      retention: { plan: "pro", days: 14, upgrades: [SCALE] },
      disabled: ["Last 30 days"],
      hint: "Metrics are kept for 14 days on the Pro plan. The Scale plan keeps 30 days.",
    },
    {
      plan: "scale",
      retention: { plan: "scale", days: 30, upgrades: [] },
      disabled: [],
      hint: "Metrics are kept for 30 days on the Scale plan.",
    },
  ])(
    "on $plan disables the presets wider than its window and says what each plan keeps",
    async ({ retention, disabled, hint }) => {
      const user = userEvent.setup();
      const { reads } = mount(retention);
      await waitFor(() => expect(reads).toHaveLength(1));
      expect(reads[0]).toEqual({ resource: "srv-1" });

      await user.click(screen.getByLabelText("Time range"));
      await waitFor(() => expect(screen.getByText(hint)).toBeInTheDocument());
      expect(disabledPresets()).toEqual(disabled);
    },
  );

  it("refuses a custom range that starts before a Hobby workspace's floor", async () => {
    const user = userEvent.setup();
    const { onRangeChange, reads } = mount({
      plan: "hobby",
      days: 7,
      upgrades: [PRO, SCALE],
    });
    await waitFor(() => expect(reads).toHaveLength(1));
    await user.click(screen.getByLabelText("Time range"));
    await waitFor(() => expect(disabledPresets()).toHaveLength(2));
    await user.click(screen.getByRole("option", { name: /Custom/ }));

    const DAY_MS = 24 * 60 * 60 * 1000;
    const localInput = (ms: number) => {
      const d = new Date(ms);
      const pad = (n: number) => String(n).padStart(2, "0");
      return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
    };
    const now = Date.now();
    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: localInput(now - 10 * DAY_MS) },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: localInput(now - 9 * DAY_MS) },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      /^The range must start on or after .+\.$/,
    );
    expect(onRangeChange).not.toHaveBeenCalled();
  });

  it("leaves every preset open where no plan applies", async () => {
    const user = userEvent.setup();
    const { reads } = mount(null);
    await waitFor(() => expect(reads).toHaveLength(1));
    await user.click(screen.getByLabelText("Time range"));
    expect(disabledPresets()).toEqual([]);
    expect(screen.queryByText(/Metrics are kept for/)).not.toBeInTheDocument();
  });
});

// w3/103: Render's cron job Metrics page has the range picker alone.
describe("MetricsFilters without event controls", () => {
  it("draws the range picker with no event filter or timeline toggle", async () => {
    const user = userEvent.setup();
    const { reads } = mount(null, { events: false });
    await waitFor(() => expect(reads).toHaveLength(1));

    expect(screen.getAllByRole("combobox")).toEqual([
      screen.getByLabelText("Time range"),
    ]);
    expect(
      screen.queryByRole("button", { name: /^Filter events/ }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Show event timeline" }),
    ).not.toBeInTheDocument();
    await user.click(screen.getByLabelText("Time range"));
    expect(
      screen.getByRole("option", { name: "Last 12 hours" }),
    ).toBeInTheDocument();
  });

  it("keeps Render's events picker and timeline toggle beside the range picker otherwise", async () => {
    const { reads } = mount(null);
    await waitFor(() => expect(reads).toHaveLength(1));

    expect(screen.getAllByRole("combobox")).toEqual([
      screen.getByLabelText("Time range"),
    ]);
    expect(
      screen.getByRole("button", { name: "Filter events 4" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: "Show event timeline",
        pressed: false,
      }),
    ).toBeInTheDocument();

    cleanup();
    const { reads: openReads } = mount(null, { timelineShown: true });
    await waitFor(() => expect(openReads).toHaveLength(1));
    expect(
      screen.getByRole("button", {
        name: "Hide event timeline",
        pressed: true,
      }),
    ).toBeInTheDocument();
  });
});

// w3-routine/320: at 390 px a custom window was squeezed to "De…" or nothing
// between its Edit button and the event controls.
describe("MetricsFilters row on a phone", () => {
  it.each([
    [{ range: DEFAULT_RANGE_PRESET }, "max-sm:flex-1"],
    [{ range: CUSTOM_RANGE }, "max-sm:flex-none"],
    [{ range: DEFAULT_RANGE_PRESET, events: false }, null],
    [{ range: CUSTOM_RANGE, events: false }, "max-sm:flex-none"],
  ])(
    "fills the row with a preset and wraps under a custom window: %o",
    async (options, flex) => {
      const { reads } = mount(null, options);
      await waitFor(() => expect(reads).toHaveLength(1));
      const trigger = screen.getByLabelText("Time range");
      expect(trigger.parentElement).toHaveClass("flex-wrap");
      expect(trigger.parentElement).not.toHaveClass("max-sm:flex-nowrap");
      expect(
        [...trigger.classList].filter((name) =>
          name.startsWith("max-sm:flex-"),
        ),
      ).toEqual(flex ? [flex] : []);
    },
  );
});

// w37/020: Render's service Metrics events picker lists its six groups, three
// ungrouped types and 27 event types in Render's order, with the four default
// types checked when opened, keyword search, group checkboxes and All events.
describe("MetricsFilters Render service events picker (w37/020)", () => {
  it("lists all groups, ungrouped types and 27 types with the four defaults checked and no key warnings", async () => {
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => {});
    try {
      const user = userEvent.setup();
      const onPickedTypesChange = vi.fn();
      const { reads } = mount(null, { onPickedTypesChange });
      await waitFor(() => expect(reads).toHaveLength(1));

      await user.click(screen.getByRole("button", { name: "Filter events 4" }));
      const menu = await screen.findByRole("dialog", { name: "Filter events" });

      // All events is indeterminate while the four default types are picked.
      expect(
        within(menu).getByRole("checkbox", { name: "All events" }),
      ).toHaveAttribute("aria-checked", "mixed");

      const checked = within(menu)
        .getAllByRole("checkbox", { checked: true })
        .map((el) => el.getAttribute("aria-label"));
      expect(checked).toEqual([
        "Deploy Started",
        "Deploy Ended",
        "Disk Snapshot Restored",
        "Instance Failed",
      ]);

      // All six groups and the three ungrouped types sit in Render's order.
      const checkboxes = within(menu)
        .getAllByRole("checkbox")
        .map((el) => el.getAttribute("aria-label"));
      expect(checkboxes).toEqual([
        "All events",
        "Deploy",
        "Deploy Started",
        "Deploy Ended",
        "Initial Deploy Hook Started",
        "Initial Deploy Hook Ended",
        "Service Status",
        "Resumed",
        "Suspended",
        "Disk Snapshot Restored",
        "Instance Failed",
        "Service Resumed",
        "Service Suspended",
        "Service Recovered",
        "Scaling",
        "Autoscaling Started",
        "Autoscaling Ended",
        "Autoscaling Config Changed",
        "Instance Count Changed",
        "Branch Changed",
        "Commit Ignored",
        "Compute Plan Changed",
        "Maintenance",
        "Maintenance Started",
        "Maintenance Ended",
        "Maintenance Deploy Started",
        "Maintenance Deploy Ended",
        "Maintenance Mode",
        "Maintenance Mode Config Changed",
        "Maintenance Mode URI Updated",
        "Edge Cache",
        "Edge Cache Enabled",
        "Edge Cache Disabled",
        "Edge Cache Purged",
      ]);

      // Keyword search finds "Instance Failed" via "OOM" and "Edge Cache" via "CDN".
      const search = within(menu).getByRole("searchbox", {
        name: "Search events",
      });
      await user.type(search, "OOM");
      expect(
        within(menu)
          .getAllByRole("checkbox")
          .map((el) => el.getAttribute("aria-label")),
      ).toEqual(["All events", "Service Status", "Instance Failed"]);

      // Clicking All events while anything is picked clears every type.
      await user.click(
        within(menu).getByRole("checkbox", { name: "All events" }),
      );
      expect(onPickedTypesChange).toHaveBeenLastCalledWith([]);

      // Clicking an ungrouped type toggles it onto the current pick.
      await user.clear(search);
      await user.click(
        within(menu).getByRole("checkbox", { name: "Compute Plan Changed" }),
      );
      expect(onPickedTypesChange).toHaveBeenLastCalledWith([
        ...DEFAULT_SERVICE_METRICS_EVENT_TYPES,
        "PlanChanged",
      ]);

      expect(consoleError).not.toHaveBeenCalled();
    } finally {
      consoleError.mockRestore();
    }
  });

  it("selects all 27 types when All events is clicked with none picked", async () => {
    const user = userEvent.setup();
    const onPickedTypesChange = vi.fn();
    const { reads } = mount(null, { pickedTypes: [], onPickedTypesChange });
    await waitFor(() => expect(reads).toHaveLength(1));

    await user.click(screen.getByRole("button", { name: "Filter events 0" }));
    const menu = await screen.findByRole("dialog", { name: "Filter events" });
    await user.click(
      within(menu).getByRole("checkbox", { name: "All events" }),
    );
    expect(onPickedTypesChange).toHaveBeenCalledWith(
      SERVICE_METRICS_EVENT_TYPE_IDS,
    );
  });
});

// w4/818: Render's ServiceMetrics and CronJobMetrics keep their range picker's
// Open in logs (`canOpenInLogs`, default true): the service's Logs on the
// window the Custom picker holds, in a new tab.
describe("MetricsFilters Open in logs", () => {
  it.each([
    ["with", true],
    ["without", false],
  ])(
    "offers the service's Logs on the custom window %s event controls",
    async (_, events) => {
      const user = userEvent.setup();
      const { reads } = mount(null, {
        events,
        logsPath: "/services/srv-1/logs",
      });
      await waitFor(() => expect(reads).toHaveLength(1));
      await user.click(screen.getByLabelText("Time range"));
      await user.click(screen.getByRole("option", { name: /Custom/ }));
      fireEvent.change(screen.getByLabelText("Start"), {
        target: { value: "2026-07-01T00:00" },
      });
      fireEvent.change(screen.getByLabelText("End"), {
        target: { value: "2026-07-01T06:00" },
      });

      const link = screen.getByRole("link", { name: "Open in logs" });
      const href = new URL(link.getAttribute("href")!, "https://x");
      expect(href.pathname).toBe("/services/srv-1/logs");
      expect(Object.fromEntries(href.searchParams)).toEqual({
        range: "custom",
        rangeStart: new Date("2026-07-01T00:00").toISOString(),
        rangeEnd: new Date("2026-07-01T06:00").toISOString(),
      });
      expect(link).toHaveAttribute("target", "_blank");
    },
  );

  it("offers none without a Logs page", async () => {
    const user = userEvent.setup();
    const { reads } = mount(null);
    await waitFor(() => expect(reads).toHaveLength(1));
    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });
});
