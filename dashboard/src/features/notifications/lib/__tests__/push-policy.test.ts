import { describe, expect, it } from "vitest";
import {
  PushNotificationEvent,
  PushNotificationUrgency,
  PushNotificationWeekday,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";
import {
  canonicalTimeZone,
  droppedSelections,
  eventsBelowMinimum,
  publishedPushEvents,
  pushEvents,
  validatePushSettings,
} from "@/features/notifications/lib/push-policy";

function validSettings(): PushNotificationSettingsInput {
  return {
    enabled: true,
    events: [PushNotificationEvent.DeployFailed],
    minimumUrgency: PushNotificationUrgency.Important,
    timeZone: "America/Los_Angeles",
    workingHours: [
      {
        weekdays: [PushNotificationWeekday.Monday],
        start: "09:00",
        end: "17:00",
      },
    ],
    quietHours: [],
    maxDeferralSeconds: 28_800,
    serviceOverrides: [],
  };
}

/** What the settings are refused for, in the form's order. */
const reasons = (settings: PushNotificationSettingsInput) =>
  validatePushSettings(settings).map(({ reason }) => reason);

describe("validatePushSettings", () => {
  it("bounds the max deferral at 0.5 and 168 hours (w4/387)", () => {
    const at = (seconds: number) => {
      const settings = validSettings();
      settings.maxDeferralSeconds = seconds;
      return reasons(settings);
    };
    expect(at(1800)).toEqual([]);
    expect(at(168 * 3600)).toEqual([]);
    for (const bad of [-5 * 3600, 0, 900, 1799, 168 * 3600 + 1]) {
      expect(at(bad)).toEqual(["notifications.pushInvalidDeferral"]);
    }
  });

  it("accepts an IANA timezone and a DST-aware overnight range", () => {
    const settings = validSettings();
    settings.quietHours = [
      {
        weekdays: [PushNotificationWeekday.Sunday],
        start: "22:00",
        end: "06:00",
      },
    ];
    expect(reasons(settings)).toEqual([]);
  });

  it("rejects invalid local input before it reaches the mutation", () => {
    const settings = validSettings();
    settings.timeZone = "Local";
    expect(reasons(settings)).toEqual(["notifications.pushInvalidTimezone"]);

    settings.timeZone = "UTC";
    settings.workingHours[0].end = "09:00";
    expect(reasons(settings)).toEqual(["notifications.pushInvalidRange"]);
  });

  // w21/033: the server loads zones from its tz database, not the browser's Intl.
  it("rejects offset-style zones the server cannot load", () => {
    for (const zone of ["+05:00", "-08:00", "+0530"]) {
      const settings = validSettings();
      settings.timeZone = zone;
      expect(reasons(settings)).toEqual(["notifications.pushInvalidTimezone"]);
    }
  });

  it("still accepts every spelling the server's tz database loads", () => {
    for (const zone of [
      "UTC",
      "US/Pacific",
      "EST5EDT",
      "Etc/GMT+5",
      "Asia/Calcutta",
      "America/Los_Angeles",
    ]) {
      const settings = validSettings();
      settings.timeZone = zone;
      expect(reasons(settings)).toEqual([]);
    }
  });

  it("canonicalizes a case-only slip and leaves other spellings as typed", () => {
    expect(canonicalTimeZone("utc")).toBe("UTC");
    expect(canonicalTimeZone("america/los_angeles")).toBe(
      "America/Los_Angeles",
    );
    expect(canonicalTimeZone("US/Pacific")).toBe("US/Pacific");
    expect(canonicalTimeZone("EST5EDT")).toBe("EST5EDT");
    expect(canonicalTimeZone("Foo/Bar")).toBe("Foo/Bar");
  });

  it("preserves inheritance but rejects an override that changes nothing", () => {
    const settings = validSettings();
    settings.serviceOverrides = [{ serviceId: "srv-c185th5c2rvvnhbfiltg" }];
    expect(reasons(settings)).toEqual(["notifications.pushEmptyOverride"]);

    settings.serviceOverrides[0].events = [];
    expect(reasons(settings)).toEqual([]);
  });

  it.each([
    ["unknown", ["future_event" as PushNotificationEvent]],
    [
      "too many",
      Array.from(
        { length: pushEvents.length + 1 },
        () => PushNotificationEvent.DeployFailed,
      ),
    ],
  ])("rejects %s events at both policy levels", (_label, events) => {
    const settings = validSettings();
    settings.events = events;
    expect(reasons(settings)).toEqual(["notifications.pushInvalidEvents"]);

    settings.events = [];
    settings.serviceOverrides = [
      { serviceId: "srv-c185th5c2rvvnhbfiltg", events },
    ];
    expect(reasons(settings)).toEqual(["notifications.pushInvalidEvents"]);
  });

  it("allows duplicate known events within the existing count limit", () => {
    const settings = validSettings();
    const events = [
      PushNotificationEvent.DeployFailed,
      PushNotificationEvent.DeployFailed,
    ];
    settings.events = events;
    settings.serviceOverrides = [
      { serviceId: "srv-c185th5c2rvvnhbfiltg", events },
    ];
    expect(reasons(settings)).toEqual([]);
  });

  it("accepts a crn- cron job id alongside srv- service ids", () => {
    const settings = validSettings();
    settings.serviceOverrides = [
      { serviceId: "srv-c185th5c2rvvnhbfiltg", enabled: true },
      { serviceId: "crn-d0ibji4funbc73fd4h30", enabled: false },
    ];
    expect(reasons(settings)).toEqual([]);
  });

  it.each([
    ["invalid id", { serviceId: "not-a-service", enabled: false }],
    [
      "non-service id",
      { serviceId: "dpg-c185th5c2rvvnhbfiltg", enabled: false },
    ],
    ["short crn id", { serviceId: "crn-short", enabled: false }],
    ["duplicate id", { serviceId: "srv-c185th5c2rvvnhbfiltg", events: [] }],
  ])("rejects an override with an %s", (_label, override) => {
    const settings = validSettings();
    settings.serviceOverrides = [
      { serviceId: "srv-c185th5c2rvvnhbfiltg", enabled: true },
      override,
    ];
    expect(reasons(settings)).toEqual(["notifications.pushInvalidService"]);
  });

  it("treats null fields as inherited and false as an explicit override", () => {
    const settings = validSettings();
    settings.serviceOverrides = [
      {
        serviceId: "srv-c185th5c2rvvnhbfiltg",
        enabled: null,
        events: null,
        minimumUrgency: null,
      },
    ];
    expect(reasons(settings)).toEqual(["notifications.pushEmptyOverride"]);
    settings.serviceOverrides[0].enabled = false;
    expect(reasons(settings)).toEqual([]);
  });

  it("validates an override urgency even when its event filter is inherited", () => {
    const settings = validSettings();
    settings.serviceOverrides = [
      {
        serviceId: "srv-c185th5c2rvvnhbfiltg",
        minimumUrgency: "future_urgency" as PushNotificationUrgency,
      },
    ];
    expect(reasons(settings)).toEqual(["notifications.pushInvalidUrgency"]);
    settings.serviceOverrides[0].minimumUrgency =
      PushNotificationUrgency.Critical;
    expect(reasons(settings)).toEqual([]);
  });

  it("reports rule limits before the service overrides", () => {
    const settings = validSettings();
    settings.serviceOverrides = Array.from({ length: 101 }, () => ({
      serviceId: "invalid",
    }));
    expect(reasons(settings)[0]).toBe("notifications.pushTooManyRules");
  });

  it("reports each invalid override once and preserves field precedence", () => {
    const settings = validSettings();
    settings.serviceOverrides = [
      {
        serviceId: "srv-c185th5c2rvvnhbfiltg",
        events: ["future_event" as PushNotificationEvent],
        minimumUrgency: "future_urgency" as PushNotificationUrgency,
      },
      { serviceId: "invalid" },
    ];
    expect(reasons(settings)).toEqual([
      "notifications.pushInvalidEvents",
      "notifications.pushInvalidService",
    ]);
    settings.serviceOverrides[0].events = [];
    expect(reasons(settings)).toEqual([
      "notifications.pushInvalidUrgency",
      "notifications.pushInvalidService",
    ]);
    settings.serviceOverrides[0].minimumUrgency =
      PushNotificationUrgency.Routine;
    expect(reasons(settings)).toEqual(["notifications.pushInvalidService"]);
  });

  // w3-routine/399: the form marks the field a fault is in.
  it("says where each fault is, and that a limit is in no field", () => {
    const unknown = ["future_event" as PushNotificationEvent];
    const urgency = "future_urgency" as PushNotificationUrgency;
    const range = {
      weekdays: [PushNotificationWeekday.Monday],
      start: "09:00",
      end: "17:00",
    };
    const settings: PushNotificationSettingsInput = {
      enabled: true,
      events: unknown,
      minimumUrgency: urgency,
      timeZone: "Nowhere/City",
      maxDeferralSeconds: 0,
      workingHours: [range, { ...range, weekdays: [], start: "" }],
      quietHours: [
        { ...range, start: "" },
        { ...range, end: "" },
        { ...range, end: range.start },
        ...Array.from({ length: 30 }, () => range),
      ],
      serviceOverrides: [
        { serviceId: "srv-c185th5c2rvvnhbfiltg" },
        { serviceId: "crn-d0ibji4funbc73fd4h30", events: unknown },
        { serviceId: "srv-d0ibji4funbc73fd4h30", minimumUrgency: urgency },
        { serviceId: "srv-c185th5c2rvvnhbfiltg", enabled: true },
      ],
    };
    expect(
      validatePushSettings(settings).map(({ reason, place, field }) => [
        reason.replace("notifications.push", ""),
        place,
        field,
      ]),
    ).toEqual([
      ["InvalidTimezone", "timeZone", undefined],
      ["InvalidDeferral", "maxDeferralSeconds", undefined],
      ["InvalidEvents", undefined, undefined],
      ["InvalidUrgency", "minimumUrgency", undefined],
      ["InvalidRange", "workingHours.1", "weekdays"],
      ["InvalidRange", "quietHours.0", "start"],
      ["InvalidRange", "quietHours.1", "end"],
      ["InvalidRange", "quietHours.2", "end"],
      ["TooManyRules", undefined, undefined],
      ["EmptyOverride", "serviceOverrides.0", "enabled"],
      ["InvalidEvents", "serviceOverrides.1", "events"],
      ["InvalidUrgency", "serviceOverrides.2", "minimumUrgency"],
      ["InvalidService", undefined, undefined],
    ]);
  });
});

describe("eventsBelowMinimum (w4/m231)", () => {
  const { DeploySucceeded, DeployFailed, ServerFailed, AgentNeedsDecision } =
    PushNotificationEvent;
  const { Routine, Important, Critical } = PushNotificationUrgency;
  const urgencies = publishedPushEvents([
    { event: DeploySucceeded, urgency: Routine, sent: true },
    { event: DeployFailed, urgency: Important, sent: true },
    { event: ServerFailed, urgency: Critical, sent: true },
    { event: AgentNeedsDecision, urgency: Important, sent: false },
  ]);
  const selected = [ServerFailed, DeploySucceeded, DeployFailed];

  it("returns the selected events ranked below the minimum, in panel order", () => {
    expect(eventsBelowMinimum(selected, Routine, urgencies)).toEqual([]);
    expect(eventsBelowMinimum(selected, Important, urgencies)).toEqual([
      DeploySucceeded,
    ]);
    expect(eventsBelowMinimum(selected, Critical, urgencies)).toEqual([
      DeployFailed,
      DeploySucceeded,
    ]);
  });

  it("never flags an unselected event, one with no published urgency, or one nothing sends yet", () => {
    expect(eventsBelowMinimum([DeployFailed], Critical, urgencies)).toEqual([
      DeployFailed,
    ]);
    // Important under a Critical minimum, but the minimum is not what stops it
    // (w4/349).
    expect(
      eventsBelowMinimum([AgentNeedsDecision], Critical, urgencies),
    ).toEqual([]);
    expect(eventsBelowMinimum(selected, Critical, new Map())).toEqual([]);
  });
});

describe("droppedSelections (w4/m231)", () => {
  const { DeploySucceeded, DeployFailed } = PushNotificationEvent;
  const { Routine, Important, Critical } = PushNotificationUrgency;
  const urgencies = publishedPushEvents([
    { event: DeploySucceeded, urgency: Routine, sent: true },
    { event: DeployFailed, urgency: Important, sent: true },
  ]);
  const serviceId = "srv-c185th5c2rvvnhbfiltg";
  const workspace = (
    overrides: PushNotificationSettingsInput["serviceOverrides"] = [],
  ): PushNotificationSettingsInput => ({
    ...validSettings(),
    events: [DeployFailed, DeploySucceeded],
    minimumUrgency: Important,
    serviceOverrides: overrides,
  });

  it("drops workspace selections below the workspace minimum", () => {
    expect(droppedSelections(workspace(), urgencies).workspace).toEqual([
      DeploySucceeded,
    ]);
  });

  it("resolves an override's unset fields from the workspace", () => {
    const services = (override: object) =>
      droppedSelections(workspace([{ serviceId, ...override }]), urgencies)
        .services;
    expect(services({ events: [DeploySucceeded] }).get(serviceId)).toEqual({
      minimum: Important,
      events: [DeploySucceeded],
    });
    expect(services({ minimumUrgency: Critical }).get(serviceId)).toEqual({
      minimum: Critical,
      events: [DeployFailed, DeploySucceeded],
    });
    expect(
      services({ events: [DeploySucceeded], minimumUrgency: Routine }).size,
    ).toBe(0);
    // Changing neither field leaves the workspace line to cover it.
    expect(services({ enabled: true }).size).toBe(0);
  });

  it("drops nothing where push is off, and an override cannot re-enable it", () => {
    expect(
      droppedSelections(
        workspace([{ serviceId, enabled: false, events: [DeploySucceeded] }]),
        urgencies,
      ).services.size,
    ).toBe(0);
    const off = droppedSelections(
      {
        ...workspace([{ serviceId, enabled: true, events: [DeploySucceeded] }]),
        enabled: false,
      },
      urgencies,
    );
    expect(off.workspace).toEqual([]);
    expect(off.services.size).toBe(0);
  });
});
