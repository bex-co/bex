// Presentation for backend enum tokens ("web_service", "update_in_progress")
// that have no translation entry; names and ids must not go through this.
export function humanizeToken(value: string): string {
  const spaced = value.replace(/_+/g, " ").trim();
  if (!spaced) return value;
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

/** What the phone's settings say about a time. */
type PhoneClock = {
  timeZone: string | null;
  /** Null when the phone does not say: the language then decides. */
  uses24hourClock: boolean | null;
};

/**
 * How every page writes a time. A formatter keeps its zone: make these again for
 * a new clock. `Date` keeps the app's first zone on Android, where React Native
 * does not call Hermes's `resetTimezoneCache`.
 */
export function timeFormats(language: string, clock: PhoneClock) {
  // In the language's tag, because on an iPhone Hermes passes over the
  // `hourCycle` option beside a style.
  const hours =
    clock.uses24hourClock === null
      ? ""
      : `-u-hc-${clock.uses24hourClock ? "h23" : "h12"}`;
  const page = dateTimeFormat(language + hours, clock, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  const log = dateTimeFormat("en-GB", clock, { timeStyle: "medium" });
  return {
    formatTime(value: string | number | Date): string {
      const date = new Date(value);
      return Number.isNaN(date.valueOf()) ? "—" : page.format(date);
    },
    /** Always 24 hours and 12 characters, so that a log's column lines up. */
    formatLogTime(timestamp: string): string {
      const date = new Date(timestamp);
      if (Number.isNaN(date.valueOf())) return timestamp;
      return log.format(date) + date.toISOString().slice(19, 23);
    },
  };
}

function dateTimeFormat(
  locale: string,
  { timeZone }: PhoneClock,
  options: Intl.DateTimeFormatOptions,
): Intl.DateTimeFormat {
  try {
    return new Intl.DateTimeFormat(locale, {
      ...options,
      timeZone: timeZone ?? undefined,
    });
  } catch {
    // Hermes refuses a zone without a name, such as "GMT+05:30", but takes it
    // from the phone by itself.
    return new Intl.DateTimeFormat(locale, options);
  }
}
