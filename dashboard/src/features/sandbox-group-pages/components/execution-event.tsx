import { useId, useLayoutEffect, useState, type ReactNode } from "react";
import { ChevronDown, ChevronUp, ScrollText } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { CopyButton } from "@/common/components/copy-button";
import { LocalDateTime } from "@/common/components/local-time";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatDuration } from "@/common/lib/format/format-duration";
import { cn } from "@/common/lib/utils/utils";
import type { SandboxEventRow } from "@/features/sandbox-group-pages/hooks/use-group-pages";
import { executionLogRange } from "@/features/sandbox-group-pages/lib/sandbox-logs";
import { outcomeDotClass } from "@/features/sandbox-group-pages/lib/sandbox-view";
import type { LogRange } from "@/features/logs/lib/log-range";
import { IdWithCopy } from "./parts";

type ExecutionEventRow = Extract<
  SandboxEventRow,
  { __typename: "SandboxExecutionEvent" }
>;

/**
 * A command's or a file transfer's event in the drawer's Events (w1/225), as
 * Render's timeline draws it (`SandboxEventTimelineEvent`, index-C1TLYQNg.js,
 * read 2026-12-06): an event with a full command is a button that expands
 * into its card, its marker turning into a chevron under the pointer.
 */
export function ExecutionEvent({
  event,
  open,
  onToggle,
  onViewLogs,
}: {
  event: ExecutionEventRow;
  open: boolean;
  onToggle: () => void;
  /** Opens the Logs tab on a command's run; absent without logs access. */
  onViewLogs?: (range: LogRange) => void;
}) {
  const { t } = useTranslations();
  const id = useId();
  const panelId = `${id}-panel`;
  const text = event.fullCommand ?? "";
  const expandable = text !== "";
  const summary = (
    <>
      <span aria-hidden="true" className="relative mt-1.5 size-2 shrink-0">
        <span
          className={cn(
            "absolute inset-0 rounded-full",
            outcomeDotClass(event.outcome),
            expandable &&
              "group-hover/row:invisible group-focus-visible/row:invisible",
          )}
        />
        {expandable ? (
          <ChevronDown
            className={cn(
              "text-muted-foreground absolute -inset-1 hidden size-4 group-hover/row:block group-focus-visible/row:block",
              !open && "-rotate-90",
            )}
          />
        ) : null}
      </span>
      <span className="block min-w-0 space-y-0.5">
        <span
          className="block truncate font-mono text-sm"
          title={event.fullCommand ?? undefined}
        >
          {event.fullCommand || event.summary}
        </span>
        <span className="text-muted-foreground block text-xs">
          {event.executionType === "files"
            ? t("sandboxGroupPages.eventFileTransfer", {
                operation: event.operation,
              })
            : t("sandboxGroupPages.eventCommand", {
                operation: event.operation,
              })}
          {event.exitCode != null
            ? ` · ${t("sandboxGroupPages.exitCode", { code: event.exitCode })}`
            : ""}
        </span>
        {/* Inline in a line of the row's own type, as a lifecycle event's
            time is, so the row has the Events frame's height. */}
        <span className="block">
          <span className="text-muted-foreground text-xs">
            <LocalDateTime value={event.timestamp} />
          </span>
        </span>
      </span>
    </>
  );
  if (!expandable) {
    return <div className="flex gap-3">{summary}</div>;
  }
  return (
    <>
      {/* The negative margin lets the hover fill reach past the row without
          moving it; the list item is a flex column, so it does not collapse
          through the list. */}
      <button
        type="button"
        id={id}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={onToggle}
        className="group/row hover:bg-muted/60 focus-visible:ring-ring -m-1 flex min-w-0 gap-3 rounded-md p-1 text-left focus-visible:ring-2 focus-visible:outline-none"
      >
        {summary}
      </button>
      {open ? (
        <div
          id={panelId}
          role="region"
          aria-labelledby={id}
          className="pt-2 pl-5"
        >
          <ExecutionCard event={event} text={text} onViewLogs={onViewLogs} />
        </div>
      ) : null}
    </>
  );
}

/**
 * Render's drawer card for an execution (`_me`): the code block, then Exit
 * code while there is one, Duration once the command ended, and the
 * execution's id with its copy button.
 */
