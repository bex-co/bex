import { parseISO, isValid, format } from "date-fns";
import { zhCN } from "date-fns/locale/zh-CN";
import { dashboardLanguage, perLanguage } from "./language";

// en and zh keep their fixed date-fns patterns. Every other language reads its
// CLDR long date from Intl ("12. November 2026 um 07:06", "2026年11月12日
// 7:06"), so no date-fns locale data ships for it.
const longDateTime = perLanguage({ dateStyle: "long", timeStyle: "short" });
// The same reading of a wall clock held in UTC, which formatDateTimeShapes
// reads: an Intl formatter keeps the zone it was made in.
const longDateTimeUtc = perLanguage({
  dateStyle: "long",
  timeStyle: "short",
  timeZone: "UTC",
});
const longDate = perLanguage({ dateStyle: "long" });
const longDateUtc = perLanguage({ dateStyle: "long", timeZone: "UTC" });

/**
 * Format a timestamp as the dashboard's standard full date + time, local time:
 * "July 16, 2026 at 12:57 AM", or "2026年7月16日 上午12:57" in the zh
 * dashboard. One fixed pattern per dashboard language (never the browser's
 * locale), so the calendar text is identical everywhere within a language.
 *
 * The *clock reading*, though, follows the runtime's own timezone — UTC in the
 * SSR container, the viewer's zone in the browser — so calling this in a render
 * body bakes a wrong (UTC) time into the SSR markup that hydration then freezes
 * on screen (w6/030 → w6/m107). Render it through `LocalDateTime` /
 * `useLocalDateTime` (`common/components/local-time.tsx`), which defers it to a
 * post-hydration client render; call this directly only off the render path.
 * @param dateString - RFC3339/ISO timestamp to format
 * @param language - the active i18n language ("en", "zh", "de", …)
 * @returns Formatted date-time or null if missing/invalid
 */
export const formatDateTime = (
  dateString: string | null | undefined,
  language?: string,
): string | null => {
  const date = parseDate(dateString);
  return date ? formatLocalDateTime(date, dashboardLanguage(language)) : null;
};

const formatLocalDateTime = (
  date: Date,
  lang: ReturnType<typeof dashboardLanguage>,
): string => {
  if (lang === "en") return format(date, "MMMM d, yyyy 'at' h:mm a");
  if (lang === "zh") {
    return format(date, "yyyy年M月d日 ah:mm", { locale: zhCN });
  }
  return longDateTime(lang).format(date);
};

// As wide as a digit, and no digit itself.
const FIGURE_SPACE = "\u2007";
const HOUR_MS = 3_600_000;
// The furthest a zone's clock runs behind and ahead of UTC.
const ZONE_BEHIND_MS = 12 * HOUR_MS;
const ZONE_AHEAD_MS = 14 * HOUR_MS;

/**
 * Every shape `formatDateTime` can give an instant in the dashboard language,
 * whichever zone the viewer is in, with each digit a figure space: the dates
 * the instant falls on from 12 hours behind UTC to 14 ahead, each before and
 * after noon at a two-digit hour. A reading in any zone is no wider than one
 * of them, so laid out invisibly together they hold its room at any width
 * without carrying a clock reading, which only the browser can know (w6/m107,
 * w1/237). The shapes come out the same in every zone. Empty when `iso` is
 * missing or unparseable.
 */
export const formatDateTimeShapes = (
  iso: string | null | undefined,
  language?: string,
): string[] => {
  const date = parseDate(iso);
  if (!date) return [];
  const lang = dashboardLanguage(language);
  const shapes = new Set<string>();
  const last = new Date(date.getTime() + ZONE_AHEAD_MS);
  const day = new Date(date.getTime() - ZONE_BEHIND_MS);
  day.setUTCHours(0, 0, 0, 0);
  for (; day <= last; day.setUTCDate(day.getUTCDate() + 1)) {
    const [y, m, d] = [
      day.getUTCFullYear(),
      day.getUTCMonth(),
      day.getUTCDate(),
    ];
    for (const hour of [10, 22]) {
      // date-fns reads the runtime's clock as it formats.
      const reading =
        lang === "en" || lang === "zh"
          ? formatLocalDateTime(new Date(y, m, d, hour, 59), lang)
          : longDateTimeUtc(lang).format(Date.UTC(y, m, d, hour, 59));
      shapes.add(reading.replace(/\d/g, FIGURE_SPACE));
    }
  }
  return [...shapes];
};

/**
 * Format a timestamp as the date-only counterpart of formatDateTime, local
 * time: "July 16, 2026" ("2026年7月16日" in zh). For fields where the clock
 * reading carries no meaning (creation dates, expiry dates).
 * @param dateString - RFC3339/ISO timestamp to format
 * @param language - the active i18n language ("en", "zh", "de", …)
 * @returns Formatted date or null if missing/invalid
 */
export const formatDateLong = (
  dateString: string | null | undefined,
  language?: string,
): string | null => {
  const date = parseDate(dateString);
  if (!date) return null;
  const lang = dashboardLanguage(language);
  if (lang === "en") return format(date, "MMMM d, yyyy");
  if (lang === "zh") return format(date, "yyyy年M月d日");
  return longDate(lang).format(date);
};

/**
 * `formatDateLong` in UTC, for a calendar day the server decides in UTC (the
 * 1st of a billing month): the same day in every zone, so safe to render on
 * the server too.
 */
export const formatDateLongUtc = (
  dateString: string | null | undefined,
  language?: string,
): string | null => {
  const date = parseDate(dateString);
  return date ? longDateUtc(dashboardLanguage(language)).format(date) : null;
};

/** Whether `value` is an instant `formatDateTime` can read. */
export const isInstant = (value: string | null | undefined): value is string =>
  parseDate(value) !== null;

const parseDate = (dateString: string | null | undefined): Date | null => {
  if (!dateString) return null;
  const date = parseISO(dateString);
  return isValid(date) ? date : null;
};
