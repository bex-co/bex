import { perLanguage } from "./language";

const toMinute = {
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
} as const;
const windows = {
  second: perLanguage({ ...toMinute, second: "2-digit" }),
  minute: perLanguage(toMinute),
};

/**
 * A custom time window in the dashboard language, the parts both ends share
 * said once: "Nov 12, 3:39:00 PM – 3:39:20 PM", "11/12 下午3:39:00 –
 * 下午3:39:20". To the minute, as Render's Recent Metrics cards name a zoom
 * (w37/005), ends in the same minute read once: "Nov 12, 3:39 PM". The
 * reading follows the runtime's timezone, so render it only after hydration.
 * Null when either end is missing or unparseable.
 */
export function formatTimeWindow(
  startIso: string,
  endIso: string,
  language?: string,
  precision: keyof typeof windows = "second",
): string | null {
  const start = Date.parse(startIso);
  const end = Date.parse(endIso);
  if (Number.isNaN(start) || Number.isNaN(end)) return null;
  return windows[precision](language).formatRange(start, end);
}