function ExecutionCard({
  event,
  text,
  onViewLogs,
}: {
  event: ExecutionEventRow;
  text: string;
  onViewLogs?: (range: LogRange) => void;
}) {
  const { t, i18n } = useTranslations();
  const command = event.executionType !== "files";
  // Render times a run that reported its end: one with an exit code, or a
  // streamed command, which ends without one.
  const timed =
    event.exitCode != null ||
    (event.executionType === "runs" && event.operation === "stream");
  const durationMs =
    timed && event.startedAt && event.completedAt
      ? Date.parse(event.completedAt) - Date.parse(event.startedAt)
      : NaN;
  const rows: { label: string; value: ReactNode }[] = [
    ...(event.exitCode != null
      ? [
          {
            label: t("sandboxGroupPages.eventExitCode"),
            value: String(event.exitCode),
          },
        ]
      : []),
    ...(Number.isFinite(durationMs)
      ? [
          {
            label: t("sandboxGroupPages.detailDuration"),
            value: formatDuration(durationMs, i18n.language),
          },
        ]
      : []),
    {
      label: t("sandboxGroupPages.eventExecutionId"),
      value: (
        <IdWithCopy
          id={event.executionId}
          label={t("sandboxGroupPages.copyExecutionId")}
        />
      ),
    },
  ];
  return (
    <div className="flex min-w-0 flex-col overflow-hidden rounded-md border">
      <EventCodeBlock
        title={
          command
            ? t("sandboxGroupPages.eventFullCommand")
            : t("sandboxGroupPages.eventPath")
        }
        copyLabel={
          command
            ? t("sandboxGroupPages.copyFullCommand")
            : t("sandboxGroupPages.copyPath")
        }
        text={text}
        onViewLogs={
          command && onViewLogs
            ? () => onViewLogs(executionLogRange(event))
            : undefined
        }
      />
      <div className="grid gap-3 border-t p-4">
        {rows.map((row) => (
          <dl
            key={row.label}
            className="grid min-h-6 grid-cols-[auto_minmax(0,1fr)] items-center gap-4 text-sm"
          >
            <dt className="text-muted-foreground">{row.label}</dt>
            <dd className="flex min-w-0 justify-end truncate">{row.value}</dd>
          </dl>
        ))}
      </div>
    </div>
  );
}

/**
 * Render's code block (`gme`): its title over the text, View in logs (an
 * icon with its name as a tooltip) and Copy in its header, and the text cut
 * at 7.5rem with a fade and Show more once it runs longer.
 */
function EventCodeBlock({
  title,
  copyLabel,
  text,
  onViewLogs,
}: {
  title: string;
  copyLabel: string;
  text: string;
  onViewLogs?: () => void;
}) {
  const { t } = useTranslations();
  const [pre, setPre] = useState<HTMLPreElement | null>(null);
  const [expanded, setExpanded] = useState(false);
  const overflowing = useOverflowing(pre, text, !expanded);
  return (
    <div className="bg-muted">
      <div className="flex items-center justify-between gap-2 pt-2 pr-2 pb-1 pl-4">
        <h3 className="text-muted-foreground font-mono text-xs tracking-wide uppercase">
          {title}
        </h3>
        <div className="flex">
          {onViewLogs ? (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t("sandboxGroupPages.viewInLogs")}
                  onClick={onViewLogs}
                >
                  <ScrollText />
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                {t("sandboxGroupPages.viewInLogs")}
              </TooltipContent>
            </Tooltip>
          ) : null}
          <CopyButton
            value={text}
            label={copyLabel}
            successText={t("sandboxGroupPages.copied")}
            errorText={t("sandboxGroupPages.copyError")}
          />
        </div>
      </div>
      <div className="relative">
        <pre
          ref={setPre}
          className={cn(
            "px-4 pb-2.5 font-mono text-sm whitespace-pre-wrap [overflow-wrap:anywhere]",
            !expanded && "max-h-[7.5rem] overflow-hidden",
          )}
        >
          <code>{text}</code>
        </pre>
        {overflowing && !expanded ? (
          <div
            aria-hidden="true"
            className="from-muted pointer-events-none absolute inset-x-0 bottom-0 h-6 bg-linear-to-t to-transparent"
          />
        ) : null}
      </div>
      {overflowing ? (
        <div className="flex justify-end pr-2 pb-1">
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={expanded}
            onClick={() => setExpanded((value) => !value)}
          >
            {expanded
              ? t("sandboxGroupPages.showLess")
              : t("sandboxGroupPages.showMore")}
            {expanded ? <ChevronUp /> : <ChevronDown />}
          </Button>
        </div>
      ) : null}
    </div>
  );
}

/**
 * Whether the element's content runs past its height, re-measured as it
 * resizes while `enabled`; it keeps its last answer while not, so Show less
 * stays once the text is shown whole.
 */
function useOverflowing(
  element: HTMLElement | null,
  content: string,
  enabled: boolean,
): boolean {
  const [overflowing, setOverflowing] = useState(false);
  useLayoutEffect(() => {
    if (!enabled || !element) return;
    const measure = () =>
      setOverflowing(
        element.clientHeight > 0 &&
          element.scrollHeight > element.clientHeight + 1,
      );
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, [element, content, enabled]);
  return overflowing;
}
