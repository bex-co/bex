import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import {
  PushNotificationEvent,
  PushNotificationUrgency,
  PushNotificationWeekday,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";
import { PushNotificationSettingsPanel } from "@/features/notifications/components/push-notification-settings-panel";

// The panel guards unsaved push edits with the router's blocker (w4/435). The
// suite renders without a router, so capture the latest blocker options.
const blocker = vi.hoisted(() => ({
  options: null as null | {
    shouldBlockFn: () => boolean;
    enableBeforeUnload: boolean;
  },
}));
vi.mock("@tanstack/react-router", () => ({
  useBlocker: (options: typeof blocker.options) => {
    blocker.options = options;
    return { status: "idle" };
  },
}));
import {
  publishedPushEvents,
  type PushEventUrgencies,
} from "@/features/notifications/lib/push-policy";

// bex-api's published table (notifications.pushEventUrgency, w4/m231): four
// Routine events; everything else Important or Critical. Nothing sends
// agent_needs_decision yet (w4/349).
const { Routine, Important, Critical } = PushNotificationUrgency;
const publishedUrgencies: PushEventUrgencies = publishedPushEvents(
  (
    [
      [PushNotificationEvent.DeployStarted, Routine],
      [PushNotificationEvent.DeploySucceeded, Routine],
      [PushNotificationEvent.DeployFailed, Important],
      [PushNotificationEvent.ServerFailed, Critical],
      [PushNotificationEvent.ServerAvailable, Important],
      [PushNotificationEvent.ServiceSuspended, Routine],
      [PushNotificationEvent.ServiceResumed, Routine],
      [PushNotificationEvent.CronFailed, Important],
      [PushNotificationEvent.AgentNeedsDecision, Important],
      [PushNotificationEvent.AgentPrReady, Important],
      [PushNotificationEvent.AgentFailed, Important],
      [PushNotificationEvent.AgentAutomationPaused, Important],
      [PushNotificationEvent.PostgresUnavailable, Critical],
      [PushNotificationEvent.PostgresAvailable, Important],
      [PushNotificationEvent.KeyValueUnhealthy, Critical],
      [PushNotificationEvent.KeyValueAvailable, Important],
      [PushNotificationEvent.PostgresBackupFailed, Important],
      [PushNotificationEvent.PostgresRestoreFailed, Important],
      [PushNotificationEvent.PostgresUpgradeFailed, Important],
    ] as const
  ).map(([event, urgency]) => ({
    event,
    urgency,
    sent: event !== PushNotificationEvent.AgentNeedsDecision,
  })),
);
const SERVICE_ID = "srv-c185th5c2rvvnhbfiltg";

const state: {
  settings: PushNotificationSettingsInput;
  eventUrgencies: PushEventUrgencies;
  available: boolean;
  loading: boolean;
  error: Error | undefined;
} = {
  settings: {
    enabled: true,
    events: [
      PushNotificationEvent.DeployFailed,
      PushNotificationEvent.AgentPrReady,
    ],
    minimumUrgency: PushNotificationUrgency.Important,
    timeZone: "UTC",
    workingHours: [],
    quietHours: [],
    maxDeferralSeconds: 28_800,
    serviceOverrides: [],
  },
  eventUrgencies: publishedUrgencies,
  available: true,
  loading: false,
  error: undefined,
};

vi.mock(
  "@/features/notifications/hooks/use-push-notification-settings",
  async (importOriginal) => {
    const original =
      await importOriginal<
        typeof import("@/features/notifications/hooks/use-push-notification-settings")
      >();
    return {
      ...original,
      usePushNotificationSettings: () => state,
    };
  },
);

const update = vi.fn();
vi.mock(
  "@/features/notifications/hooks/use-update-push-notification-settings",
  () => ({
    useUpdatePushNotificationSettings: () => ({ update, busy: false }),
  }),
);

vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: [{ id: SERVICE_ID, name: "api" }],
    loading: false,
    error: undefined,
  }),
}));

beforeEach(() => {
  state.settings = {
    enabled: true,
    events: [
      PushNotificationEvent.DeployFailed,
      PushNotificationEvent.AgentPrReady,
    ],
    minimumUrgency: PushNotificationUrgency.Important,
    timeZone: "UTC",
    workingHours: [],
    quietHours: [],
    maxDeferralSeconds: 28_800,
    serviceOverrides: [],
  };
  state.eventUrgencies = publishedUrgencies;
  state.loading = false;
  state.available = true;
  state.error = undefined;
  update.mockReset();
  update.mockResolvedValue(true);
});

