import { isValidTimeZone } from "@/common/lib/format/language";
import {
  PushNotificationEvent,
  PushNotificationUrgency,
  PushNotificationWeekday,
  type PushNotificationClockRangeInput,
  type PushNotificationServiceOverrideInput,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";

export const pushEvents = [
  PushNotificationEvent.DeployFailed,
  PushNotificationEvent.ServerFailed,
  PushNotificationEvent.CronFailed,
  PushNotificationEvent.DeployStarted,
  PushNotificationEvent.DeploySucceeded,
  PushNotificationEvent.ServerAvailable,
  PushNotificationEvent.ServiceSuspended,
  PushNotificationEvent.ServiceResumed,
  PushNotificationEvent.AgentNeedsDecision,
  PushNotificationEvent.AgentPrReady,
  PushNotificationEvent.AgentFailed,
  PushNotificationEvent.AgentAutomationPaused,
  PushNotificationEvent.PostgresUnavailable,
  PushNotificationEvent.PostgresAvailable,
  PushNotificationEvent.KeyValueUnhealthy,
  PushNotificationEvent.KeyValueAvailable,
  PushNotificationEvent.PostgresBackupFailed,
  PushNotificationEvent.PostgresRestoreFailed,
  PushNotificationEvent.PostgresUpgradeFailed,
] as const;

/** Each push event's translated label key, in the panel and its skeleton. */
export const pushEventKeys: Record<PushNotificationEvent, string> = {
  [PushNotificationEvent.DeployFailed]: "notifications.pushEventDeployFailed",
  [PushNotificationEvent.ServerFailed]: "notifications.pushEventServerFailed",
  [PushNotificationEvent.CronFailed]: "notifications.pushEventCronFailed",
  [PushNotificationEvent.DeployStarted]: "notifications.pushEventDeployStarted",
  [PushNotificationEvent.DeploySucceeded]:
    "notifications.pushEventDeploySucceeded",
  [PushNotificationEvent.ServerAvailable]:
    "notifications.pushEventServerAvailable",
  [PushNotificationEvent.ServiceSuspended]:
    "notifications.pushEventServiceSuspended",
  [PushNotificationEvent.ServiceResumed]:
    "notifications.pushEventServiceResumed",
  [PushNotificationEvent.AgentNeedsDecision]:
    "notifications.pushEventAgentNeedsDecision",
  [PushNotificationEvent.AgentPrReady]: "notifications.pushEventAgentPrReady",
  [PushNotificationEvent.AgentFailed]: "notifications.pushEventAgentFailed",
  [PushNotificationEvent.AgentAutomationPaused]:
    "notifications.pushEventAgentAutomationPaused",
  [PushNotificationEvent.PostgresUnavailable]:
    "notifications.pushEventPostgresUnavailable",
  [PushNotificationEvent.PostgresAvailable]:
    "notifications.pushEventPostgresAvailable",
  [PushNotificationEvent.KeyValueUnhealthy]:
    "notifications.pushEventKeyValueUnhealthy",
  [PushNotificationEvent.KeyValueAvailable]:
    "notifications.pushEventKeyValueAvailable",
  [PushNotificationEvent.PostgresBackupFailed]:
    "notifications.pushEventPostgresBackupFailed",
  [PushNotificationEvent.PostgresRestoreFailed]:
    "notifications.pushEventPostgresRestoreFailed",
  [PushNotificationEvent.PostgresUpgradeFailed]:
    "notifications.pushEventPostgresUpgradeFailed",
};

export const pushUrgencies = [
  PushNotificationUrgency.Routine,
  PushNotificationUrgency.Important,
  PushNotificationUrgency.Critical,
] as const;

export const pushWeekdays = [
  PushNotificationWeekday.Monday,
  PushNotificationWeekday.Tuesday,
  PushNotificationWeekday.Wednesday,
  PushNotificationWeekday.Thursday,
  PushNotificationWeekday.Friday,
  PushNotificationWeekday.Saturday,
  PushNotificationWeekday.Sunday,
] as const;

const clockPattern = /^(?:[01]\d|2[0-3]):[0-5]\d$/;
const servicePattern = /^(?:srv|crn)-[0-9a-v]{20}$/;
const knownEvents = new Set<string>(pushEvents);

function hasValidEvents(events: PushNotificationEvent[]): boolean {
  return (
    events.length <= pushEvents.length &&
    events.every((event) => knownEvents.has(event))
  );
}

// The field is in hours and steps by half an hour, so its bounds are 0.5 h to
// 168 h (w4/387). bex-api itself accepts any whole number of seconds up to the
// same maximum; the panel keeps to what its own control can express.
export const MIN_DEFERRAL_SECONDS = 30 * 60;
export const MAX_DEFERRAL_SECONDS = 7 * 24 * 60 * 60;

/**
 * A zone that differs from the browser's canonical spelling only by case
 * (`utc`, `america/los_angeles`) is sent in the canonical case: Intl accepts
 * any case, but bex-api's tz database lookup on Linux is case-sensitive
 * (w21/033). Any other spelling (`US/Pacific`, `EST5EDT`) is sent as typed,
 * since the server accepts what its database holds and Intl may re-spell links.
 */
export function canonicalTimeZone(timeZone: string): string {
  try {
    // Resolves the zone's canonical name; nothing is displayed.
    // eslint-disable-next-line no-restricted-syntax
    const resolved = new Intl.DateTimeFormat("en", {
      timeZone,
    }).resolvedOptions().timeZone;
    return resolved.toLowerCase() === timeZone.toLowerCase()
      ? resolved
      : timeZone;
  } catch {
    return timeZone;
  }
}

/** What a Save of the push form is refused for, and where the form has it. */
export interface PushFault {
  /** The key of the sentence that says what is wrong. */
  reason: string;
  /** The field, or the row of a list, as `quietHours.1`. None for a limit, and
   *  for what the form has no field for: a service's id, an event it does not
   *  know. */
  place?:
    | "timeZone"
    | "maxDeferralSeconds"
    | "minimumUrgency"
    | `${"workingHours" | "quietHours" | "serviceOverrides"}.${number}`;
  /** The field of that row to correct. */
  field?:
    "weekdays" | "start" | "end" | "enabled" | "events" | "minimumUrgency";
}

/** Every fault of the settings, at most one for a row. None: they can be sent. */
export function validatePushSettings(
  settings: PushNotificationSettingsInput,
): PushFault[] {
  const faults: PushFault[] = [];
  if (
    settings.timeZone.length === 0 ||
    settings.timeZone.length > 64 ||
    settings.timeZone === "Local" ||
    // An offset ("+05:00") is not an IANA zone: bex-api's tz database refuses
    // it, while some browsers' Intl accepts it (w21/033).
    /^[+-]/.test(settings.timeZone) ||
    !isValidTimeZone(settings.timeZone)
  ) {
    faults.push({
      reason: "notifications.pushInvalidTimezone",
      place: "timeZone",
    });
  }
  if (
    !Number.isInteger(settings.maxDeferralSeconds) ||
    settings.maxDeferralSeconds < MIN_DEFERRAL_SECONDS ||
    settings.maxDeferralSeconds > MAX_DEFERRAL_SECONDS
  ) {
    faults.push({
      reason: "notifications.pushInvalidDeferral",
      place: "maxDeferralSeconds",
    });
  }
  if (!hasValidEvents(settings.events)) {
    faults.push({ reason: "notifications.pushInvalidEvents" });
  }
  if (!pushUrgencies.includes(settings.minimumUrgency)) {
    faults.push({
      reason: "notifications.pushInvalidUrgency",
      place: "minimumUrgency",
    });
  }
  for (const list of ["workingHours", "quietHours"] as const) {
    settings[list].forEach((range, row) => {
      const field = wrongRangeField(range);
      if (!field) return;
      faults.push({
        reason: "notifications.pushInvalidRange",
        place: `${list}.${row}`,
        field,
      });
    });
  }
  if (
    settings.workingHours.length > 32 ||
    settings.quietHours.length > 32 ||
    settings.serviceOverrides.length > 100
  ) {
    faults.push({ reason: "notifications.pushTooManyRules" });
  }
  return [...faults, ...overrideFaults(settings.serviceOverrides)];
}

/** The first field of a time range to correct. Of two equal times, the end. */
function wrongRangeField({
  weekdays,
  start,
  end,
}: PushNotificationClockRangeInput): PushFault["field"] {
  if (weekdays.length === 0 || weekdays.length > 7) return "weekdays";
  if (!clockPattern.test(start)) return "start";
  if (!clockPattern.test(end) || start === end) return "end";
  return undefined;
}

function overrideFaults(
  overrides: PushNotificationServiceOverrideInput[],
): PushFault[] {
  const serviceIds = new Set<string>();
  return overrides.flatMap((override, row): PushFault[] => {
    const place = `serviceOverrides.${row}` as const;
    if (
      !servicePattern.test(override.serviceId) ||
      serviceIds.has(override.serviceId)
    ) {
      return [{ reason: "notifications.pushInvalidService" }];
    }
    serviceIds.add(override.serviceId);
    if (
      override.enabled == null &&
      override.events == null &&
      override.minimumUrgency == null
    ) {
      return [
        { reason: "notifications.pushEmptyOverride", place, field: "enabled" },
      ];
    }
    if (override.events && !hasValidEvents(override.events)) {
      return [
        { reason: "notifications.pushInvalidEvents", place, field: "events" },
      ];
    }
    if (
      override.minimumUrgency != null &&
      !pushUrgencies.includes(override.minimumUrgency)
    ) {
      return [
        {
          reason: "notifications.pushInvalidUrgency",
          place,
          field: "minimumUrgency",
        },
      ];
    }
    return [];
  });
}

/**
 * One selectable event as bex-api publishes it: the urgency it is delivered
 * at (w4/m231), and whether anything sends it yet (w4/349).
 */
export interface PublishedPushEvent {
  urgency: PushNotificationUrgency;
  sent: boolean;
}

/** Each selectable event as bex-api publishes it. */
export type PushEventUrgencies = ReadonlyMap<
  PushNotificationEvent,
  PublishedPushEvent
>;

/** bex-api's published rows, keyed by event. */
export function publishedPushEvents(
  rows: readonly ({ event: PushNotificationEvent } & PublishedPushEvent)[],
): PushEventUrgencies {
  return new Map(
    rows.map(({ event, urgency, sent }) => [event, { urgency, sent }]),
  );
}

/**
 * The selected events a minimum urgency drops: those whose published urgency
 * ranks below it (w4/m231). bex-api filters by event and then by urgency, so a
 * selection alone does not make an event push. An event with no published
 * urgency, or one nothing sends yet, is never flagged: the minimum is not what
 * keeps it from pushing. Ordered as the panel lists events.
 */
export function eventsBelowMinimum(
  events: readonly PushNotificationEvent[],
  minimum: PushNotificationUrgency,
  urgencies: PushEventUrgencies,
): PushNotificationEvent[] {
  const floor = pushUrgencies.indexOf(minimum);
  return pushEvents.filter((event) => {
    const published = urgencies.get(event);
    return (
      events.includes(event) &&
      published?.sent === true &&
      pushUrgencies.indexOf(published.urgency) < floor
    );
  });
}

/** The selections bex-api will not push, workspace-wide and per service. */
export interface DroppedSelections {
  workspace: PushNotificationEvent[];
  /** By overridden service id: the minimum that applies there and its drops. */
  services: Map<
    string,
    { minimum: PushNotificationUrgency; events: PushNotificationEvent[] }
  >;
}

/**
 * Everything the urgency filter drops under `settings`, in bex-api's own
 * precedence: push off workspace-wide sends nothing (overrides cannot re-enable
 * it), an override that turns push off sends nothing for its service, and an
 * override resolves each unset field from the workspace. An override that sets
 * neither its own events nor its own minimum adds nothing — the workspace line
 * already covers it.
 */
export function droppedSelections(
  settings: PushNotificationSettingsInput,
  urgencies: PushEventUrgencies,
): DroppedSelections {
  const dropped: DroppedSelections = { workspace: [], services: new Map() };
  if (!settings.enabled) return dropped;
  dropped.workspace = eventsBelowMinimum(
    settings.events,
    settings.minimumUrgency,
    urgencies,
  );
  for (const override of settings.serviceOverrides) {
    if (override.enabled === false) continue;
    if (override.events == null && override.minimumUrgency == null) continue;
    const minimum = override.minimumUrgency ?? settings.minimumUrgency;
    const events = eventsBelowMinimum(
      override.events ?? settings.events,
      minimum,
      urgencies,
    );
    if (events.length > 0)
      dropped.services.set(override.serviceId, { minimum, events });
  }
  return dropped;
}

export function toggleListValue<T>(values: T[], value: T): T[] {
  return values.includes(value)
    ? values.filter((item) => item !== value)
    : [...values, value];
}
