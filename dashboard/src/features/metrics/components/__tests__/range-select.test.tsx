import { describe, it, expect, vi, beforeAll } from "vitest";
import { useState } from "react";
import { render, screen, fireEvent } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterContextProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { renderToStaticMarkup } from "react-dom/server";
import { formatTimeWindow } from "@/common/lib/format";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { RangeSelect } from "../range-select";
import { RangeSelectFrame } from "../range-select-frame";
import {
  DEFAULT_RANGE_PRESET,
  parseRangePreset,
  type CustomRange,
  type RangeSelection,
} from "../../lib/range";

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

describe("RangeSelect custom range (w5/m56)", () => {
  it("offers the Last 30 days preset and applies it", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
      />,
    );

    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: "Last 30 days" }));

    expect(onRangeChange).toHaveBeenCalledWith(
      expect.objectContaining({ id: "30d" }),
    );
  });

  it("opens the picker on Custom and applies an absolute start/end window", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
      />,
    );

    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));

    // The picker dialog opened rather than immediately applying a range.
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(onRangeChange).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: "2026-07-01T00:00" },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-07-01T06:00" },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));

    expect(onRangeChange).toHaveBeenCalledWith(
      expect.objectContaining({ id: "custom" }),
    );
    const applied = onRangeChange.mock.calls.at(-1)?.[0] as CustomRange;
    expect(new Date(applied.endTime).getTime()).toBeGreaterThan(
      new Date(applied.startTime).getTime(),
    );
  });

  it("rejects an end-before-start window with an inline error and no apply", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
      />,
    );

    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));

    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: "2026-07-02T00:00" },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-07-01T00:00" },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));

    expect(
      screen.getByText("The end must be after the start."),
    ).toBeInTheDocument();
    expect(onRangeChange).not.toHaveBeenCalled();
  });
});

// A host that accepts Apply, like the URL-backed Logs/Metrics routes do.
function StatefulRangeSelect({
  initial,
  onRangeChange,
}: {
  initial: RangeSelection;
  onRangeChange: (range: RangeSelection) => void;
}) {
  const [range, setRange] = useState(initial);
  return (
    <RangeSelect
      range={range}
      onRangeChange={(next) => {
        onRangeChange(next);
        setRange(next);
      }}
    />
  );
}

const iso = (local: string) => new Date(local).toISOString();

// Live tail is a log explorer's range (w3/m537): Metrics' picker, which
// passes no Live tail entry, lists none.
describe("RangeSelect without a Live tail entry", () => {
  it("lists the presets first and no Live tail", async () => {
    const user = userEvent.setup();
    render(
      <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={() => {}} />,
    );
    await user.click(screen.getByLabelText("Time range"));
    expect(screen.getAllByRole("option")[0]).toHaveTextContent(
      "Last 30 minutes",
    );
    expect(screen.queryByRole("option", { name: "Live tail" })).toBeNull();
  });
});