describe("PushNotificationSettingsPanel", () => {
  it("states when the server has no delivery provider without disabling policy edits", async () => {
    state.available = false;
    const user = userEvent.setup();
    render(<PushNotificationSettingsPanel />);

    expect(screen.getByRole("status")).toHaveTextContent(
      "Push delivery is not configured",
    );
    // An edit arms Save (w4/435); the missing provider never disables it.
    await user.click(screen.getByText("Deploy failed"));
    await user.click(
      screen.getByRole("button", { name: "Save push settings" }),
    );
    expect(update).toHaveBeenCalledTimes(1);
  });

  // w3-routine/399: a refused Save marks what is wrong and goes to it.
  describe("a Save that is refused", () => {
    const RANGE =
      "Every time range needs weekdays, valid start/end times, and different endpoints.";
    const range = {
      weekdays: [PushNotificationWeekday.Monday],
      start: "09:00",
      end: "17:00",
    };
    const set = (field: HTMLElement, value: string) =>
      fireEvent.change(field, { target: { value } });
    const savePress = () =>
      userEvent
        .setup()
        .click(screen.getByRole("button", { name: "Save push settings" }));
    const invalid = () => [
      ...document.querySelectorAll('[aria-invalid="true"]'),
    ];
    const hours = (title: string) =>
      within(screen.getByText(title).closest("fieldset")!);

    it.each([
      {
        name: "the timezone",
        field: () => screen.getByLabelText("IANA timezone"),
        wrong: "Nowhere/City",
        right: "Europe/Berlin",
        reason: "Enter a valid IANA timezone such as America/Los_Angeles.",
      },
      {
        name: "the deferral",
        field: () => screen.getByLabelText("Max deferral (hours)"),
        wrong: "200",
        right: "12",
        reason: "Maximum deferral must be between 0.5 and 168 hours.",
      },
      {
        name: "the end of the second of two ranges",
        field: () => hours("Working hours").getAllByLabelText("Range end")[1],
        wrong: "09:00",
        right: "18:00",
        reason: RANGE,
      },
      {
        name: "the start of a quiet range",
        field: () => hours("Quiet hours").getByLabelText("Range start"),
        wrong: "",
        right: "08:00",
        reason: RANGE,
      },
      {
        name: "an override that changes nothing",
        field: () =>
          within(screen.getByRole("group", { name: "api" })).getByLabelText(
            "Delivery",
          ),
        wrong: "inherit",
        right: "off",
        reason:
          "Each service override must change delivery, urgency, or events.",
      },
    ])(
      "marks $name alone, goes to it, and says why until it is right",
      async ({ field, wrong, right, reason }) => {
        state.settings = {
          ...state.settings,
          workingHours: [range, range],
          quietHours: [range],
          serviceOverrides: [{ serviceId: SERVICE_ID, enabled: true }],
        };
        render(<PushNotificationSettingsPanel />);
        set(field(), wrong);
        expect(invalid()).toEqual([]);

        await savePress();
        expect(update).not.toHaveBeenCalled();
        expect(invalid()).toEqual([field()]);
        expect(field()).toHaveAccessibleDescription(reason);
        expect(field()).toHaveFocus();
        // The focus reads the reason out: an alert would say it twice.
        expect(screen.queryByRole("alert")).toBeNull();

        set(field(), right);
        expect(invalid()).toEqual([]);
        expect(field()).not.toHaveAccessibleDescription();
        expect(screen.queryByText(reason)).toBeNull();

        await savePress();
        expect(update).toHaveBeenCalledTimes(1);
      },
    );

    it("marks the weekdays of a range that has none, and goes to the first", async () => {
      state.settings = { ...state.settings, workingHours: [range] };
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      const weekdays = hours("Working hours").getAllByRole("checkbox");
      await user.click(weekdays[0]);

      await savePress();
      expect(invalid()).toEqual(weekdays);
      expect(weekdays[0]).toHaveFocus();
      expect(weekdays[0]).toHaveAccessibleDescription(RANGE);

      await user.click(weekdays[4]);
      expect(invalid()).toEqual([]);
      expect(screen.queryByText(RANGE)).toBeNull();
    });

    it("marks every wrong field, goes to the first, and follows a range whose place changes", async () => {
      state.settings = { ...state.settings, workingHours: [range, range] };
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      const timezone = screen.getByLabelText("IANA timezone");
      const ends = () => hours("Working hours").getAllByLabelText("Range end");
      set(timezone, "Mars/Olympus");
      set(ends()[1], "09:00");

      await savePress();
      expect(invalid()).toEqual([timezone, ends()[1]]);
      expect(timezone).toHaveFocus();

      await user.click(
        hours("Working hours").getAllByRole("button", {
          name: "Remove time range",
        })[0],
      );
      expect(invalid()).toEqual([timezone, ends()[0]]);
      expect(ends()[0]).toHaveAccessibleDescription(RANGE);
    });

    it("says at the end of the form that there are too many ranges, and marks no field", async () => {
      state.settings = {
        ...state.settings,
        workingHours: Array.from({ length: 32 }, () => range),
      };
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      await user.click(
        hours("Working hours").getByRole("button", { name: "Add time range" }),
      );

      await savePress();
      expect(update).not.toHaveBeenCalled();
      expect(invalid()).toEqual([]);
      expect(screen.getByRole("alert")).toHaveTextContent(
        "There are too many schedule ranges or service overrides.",
      );
    });

    // With push off the fields are off too, and none can have the focus.
    it("says why as an alert while the field cannot have the focus", async () => {
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      set(screen.getByLabelText("IANA timezone"), "Mars/Olympus");
      await user.click(screen.getByRole("switch"));

      await savePress();
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Enter a valid IANA timezone such as America/Los_Angeles.",
      );
    });
  });

  it("arms Save, the hint and the navigation guard only while push edits are unsaved (w4/435)", async () => {
    const user = userEvent.setup();
    render(<PushNotificationSettingsPanel />);
    const save = screen.getByRole("button", { name: "Save push settings" });

    expect(save).toBeDisabled();
    expect(screen.queryByText("Unsaved changes")).toBeNull();
    expect(blocker.options?.shouldBlockFn()).toBe(false);
    expect(blocker.options?.enableBeforeUnload).toBe(false);

    await user.click(screen.getByText("Deploy failed"));
    expect(save).toBeEnabled();
    expect(screen.getByText("Unsaved changes")).toBeInTheDocument();
    expect(blocker.options?.shouldBlockFn()).toBe(true);
    expect(blocker.options?.enableBeforeUnload).toBe(true);

    await user.click(screen.getByText("Deploy failed"));
    expect(save).toBeDisabled();
    expect(blocker.options?.shouldBlockFn()).toBe(false);
  });

  // jsdom lays nothing out, so this holds the classes that were measured at 320
  // and 390 px: in one line the row was wider than the card (w3-routine/400).
  it("gives each time of a range its own line on a phone, and one line from sm up", () => {
    state.settings = {
      ...state.settings,
      workingHours: [
        {
          weekdays: [PushNotificationWeekday.Monday],
          start: "09:00",
          end: "17:00",
        },
      ],
    };
    render(<PushNotificationSettingsPanel />);
    const start = screen.getByLabelText("Range start");
    const row = start.parentElement!;
    expect(row).toHaveClass(
      "grid",
      "grid-cols-[1fr_auto]",
      "sm:grid-cols-[1fr_auto_1fr_auto]",
    );
    // Two cells a line: start and dash, then end and Remove.
    expect([...row.children]).toEqual([
      start,
      screen.getByText("–"),
      screen.getByLabelText("Range end"),
      screen.getByRole("button", { name: "Remove time range" }),
    ]);
  });

  it("preserves returned closed events while editing another filter", async () => {
    const user = userEvent.setup();
    render(<PushNotificationSettingsPanel />);

    await user.click(screen.getByText("Deploy failed"));
    await user.click(
      screen.getByRole("button", { name: "Save push settings" }),
    );

    expect(update).toHaveBeenCalledTimes(1);
    const saved = update.mock.calls[0][0] as PushNotificationSettingsInput;
    expect(saved.events).not.toContain(PushNotificationEvent.DeployFailed);
    expect(saved.events).toContain(PushNotificationEvent.AgentPrReady);
  });

  it("retains an explicit empty per-service event filter", async () => {
    state.settings = {
      ...state.settings,
      serviceOverrides: [{ serviceId: "srv-c185th5c2rvvnhbfiltg", events: [] }],
    };
    const user = userEvent.setup();
    render(<PushNotificationSettingsPanel />);

    expect(
      screen.getByRole("checkbox", {
        name: "Override with an exact event list",
      }),
    ).toBeChecked();
    // Edit an unrelated workspace filter so Save is armed (w4/435).
    await user.click(screen.getAllByText("Deploy failed")[0]);
    await user.click(
      screen.getByRole("button", { name: "Save push settings" }),
    );

    const saved = update.mock.calls[0][0] as PushNotificationSettingsInput;
    expect(saved.serviceOverrides[0].events).toEqual([]);
  });

  // The button that was pressed goes with its row (w3-routine/338).
  describe("the keyboard after a row is removed", () => {
    const range = (start: string) => ({
      weekdays: [PushNotificationWeekday.Monday],
      start,
      end: "17:00",
    });

    it("goes to the Remove of the range now in its place, the last one, then Add time range", async () => {
      state.settings = {
        ...state.settings,
        workingHours: [range("08:00"), range("09:00"), range("10:00")],
        quietHours: [range("22:00")],
      };
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      const hours = within(
        screen.getByText("Working hours").closest("fieldset")!,
      );
      const removes = () =>
        hours.queryAllByRole("button", { name: "Remove time range" });
      const starts = () =>
        hours
          .queryAllByLabelText<HTMLInputElement>("Range start")
          .map((input) => input.value);

      await press(user, removes()[1]);
      expect(starts()).toEqual(["08:00", "10:00"]);
      expect(removes()[1]).toHaveFocus();

      await press(user, removes()[1]);
      expect(starts()).toEqual(["08:00"]);
      expect(removes()[0]).toHaveFocus();

      await press(user, removes()[0]);
      expect(removes()).toEqual([]);
      expect(
        hours.getByRole("button", { name: "Add time range" }),
      ).toHaveFocus();
    });

    it("goes to the next service's Remove, then to the list that adds one", async () => {
      state.settings = {
        ...state.settings,
        serviceOverrides: [
          { serviceId: "srv-gone", enabled: true },
          { serviceId: SERVICE_ID, enabled: true },
        ],
      };
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      const remove = () =>
        screen.getAllByRole("button", { name: "Remove service override" })[0];

      await press(user, remove());
      expect(screen.queryByRole("group", { name: "srv-gone" })).toBeNull();
      expect(remove()).toHaveFocus();

      await press(user, remove());
      const add = screen.getByRole("combobox", {
        name: "Add a service override…",
      });
      expect(add).toHaveFocus();

      // The list goes once every service is in: the new row has the focus.
      await user.selectOptions(add, SERVICE_ID);
      expect(
        screen.queryByRole("combobox", { name: "Add a service override…" }),
      ).toBeNull();
      expect(remove()).toHaveFocus();
    });
  });

  // w4/m231: bex-api drops a selected event whose urgency is below the
  // minimum, so the panel must say so instead of promising a push.
  describe("urgency filter", () => {
    const save = () =>
      userEvent
        .setup()
        .click(screen.getByRole("button", { name: "Save push settings" }));
    // A row of the workspace-wide filter (an override's exact list repeats
    // the event names).
    const eventRow = (name: string) =>
      within(screen.getByRole("group", { name: "Event filters" }))
        .getByText(name)
        .closest("label")!;
    const summary = () =>
      screen.queryByText("Some selected events won't be pushed");

    it("labels every event with the urgency it is delivered at", () => {
      render(<PushNotificationSettingsPanel />);

      expect(eventRow("Deploy succeeded")).toHaveTextContent("Routine");
      expect(eventRow("Deploy failed")).toHaveTextContent("Important");
      expect(eventRow("Service crashed")).toHaveTextContent("Critical");
    });

    // w9/m343: a platform-paused automation is one of the agent events, listed
    // right after a failed agent session.
    it("lists Automation paused right after Agent session failed", () => {
      render(<PushNotificationSettingsPanel />);

      const paused = eventRow("Automation paused");
      expect(paused).toHaveTextContent("Important");
      expect(eventRow("Agent session failed").nextElementSibling).toBe(paused);
    });

    // w4/349: an event nothing sends yet is labeled, not hidden, and a
    // selection of it is kept.
    it("labels an event nothing sends yet and keeps a selection of it", async () => {
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);

      expect(eventRow("Agent needs a decision")).toHaveTextContent(
        "Not sent yet: nothing sends this event today.",
      );
      expect(eventRow("Deploy failed")).not.toHaveTextContent("Not sent yet");
      const checkbox = within(eventRow("Agent needs a decision")).getByRole(
        "checkbox",
      );
      expect(checkbox).toHaveAccessibleName("Agent needs a decision Important");
      expect(checkbox).toHaveAccessibleDescription(
        "Not sent yet: nothing sends this event today.",
      );

      await user.click(eventRow("Agent needs a decision"));
      await user.click(
        screen.getByRole("button", { name: "Save push settings" }),
      );
      expect(update.mock.lastCall?.[0].events).toContain(
        PushNotificationEvent.AgentNeedsDecision,
      );
    });

    it("flags a Routine selection under Important, saves it as chosen, and clears at Routine", async () => {
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);
      expect(summary()).not.toBeInTheDocument();

      await user.click(eventRow("Deploy succeeded"));

      expect(eventRow("Deploy succeeded")).toHaveTextContent(
        "Not pushed while Minimum urgency is Important.",
      );
      expect(summary()).toBeInTheDocument();
      expect(
        screen.getByText(
          "Deploy succeeded is Routine and won't be pushed while Minimum urgency is Important.",
        ),
      ).toBeInTheDocument();
      expect(eventRow("Deploy failed")).not.toHaveTextContent("Not pushed");

      await save();
      const saved = update.mock.calls[0][0] as PushNotificationSettingsInput;
      expect(saved.events).toEqual([
        PushNotificationEvent.DeployFailed,
        PushNotificationEvent.AgentPrReady,
        PushNotificationEvent.DeploySucceeded,
      ]);
      expect(saved.minimumUrgency).toBe(Important);

      await user.selectOptions(
        screen.getByLabelText("Minimum urgency"),
        Routine,
      );
      expect(summary()).not.toBeInTheDocument();
      expect(eventRow("Deploy succeeded")).not.toHaveTextContent("Not pushed");
    });

    it("flags nothing while push is off, even under an enabled override", () => {
      state.settings = {
        ...state.settings,
        enabled: false,
        events: [PushNotificationEvent.DeploySucceeded],
        serviceOverrides: [
          {
            serviceId: SERVICE_ID,
            enabled: true,
            events: [PushNotificationEvent.ServiceResumed],
          },
        ],
      };
      render(<PushNotificationSettingsPanel />);

      expect(summary()).not.toBeInTheDocument();
      expect(eventRow("Deploy succeeded")).not.toHaveTextContent("Not pushed");
    });

    it("shows a service override's own drop for that service only, and clears it at Routine", async () => {
      state.settings = {
        ...state.settings,
        serviceOverrides: [
          {
            serviceId: SERVICE_ID,
            events: [PushNotificationEvent.ServiceResumed],
          },
        ],
      };
      const user = userEvent.setup();
      render(<PushNotificationSettingsPanel />);

      const card = screen.getByRole("group", { name: "api" });
      expect(card).toHaveTextContent(
        "1 selected event won't be pushed for this service while its Minimum urgency is Important.",
      );
      expect(
        screen.getByText(
          "api: Service resumed is Routine and won't be pushed while this service's Minimum urgency is Important.",
        ),
      ).toBeInTheDocument();
      // Only the override drops it: the workspace filter flags nothing, and
      // the summary carries just that service's line.
      expect(eventRow("Service resumed")).not.toHaveTextContent("Not pushed");
      expect(
        within(screen.getByRole("status")).getAllByRole("listitem"),
      ).toHaveLength(1);

      const overrideUrgency = within(card).getByLabelText("Minimum urgency");
      await user.selectOptions(overrideUrgency, Routine);
      expect(card).not.toHaveTextContent("won't be pushed");
      expect(summary()).not.toBeInTheDocument();
    });
  });
});

// w4/410: the push card sits under the page h1 as a section heading.
describe("PushNotificationSettingsPanel heading", () => {
  it("renders its title as an h2", async () => {
    render(<PushNotificationSettingsPanel />);
    expect(
      await screen.findByRole("heading", { level: 2, name: "Mobile push" }),
    ).toBeInTheDocument();
  });
});
