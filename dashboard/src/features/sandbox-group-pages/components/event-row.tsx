import { useId, type ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { InstantTooltip } from "@/common/components/instant-tooltip";
import { LocalMonthDay } from "@/common/components/local-time";
import { cn } from "@/common/lib/utils/utils";
import { outcomeDotClass } from "@/features/sandbox-group-pages/lib/sandbox-view";

export const TIMELINE_LIST =
  "relative flex flex-col gap-1 before:absolute before:inset-y-3 before:start-2 before:w-px before:bg-border";
export const TIMELINE_ROW =
  "relative grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2";
export const TIMELINE_SUMMARY =
  "group/row flex min-h-9 min-w-0 items-center gap-2 rounded-md px-1 py-1.5 text-start text-sm leading-5";
export const TIMELINE_TIME =
  "text-muted-foreground rounded-sm px-1 text-xs leading-5 tabular-nums";

/**
 * A day's divider in the Events panel, its month and day as Render's reads
 * them ("Dec 25", w8-routine/m996), held at the panel's top while its day's
 * cards scroll under it.
 */
export function TimelineDateDivider({ instant }: { instant: string }) {
  return (
    <li
      role="presentation"
      className="bg-background sticky top-0 z-10 flex min-h-7 items-center ps-6 text-xs font-medium text-muted-foreground"
    >
      <span
        aria-hidden="true"
        className="bg-background absolute inset-y-0 start-0 w-4"
      />
      <LocalMonthDay value={instant} />
    </li>
  );
}

function elapsedTime(instant: string, begin: string | null): string {
  if (!begin) return "—";
  const milliseconds = Date.parse(instant) - Date.parse(begin);
  if (!Number.isFinite(milliseconds)) return "—";
  const seconds = Math.max(0, Math.floor(milliseconds / 1000));
  return [
    Math.floor(seconds / 3600),
    Math.floor(seconds / 60) % 60,
    seconds % 60,
  ]
    .map((part) => String(part).padStart(2, "0"))
    .join(":");
}

export function TimelineEventRow({
  event,
  startedAt,
  previous,
  open,
  onToggle,
  children,
  renderDetails,
}: {
  event: { outcome: string; timestamp: string };
  startedAt: string | null;
  /** The card above's time: the timestamp card's From previous, as on
   *  Render (`Kv`, w8-routine/m996). */
  previous?: string;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
  renderDetails?: () => ReactNode;
}) {
  const id = useId();
  const panel = `${id}-details`;
  const summary = (
    <>
      <span
        aria-hidden="true"
        className="bg-background relative flex size-2 shrink-0 items-center justify-center"
      >
        <span
          className={cn(
            "absolute inset-0 rounded-full",
            outcomeDotClass(event.outcome),
            renderDetails &&
              "group-hover/row:hidden group-focus-visible/row:hidden",
          )}
        />
        {renderDetails && (
          <ChevronDown
            className={cn(
              "text-muted-foreground absolute -inset-1 hidden size-4 group-hover/row:block group-focus-visible/row:block",
              !open && "-rotate-90",
            )}
          />
        )}
      </span>
      {children}
    </>
  );
  return (
    <li className={TIMELINE_ROW}>
      {renderDetails ? (
        <button
          type="button"
          id={id}
          aria-expanded={open}
          aria-controls={open ? panel : undefined}
          onClick={onToggle}
          className={cn(
            TIMELINE_SUMMARY,
            "hover:bg-muted/60 focus-visible:outline-2 focus-visible:outline-ring",
          )}
        >
          {summary}
        </button>
      ) : (
        <div className={TIMELINE_SUMMARY}>{summary}</div>
      )}
      <InstantTooltip
        value={event.timestamp}
        previous={previous}
        className={TIMELINE_TIME}
      >
        {elapsedTime(event.timestamp, startedAt)}
      </InstantTooltip>
      {open && renderDetails && (
        <div
          id={panel}
          role="region"
          aria-labelledby={id}
          className="col-span-2 min-w-0 py-1 ps-6"
        >
          {renderDetails()}
        </div>
      )}
    </li>
  );
}