describe("RangeSelect edit active custom range (w4/245)", () => {
  it("shows no edit action for a relative preset", () => {
    render(
      <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={vi.fn()} />,
    );
    expect(
      screen.queryByRole("button", { name: "Edit custom range" }),
    ).not.toBeInTheDocument();
  });

  it("reopens an applied custom window seeded with its bounds; Cancel keeps it, a second Apply edits it", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <StatefulRangeSelect
        initial={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
      />,
    );

    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: "2026-10-10T17:45" },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-10-10T17:46" },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(onRangeChange).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    // Reopen without detouring through a preset: seeded to the applied minute.
    await user.click(screen.getByRole("button", { name: "Edit custom range" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByLabelText("Start")).toHaveValue("2026-10-10T17:45");
    expect(screen.getByLabelText("End")).toHaveValue("2026-10-10T17:46");

    // Cancel leaves the range untouched; reopening still shows the bounds.
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onRangeChange).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole("button", { name: "Edit custom range" }));
    expect(screen.getByLabelText("End")).toHaveValue("2026-10-10T17:46");

    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-10-10T17:47" },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(onRangeChange).toHaveBeenCalledTimes(2);
    expect(onRangeChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        id: "custom",
        startTime: iso("2026-10-10T17:45"),
        endTime: iso("2026-10-10T17:47"),
      }),
    );
  });

  // w4/279: the footer Cancel bypassed the dialog's close handler, so the
  // rejected-Apply warning survived and reappeared beside the reseeded dates.
  it.each([
    ["2026-10-10T17:46", "The end must be after the start."],
    ["2026-09-01T17:45", "Choose a window of 30 days or less."],
  ])(
    "drops a rejected-Apply warning on Cancel (start %s)",
    async (badStart, warning) => {
      const user = userEvent.setup();
      const onRangeChange = vi.fn();
      render(
        <StatefulRangeSelect
          initial={{
            id: "custom",
            startTime: iso("2026-10-10T17:45"),
            endTime: iso("2026-10-10T17:46"),
            resolutionSeconds: 60,
          }}
          onRangeChange={onRangeChange}
        />,
      );

      await user.click(
        screen.getByRole("button", { name: "Edit custom range" }),
      );
      fireEvent.change(screen.getByLabelText("Start"), {
        target: { value: badStart },
      });
      await user.click(screen.getByRole("button", { name: "Apply" }));
      expect(screen.getByRole("alert")).toHaveTextContent(warning);

      await user.click(screen.getByRole("button", { name: "Cancel" }));
      await user.click(
        screen.getByRole("button", { name: "Edit custom range" }),
      );
      expect(screen.getByLabelText("Start")).toHaveValue("2026-10-10T17:45");
      expect(screen.getByLabelText("End")).toHaveValue("2026-10-10T17:46");
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(onRangeChange).not.toHaveBeenCalled();

      fireEvent.change(screen.getByLabelText("End"), {
        target: { value: "2026-10-10T17:47" },
      });
      await user.click(screen.getByRole("button", { name: "Apply" }));
      expect(onRangeChange).toHaveBeenCalledExactlyOnceWith(
        expect.objectContaining({
          startTime: iso("2026-10-10T17:45"),
          endTime: iso("2026-10-10T17:47"),
        }),
      );
    },
  );

  // w3-routine/344
  it.each(["Start", "End"])("applies once by Enter in %s", async (field) => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={{
          id: "custom",
          startTime: iso("2026-10-10T17:45"),
          endTime: iso("2026-10-10T17:46"),
          resolutionSeconds: 60,
        }}
        onRangeChange={onRangeChange}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit custom range" }));
    await user.type(screen.getByLabelText(field), "{Enter}");
    expect(onRangeChange).toHaveBeenCalledOnce();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("edits a custom range loaded from the URL with the keyboard", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={{
          id: "custom",
          startTime: iso("2026-10-10T17:45"),
          endTime: iso("2026-10-10T17:46"),
          resolutionSeconds: 60,
        }}
        onRangeChange={onRangeChange}
      />,
    );

    screen.getByRole("button", { name: "Edit custom range" }).focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByLabelText("Start")).toHaveValue("2026-10-10T17:45");
    expect(onRangeChange).not.toHaveBeenCalled();
  });
});

