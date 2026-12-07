import { type ReactNode, type Ref, useLayoutEffect, useRef } from "react";
import {
  type ShellBoxSize,
  useShellBoxHeight,
} from "@/common/hooks/use-shell-box-height";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  joinStartingClock,
  leaveStartingClock,
} from "@/common/lib/shell-starting-clock";
import { cn } from "@/common/lib/utils/utils";

// What the box draws until it is measured (the server render): Render's rule
// in CSS, with the top and the gap under it that the page has under the
// header's one-line bar (w1/198) and the divider (w1/235), measured at 1440,
// 800 and 390 px. Below 1024 px, or on a touch screen, the instance row and
// the Minimize row are 44 px tall.
const ESTIMATE_CLASS: Record<ShellBoxSize, string> = {
  page: "h-[max(300px,calc(100dvh-335px))] sm:max-lg:h-[max(300px,calc(100dvh-347px))] sm:pointer-coarse:h-[max(300px,calc(100dvh-347px))] max-sm:h-[max(300px,calc(100dvh-359px))]",
  maximized:
    "h-[max(300px,calc(100dvh-76px))] max-lg:h-[max(300px,calc(100dvh-88px))] pointer-coarse:h-[max(300px,calc(100dvh-88px))]",
  sample: "h-[300px]",
};

/** A status bar's line: one line, cut with an ellipsis, as Render's. */
export const STATUS_LINE_CLASS = "min-w-0 flex-1 truncate";

/** Where the terminal's text starts in the box (`inset-2`). */
export const SHELL_TERMINAL_INSET = "absolute inset-2";

/** A character cell of the terminal, relative to its container. */
export interface ShellCell {
  left: number;
  top: number;
  width: number | string;
  height: number;
}

// The first cell, where the starting indicator sits until the terminal says
// where its cursor is: the 13 px font's cell, as xterm.js lays it out.
const FIRST_CELL: ShellCell = { left: 0, top: 0, width: "1ch", height: 15 };
// Render's spinner: eight braille frames stepped across one cell.
const SPINNER_FRAMES = [..."⣾⣽⣻⢿⡿⣟⣯⣷"];
const STARTING_TEXT =
  "absolute font-mono text-[13px] whitespace-nowrap text-neutral-400";

/**
 * Render's sign that a shell is starting (docs/render-artifacts/
 * shell-page.md § Starting): a braille spinner in the terminal's cursor
 * cell, and, unless the shell is reconnecting (`labelled` false),
 * "Connecting…" two cells to its right, which becomes "Still connecting…"
 * after 6 s. It fades in after 150 ms, so a shell that is quick to start
 * never shows it. Every copy keeps one clock (`joinStartingClock`).
 */
export function ShellStarting({
  cell = FIRST_CELL,
  labelled = true,
  ref,
}: {
  cell?: ShellCell;
  labelled?: boolean;
  ref?: Ref<HTMLDivElement>;
}) {
  const { t } = useTranslations();
  const drawn = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const since = joinStartingClock();
    const layer = drawn.current?.parentElement;
    for (const animation of layer?.getAnimations?.({ subtree: true }) ?? []) {
      animation.startTime = since;
    }
    return leaveStartingClock;
  }, []);
  const width = typeof cell.width === "number" ? `${cell.width}px` : cell.width;
  const at = (cells: number) => ({
    left: `calc(${cell.left}px + ${cells} * ${width})`,
    top: cell.top,
    lineHeight: `${cell.height}px`,
  });
  return (
    <div
      ref={ref}
      data-shell-starting=""
      className={cn(
        SHELL_TERMINAL_INSET,
        "animate-shell-starting-enter pointer-events-none overflow-hidden",
      )}
    >
      <div ref={drawn} aria-hidden="true">
        <span
          className={cn(STARTING_TEXT, "overflow-hidden")}
          style={{ ...at(0), width, height: cell.height }}
        >
          <span className="animate-shell-spinner flex motion-reduce:animate-none">
            {SPINNER_FRAMES.map((frame) => (
              <span
                key={frame}
                className="relative -top-[2px] w-[1ch] shrink-0 text-center"
              >
                {frame}
              </span>
            ))}
          </span>
        </span>
        {labelled ? (
          <>
            <span
              className={cn(STARTING_TEXT, "animate-shell-connecting-first")}
              style={at(2)}
            >
              {t("services.shellConnecting")}
            </span>
            <span
              className={cn(STARTING_TEXT, "animate-shell-connecting-later")}
              style={at(2)}
            >
              {t("services.shellStillConnecting")}
            </span>
          </>
        ) : null}
      </div>
      {labelled ? (
        <span role="status" className="sr-only">
          {t("services.shellConnecting")}
        </span>
      ) : null}
    </div>
  );
}

