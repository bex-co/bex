import { format, formatDistanceStrict, parseISO } from "date-fns";
import { enUS } from "date-fns/locale/en-US";
import { zhCN } from "date-fns/locale/zh-CN";
import { afterEach, describe, expect, it } from "vitest";
import { LANGUAGE_TAGS, SUPPORTED_LANGUAGES } from "@/i18n/config";

import {
  formatDateISO,
  formatDateLong,
  formatDateTime,
  formatFromNow,
  formatTimeAgo,
  formatWholeUnitsAgo,
} from "../";

// The entry chunk carries none of date-fns' formatting (eslint.config.js), and
// every date and distance still reads as date-fns writes it, in every zone and
// across its clock changes.
const ZONES = [
  "UTC",
  "America/Los_Angeles",
  "Europe/Berlin",
  "Pacific/Chatham",
  "Australia/Lord_Howe",
];
const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
// Go's zero time, 1 BC west of UTC.
const ZERO_TIME = "0001-01-01T00:00:00Z";

const suiteZone = process.env.TZ;
afterEach(() => {
  if (suiteZone === undefined) delete process.env.TZ;
  else process.env.TZ = suiteZone;
});

/** date-fns' reading; it picks the unit for the languages Intl words, too. */
function dateFnsDistance(then: number, now: number, language: string): string {
  if (language === "en" || language === "zh") {
    const locale = language === "zh" ? zhCN : enUS;
    return formatDistanceStrict(then, now, { addSuffix: true, locale });
  }
  const [count, unit] = formatDistanceStrict(then, now).split(" ");
  return new Intl.RelativeTimeFormat(
    LANGUAGE_TAGS[language as keyof typeof LANGUAGE_TAGS],
    { numeric: "always" },
  ).format(
    then > now ? Number(count) : -Number(count),
    unit as Intl.RelativeTimeFormatUnit,
  );
}

describe.each(ZONES)("in %s", (zone) => {
  it("dates read as date-fns' patterns do", () => {
    process.env.TZ = zone;
    expect(new Intl.DateTimeFormat().resolvedOptions().timeZone).toBe(zone);
    const instants = [Date.parse(ZERO_TIME)];
    // Every 7 h 13 min for a year: each month, each hour, both clock changes.
    const start = Date.parse("2026-01-01T00:00:00Z");
    for (let ms = start; ms < start + 366 * DAY; ms += 433 * MINUTE) {
      instants.push(ms);
    }
    for (const ms of instants) {
      const date = new Date(ms);
      const iso = date.toISOString();
      expect(formatDateTime(iso, "en")).toBe(
        format(date, "MMMM d, yyyy 'at' h:mm a"),
      );
      expect(formatDateTime(iso, "zh")).toBe(
        format(date, "yyyy年M月d日 ah:mm", { locale: zhCN }),
      );
      expect(formatDateLong(iso, "en")).toBe(format(date, "MMMM d, yyyy"));
      expect(formatDateLong(iso, "zh")).toBe(format(date, "yyyy年M月d日"));
      expect(formatDateISO(iso)).toBe(
        format(parseISO(iso.slice(0, 10)), "yyyy-MM-dd"),
      );
    }
  });

  it.each(SUPPORTED_LANGUAGES)(
    "distances in %s read as date-fns' formatDistanceStrict does",
    (language) => {
      process.env.TZ = zone;
      const spans = [
        ...[1, 1.49, 1.5, 2, 5, 21, 59.4, 59.5, 59.99].map((n) => n * MINUTE),
        ...[1, 1.49, 1.5, 2, 5, 21, 22.9, 23, 23.5, 23.99].map((n) => n * HOUR),
        ...[1, 1.03, 1.5, 6, 7, 21, 29.4, 29.5, 29.97, 30, 30.03].map(
          (n) => n * DAY,
        ),
        ...[44.9, 45, 60, 150, 344.9, 345, 364.9, 365, 366].map((n) => n * DAY),
        ...[547, 548, 1100, 1900, 7700].map((n) => n * DAY),
      ];
      // Midwinter, midsummer, and just after each hemisphere's clock changes.
      for (const at of [
        "2026-01-15T12:00:00Z",
        "2026-03-08T18:00:00Z",
        "2026-03-29T09:00:00Z",
        "2026-04-05T09:00:00Z",
        "2026-07-15T12:00:00Z",
        "2026-10-04T09:00:00Z",
        "2026-11-01T17:00:00Z",
      ]) {
        const now = Date.parse(at);
        const opts = { now, language, justNow: "just now" };
        for (const then of [
          Date.parse(ZERO_TIME),
          ...spans.map((span) => now - span),
        ]) {
          const iso = new Date(then).toISOString();
          const reading = dateFnsDistance(then, now, language);
          expect(formatTimeAgo(iso, opts)).toBe(reading);
          expect(formatFromNow(iso, opts)).toBe(reading);
        }
        for (const then of spans.map((span) => now + span)) {
          expect(formatFromNow(new Date(then).toISOString(), opts)).toBe(
            dateFnsDistance(then, now, language),
          );
        }
      }
    },
  );
});

it("whole units read as date-fns' locales word them", () => {
  const units = [
    ["xMinutes", MINUTE, 59],
    ["xHours", HOUR, 23],
    ["xDays", DAY, 6],
    ["xWeeks", 7 * DAY, 60],
  ] as const;
  for (const [token, unitMs, last] of units) {
    for (let count = 1; count <= last; count++) {
      for (const [language, locale] of [
        ["en", enUS],
        ["zh", zhCN],
      ] as const) {
        expect(formatWholeUnitsAgo(count * unitMs, language)).toBe(
          locale.formatDistance(token, count, {
            addSuffix: true,
            comparison: -1,
          }),
        );
      }
    }
  }
});