// w4/328 (a761): an accepted precise window 18:28:10.123Z–18:28:50.987Z opened
// with both fields cut to 18:28, so an unchanged Apply was refused ("end must
// be after the start"), and a wider one silently moved to whole minutes.
describe("RangeSelect keeps a precise custom window (w4/328)", () => {
  const precise = (startTime: string, endTime: string): RangeSelection => ({
    id: "custom",
    startTime,
    endTime,
    resolutionSeconds: 60,
  });

  it.each([
    [
      "a sub-minute window",
      "2026-10-16T18:28:10.123Z",
      "2026-10-16T18:28:50.987Z",
    ],
    ["a wider window", "2026-10-16T18:27:10.123Z", "2026-10-16T18:28:50.987Z"],
    [
      "a whole-second window",
      "2026-10-16T18:27:10.000Z",
      "2026-10-16T18:28:50.000Z",
    ],
  ])(
    "applies %s unchanged at its exact instants",
    async (_, startTime, endTime) => {
      const user = userEvent.setup();
      const onRangeChange = vi.fn();
      render(
        <StatefulRangeSelect
          initial={precise(startTime, endTime)}
          onRangeChange={onRangeChange}
        />,
      );
      await user.click(
        screen.getByRole("button", { name: "Edit custom range" }),
      );
      // The fields show the precision they carry.
      expect(
        (screen.getByLabelText("Start") as HTMLInputElement).value,
      ).toMatch(/:\d{2}:\d{2}/);
      await user.click(screen.getByRole("button", { name: "Apply" }));
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(onRangeChange).toHaveBeenLastCalledWith(
        expect.objectContaining({ id: "custom", startTime, endTime }),
      );
    },
  );

  it("keeps the untouched bound exact when only the other is edited", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <StatefulRangeSelect
        initial={precise(
          "2026-10-16T18:27:10.123Z",
          "2026-10-16T18:28:50.987Z",
        )}
        onRangeChange={onRangeChange}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit custom range" }));
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-10-16T23:59" },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(onRangeChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        startTime: "2026-10-16T18:27:10.123Z",
        endTime: iso("2026-10-16T23:59"),
      }),
    );
  });

  it("still shows a whole-minute window in minutes", async () => {
    const user = userEvent.setup();
    render(
      <StatefulRangeSelect
        initial={precise(iso("2026-10-10T17:45"), iso("2026-10-10T17:46"))}
        onRangeChange={vi.fn()}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit custom range" }));
    expect(screen.getByLabelText("Start")).toHaveValue("2026-10-10T17:45");
    expect(screen.getByLabelText("Start")).not.toHaveAttribute("step");
  });
});