/**
 * The service Shell's terminal box (w1/m692): the terminal over Render's
 * status bar, in one box, so the page never moves when the bar comes or
 * goes: the terminal refits to the room the bar leaves, as Render's does.
 * The bar shows only while a shell reconnects or after it ended (w1/203),
 * and its height is fixed (w1/200). The terminal, the waits before it opens,
 * the refusal in its place and the route's loading frames all draw this box,
 * so each has the same outer size. It imports no xterm.js, so the loading
 * frame can draw it.
 *
 * Its height is Render's (w1/m763, `useShellBoxHeight`): in the page, down to
 * the window's bottom less what follows it in its card (`data-shell-card`)
 * and the page's padding; maximized, to 16 px above the window's bottom;
 * never under 300 px. A Free service's sample terminal is Render's fixed
 * 300 px.
 *
 * `bar` is the status bar's content, or nothing for no bar, giving
 * `children` the whole box.
 */
export function ShellFrame({
  children,
  bar,
  testId,
  size = "page",
}: {
  children?: ReactNode;
  bar?: ReactNode;
  testId?: string;
  size?: ShellBoxSize;
}) {
  const { ref, height } = useShellBoxHeight<HTMLDivElement>(size);
  return (
    <div
      ref={ref}
      data-testid={testId}
      data-shell-box={size}
      style={height === null ? undefined : { height }}
      className={cn(
        "flex flex-col overflow-hidden rounded-md border bg-[#0a0a0a]",
        height === null && ESTIMATE_CLASS[size],
      )}
    >
      <div className="relative min-h-0 flex-1">{children}</div>
      {bar ? (
        // One height in every state (w1/200), border included: the "Start a
        // new shell" button (44 px on touch layouts) and its padding, as
        // Render's. Its line is cut to one line (`STATUS_LINE_CLASS`).
        <div
          role="status"
          className="flex h-[49px] shrink-0 items-center gap-3 border-t border-neutral-800 px-3 py-1 text-sm text-neutral-200 max-lg:h-[61px] pointer-coarse:h-[61px]"
        >
          {bar}
        </div>
      ) : null}
    </div>
  );
}

/**
 * Where the Shell's box sits (w1/m763): in the page, or, `maximized`, over
 * the whole window at the page's background, 16 px in from each edge, under
 * a right-aligned row holding `minimize`, as Render's maximized Shell is. The
 * box keeps its place in the tree either way, so the terminal in it is never
 * remounted: it keeps its session and its scrollback.
 */
export function ShellOverlay({
  maximized,
  minimize,
  children,
}: {
  maximized: boolean;
  minimize: ReactNode;
  children: ReactNode;
}) {
  return (
    <div
      data-shell-overlay={maximized ? "" : undefined}
      // `m-0`: the panel's stack spacing would otherwise push the overlay
      // off the window's top edge.
      className={cn(
        maximized && "bg-background fixed inset-0 z-50 m-0 overflow-y-auto p-4",
      )}
    >
      {maximized ? (
        <div className="mb-3 flex justify-end">{minimize}</div>
      ) : null}
      {children}
    </div>
  );
}
