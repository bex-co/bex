import type { ReactNode } from "react";

import { cn } from "@/common/lib/utils/utils";
import { SkeletonSpan, SkeletonText } from "@/common/components/ui/skeleton";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  formatDateTime,
  formatDateLong,
  formatDateTimeShapes,
} from "@/common/lib/format/format-date-time";
import {
  formatDateTimeWithZone,
  formatMonthDayTimeWithZone,
} from "@/common/lib/format/format-instant";
import { formatMonthDay } from "@/common/lib/format/format-clock-time";

interface LocalTimeProps {
  /** RFC3339/ISO instant to render in the viewer's local timezone. */
  value: string | null | undefined;
  /** Rendered when `value` is missing or unparseable. Defaults to an em dash. */
  fallback?: ReactNode;
  className?: string;
  /** `title` attribute — usually the exact instant behind the text. */
  title?: string;
  /**
   * Element to render. `time` (the default) also carries the machine-readable
   * instant in `dateTime`; pass `span` when the call site already sits inside a
   * `<time>` (nesting `<time>` is invalid HTML).
   */
  as?: "time" | "span";
}

/**
 * The reserved-width placeholder shown until hydration completes. `formatDateTime`
 * / `formatDateLong` read the *runtime's* timezone (UTC in the SSR container, the
 * viewer's in the browser), so the server can't know the correct local text —
 * rendering it during SSR bakes a wrong, UTC-clock value into the markup that
 * `suppressHydrationWarning` then freezes on screen (w6/030 → w6/m107). Deferring
 * to a post-hydration render is the only way to show the viewer's own time without
 * ever flashing a wrong one.
 */
function LocalTime({
  value,
  format,
  fallback = "—",
  className,
  title,
  as = "time",
  placeholderClassName,
}: LocalTimeProps & {
  format: (iso: string, language: string) => string | null;
  placeholderClassName: string;
}) {
  const hydrated = useIsHydrated();
  const { i18n } = useTranslations();
  const parsed = value && !Number.isNaN(Date.parse(value)) ? value : null;
  if (!parsed) return <>{fallback}</>;

  // The bar is phrasing content, as the `<time>`/`<span>` around it must
  // hold: a `<div>` there is moved out of an enclosing `<p>` by the HTML
  // parser, and the server's markup then fails to hydrate (React #418, the
  // cron header's "Last successful run", w3/m555).
  const content = !hydrated ? (
    <span
      className={cn(
        "relative inline-block h-4 align-[-0.2em]",
        placeholderClassName,
      )}
    >
      <SkeletonSpan />
    </span>
  ) : (
    (format(parsed, i18n.language) ?? fallback)
  );

  return as === "span" ? (
    <span className={className} title={title}>
      {content}
    </span>
  ) : (
    <time dateTime={parsed} className={className} title={title}>
      {content}
    </time>
  );
}

/**
 * Absolute date + time in the viewer's local timezone ("July 16, 2026 at 12:57
 * AM"), with the hydration guard baked in — the client-safe counterpart of
 * `formatDateTime`. Every UI call site should use this (or `useLocalDateTime`
 * for string/attribute contexts) instead of calling the formatter directly in a
 * render body.
 */
export function LocalDateTime(props: LocalTimeProps) {
  return (
    <LocalTime {...props} format={formatDateTime} placeholderClassName="w-40" />
  );
}

/** `LocalDateTime` with the zone's name after the time ("… at 9:00 AM PST"),
 *  as Render's cron job header dates its last run (w3/m643). */
export function LocalDateTimeWithZone(props: LocalTimeProps) {
  return (
    <LocalTime
      {...props}
      format={formatDateTimeWithZone}
      placeholderClassName="w-56"
    />
  );
}

/** Month, day and the clock to the second, then the zone's name ("Dec 25
 *  3:14:07 AM PST"), as Render's sandbox event cards end with it
 *  (w8-routine/m996). */
export function LocalMonthDayTimeWithZone(props: LocalTimeProps) {
  return (
    <LocalTime
      {...props}
      format={formatMonthDayTimeWithZone}
      placeholderClassName="w-40"
    />
  );
}

/** Month and day ("Dec 25"), as Render's sandbox drawer dates its day
 *  dividers (w8-routine/m996). */
export function LocalMonthDay(props: LocalTimeProps) {
  return (
    <LocalTime {...props} format={formatMonthDay} placeholderClassName="w-12" />
  );
}

/**
 * `LocalDateTime` in a box that, from the server render on, takes the room the
 * reading will once the browser draws it in the viewer's zone, so nothing
 * under it moves when it does (w1/237). The room is every shape the reading
 * can take in any zone (`formatDateTimeShapes`), laid out invisibly in one
 * grid cell; until hydration a bar on each line stands where the time goes.
 * Its digits are tabular, as wide as the shapes' figure spaces, and it wraps
 * only between words, where the shapes do, in CJK too. `lead` comes before
 * the time on the same lines, and `leadRoom` holds its place in the room: as
 * wide, without repeating its text. `value` must be an instant (`isInstant`).
 */
export function ReservedLocalDateTime({
  value,
  lead,
  leadRoom,
  className,
}: {
  value: string;
  lead?: ReactNode;
  leadRoom?: ReactNode;
  /** The time's own classes, which its room shares. */
  className?: string;
}) {
  const hydrated = useIsHydrated();
  const { i18n } = useTranslations();
  const shapes = formatDateTimeShapes(value, i18n.language);
  // The shapes are the runtime's CLDR text, which a browser's ICU may spell
  // differently from the server's; either fills the room, so the server's
  // text is kept.
  return (
    <span className="grid break-keep tabular-nums">
      {shapes.map((shape) => (
        <span key={shape} aria-hidden className="invisible [grid-area:1/1]">
          {leadRoom}
          <span className={className} suppressHydrationWarning>
            {shape}
          </span>
        </span>
      ))}
      <span className="[grid-area:1/1]">
        {lead}
        <time dateTime={value} className={className}>
          {hydrated ? (
            (formatDateTime(value, i18n.language) ?? "—")
          ) : (
            <SkeletonText suppressHydrationWarning>{shapes[0]}</SkeletonText>
          )}
        </time>
      </span>
    </span>
  );
}

/**
 * Absolute date in the viewer's local timezone ("July 16, 2026"), with the
 * hydration guard baked in — the client-safe counterpart of `formatDateLong`.
 * Narrower divergence than `LocalDateTime` (only instants within the local/UTC
 * gap around a calendar-day boundary land on different days) but the same root
 * cause, so it takes the same treatment.
 */
export function LocalDate(props: LocalTimeProps) {
  return (
    <LocalTime {...props} format={formatDateLong} placeholderClassName="w-28" />
  );
}