// w4/619: an active custom range says which window it covers, in the
// dashboard language; "Custom…" stays the dropdown option.
describe("RangeSelect names the custom window it covers", () => {
  const window: CustomRange = {
    id: "custom",
    startTime: "2026-11-12T15:39:00Z",
    endTime: "2026-11-12T15:39:20Z",
    resolutionSeconds: 1,
  };

  it("shows the window in the trigger, and a preset's name otherwise", async () => {
    const { rerender } = render(
      <RangeSelect range={window} onRangeChange={() => {}} />,
    );
    const trigger = screen.getByRole("combobox");
    expect(trigger).toHaveTextContent("Nov 12, 3:39:00 PM – 3:39:20 PM");
    // Intl spaces with U+202F/U+2009; the text matcher folds them, so fold
    // the attribute the same way.
    expect(trigger.getAttribute("title")?.replace(/\s/g, " ")).toBe(
      "Nov 12, 3:39:00 PM – 3:39:20 PM",
    );
    rerender(
      <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={() => {}} />,
    );
    expect(screen.getByRole("combobox")).not.toHaveTextContent("3:39");
    // w4/698: a preset names itself; an empty trigger used to pass here.
    expect(screen.getByRole("combobox")).toHaveTextContent("Last 12 hours");
    rerender(
      <RangeSelect range={parseRangePreset("4h")!} onRangeChange={() => {}} />,
    );
    expect(screen.getByRole("combobox")).toHaveTextContent("Last 4 hours");
  });

  it("names the picked preset in the trigger (w4/698)", async () => {
    const user = userEvent.setup();
    function Harness() {
      const [range, setRange] = useState<RangeSelection>(
        parseRangePreset("1h")!,
      );
      return <RangeSelect range={range} onRangeChange={setRange} />;
    }
    render(<Harness />);
    const trigger = screen.getByRole("combobox");
    expect(trigger).toHaveTextContent("Last hour");
    await user.click(trigger);
    await user.click(screen.getByRole("option", { name: "Last 4 hours" }));
    expect(screen.getByRole("combobox")).toHaveTextContent("Last 4 hours");
  });

  it("reads in zh", async () => {
    const i18n = (await import("@/i18n/init")).default;
    await i18n.changeLanguage("zh");
    try {
      const { rerender } = render(
        <RangeSelect range={window} onRangeChange={() => {}} />,
      );
      expect(screen.getByRole("combobox")).toHaveTextContent(
        "11/12 下午3:39:00 – 下午3:39:20",
      );
      rerender(
        <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={() => {}} />,
      );
      expect(screen.getByRole("combobox")).toHaveTextContent("过去 12 小时");
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});

// w3-routine/306: the trigger was 160 px in every language, which cut the end
// off "Последние 12 часов" and "Letzte 12 Stunden".
describe("RangeSelect is as wide as its label (w3-routine/306)", () => {
  const widths = (el: Element | null) =>
    [...el!.classList].filter((name) => /(^|:)(min-|max-)?w-/.test(name));
  const frameAt = (url: string, logs: boolean, className?: string) => {
    const router = createRouter({
      routeTree: createRootRoute(),
      history: createMemoryHistory({ initialEntries: [url] }),
    });
    return render(
      <RouterContextProvider router={router}>
        <RangeSelectFrame logs={logs} className={className} />
      </RouterContextProvider>,
    ).container;
  };

  it.each(SUPPORTED_LANGUAGES)(
    "grows from 160 px with the %s label, and its frame holds the same",
    async (language) => {
      const i18n = (await import("@/i18n/init")).default;
      await i18n.changeLanguage(language);
      try {
        render(
          <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={() => {}} />,
        );
        const trigger = screen.getByRole("combobox");
        const frame = render(<RangeSelectFrame />).container.firstElementChild;
        expect(widths(trigger)).toEqual(["w-auto", "min-w-40"]);
        expect(widths(frame)).toEqual(["w-auto", "min-w-40"]);
        expect(trigger.textContent).not.toBe("");
        expect(frame!.textContent).toBe(trigger.textContent);
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  // Radix copies the picked item's text into a childless SelectValue one
  // render late, so the server's trigger would be empty, then grow.
  it("has its label in the server's markup", () => {
    expect(
      renderToStaticMarkup(
        <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={() => {}} />,
      ),
    ).toContain("Last 12 hours");
  });

  it.each([
    ["/", false, "Last 12 hours"],
    ["/?range=30d", false, "Last 30 days"],
    ["/?t=7d", false, "Last 7 days"],
    ["/", true, "Last hour"],
    ["/?range=live", true, "Live tail"],
    ["/?r=24h", true, "Last 24 hours"],
  ])("frames the range %s opens on (logs: %s)", (url, logs, label) => {
    expect(frameAt(url, logs)).toHaveTextContent(label);
  });

  // w3-routine/320: on a phone's Metrics page a custom window shared one row
  // with everything beside it, which left "De…" of it or nothing.
  it.each([true, false])(
    "keeps a custom window's width beside a row's other controls, and its frame holds both parts (logs: %s)",
    (logs) => {
      const window = {
        startTime: "2026-12-10T10:10:20.000Z",
        endTime: "2026-12-28T22:50:40.000Z",
      };
      const { container } = render(
        <RangeSelect
          range={{ id: "custom", resolutionSeconds: 3600, ...window }}
          onRangeChange={() => {}}
          triggerClassName="max-sm:min-w-0 max-sm:flex-1"
        />,
      );
      const frame = frameAt(
        `/?range=custom&rangeStart=${window.startTime}&rangeEnd=${window.endTime}`,
        logs,
        "max-sm:min-w-0 max-sm:flex-1",
      );
      for (const root of [container, frame]) {
        const [range, edit] = root.children;
        expect(range.textContent).toBe(
          formatTimeWindow(window.startTime, window.endTime, "en"),
        );
        expect(range).toHaveClass("w-auto", "max-w-full", "max-sm:flex-none");
        expect(range).not.toHaveClass("max-sm:flex-1");
        expect(edit).toHaveTextContent("Edit custom range");
      }
      // A window wider than the phone takes a second line.
      expect(
        screen.getByRole("combobox").querySelector(".truncate"),
      ).toHaveClass("max-sm:whitespace-normal");
    },
  );
});

// w9/m389: a log viewer bounds the picker by its workspace plan's retention
// window, read from bex-api: presets wider than it are disabled, the hint
// names the plan's window, and a custom start before the floor is refused.
describe("RangeSelect with a bound (a log plan's retention, w9/m389)", () => {
  const DAY_MS = 24 * 60 * 60 * 1000;
  const bound = {
    maxSpanSeconds: 7 * 24 * 60 * 60,
    hint: "Logs are kept for 7 days on the Hobby plan. Upgrade to Pro to keep 14 days.",
  };
  const localInput = (ms: number) => {
    const d = new Date(ms);
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  };

  it("disables the presets wider than the window and shows the hint", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
        bound={bound}
      />,
    );

    await user.click(screen.getByLabelText("Time range"));
    for (const name of ["Last 14 days", "Last 30 days"]) {
      expect(screen.getByRole("option", { name })).toHaveAttribute(
        "aria-disabled",
        "true",
      );
    }
    expect(
      screen.getByRole("option", { name: "Last 7 days" }),
    ).not.toHaveAttribute("aria-disabled");
    expect(screen.getByText(bound.hint)).toBeInTheDocument();

    await user.click(screen.getByRole("option", { name: "Last 7 days" }));
    expect(onRangeChange).toHaveBeenCalledWith(
      expect.objectContaining({ id: "7d" }),
    );
  });

  it("refuses a custom start before the floor and applies one inside it", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
        bound={bound}
      />,
    );

    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    expect(screen.getByRole("dialog")).toHaveTextContent(bound.hint);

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

    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: localInput(now - 6 * DAY_MS) },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: localInput(now - 5 * DAY_MS) },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(onRangeChange).toHaveBeenCalledWith(
      expect.objectContaining({ id: "custom" }),
    );
  });

  it("floors a custom start at notBeforeMs while it is later than the span", async () => {
    const user = userEvent.setup();
    const onRangeChange = vi.fn();
    const now = Date.now();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={onRangeChange}
        bound={{
          maxSpanSeconds: 14 * 24 * 60 * 60,
          notBeforeMs: now - 3 * DAY_MS,
        }}
      />,
    );
    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    expect(screen.getByLabelText("Start").getAttribute("min")).toMatch(
      new RegExp(`^${localInput(now - 3 * DAY_MS)}`),
    );
    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: localInput(now - 5 * DAY_MS) },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: localInput(now - 4 * DAY_MS) },
    });
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      /must start on or after/,
    );
    expect(onRangeChange).not.toHaveBeenCalled();
  });

  it("leaves every preset open without a bound", async () => {
    const user = userEvent.setup();
    render(
      <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={vi.fn()} />,
    );
    await user.click(screen.getByLabelText("Time range"));
    expect(
      screen.getByRole("option", { name: "Last 30 days" }),
    ).not.toHaveAttribute("aria-disabled");
  });
});

// w4/m884, w4/818: Render's footer link (a log explorer's Open in metrics, a
// Metrics page's Open in logs) opens the host's page on the window the
// picker's fields hold, in a new tab; a picker given no link offers none.
describe("RangeSelect custom range link (w4/m884, w4/818)", () => {
  it("links the window the fields hold, in a new tab, while they hold one", async () => {
    const user = userEvent.setup();
    render(
      <RangeSelect
        range={DEFAULT_RANGE_PRESET}
        onRangeChange={vi.fn()}
        customLink={{ label: "Open in metrics", path: "/m" }}
      />,
    );
    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: "2026-07-01T00:00" },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-07-01T06:00" },
    });
    const link = screen.getByRole("link", { name: "Open in metrics" });
    // The range keys every bex Logs and Metrics page reads.
    const href = new URL(link.getAttribute("href")!, "https://x");
    expect(href.pathname).toBe("/m");
    expect(Object.fromEntries(href.searchParams)).toEqual({
      range: "custom",
      rangeStart: new Date("2026-07-01T00:00").toISOString(),
      rangeEnd: new Date("2026-07-01T06:00").toISOString(),
    });
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");

    // An end before the start holds no window, so nothing to open.
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-06-30T00:00" },
    });
    expect(screen.queryByRole("link", { name: "Open in metrics" })).toBeNull();
  });

  it("offers no link without one", async () => {
    const user = userEvent.setup();
    render(
      <RangeSelect range={DEFAULT_RANGE_PRESET} onRangeChange={vi.fn()} />,
    );
    await user.click(screen.getByLabelText("Time range"));
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.queryByRole("link")).toBeNull();
  });
});
