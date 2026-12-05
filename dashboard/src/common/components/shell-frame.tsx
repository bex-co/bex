import type { ReactNode } from "react";
import {
  type ShellBoxSize,
  useShellBoxHeight,
} from "@/common/hooks/use-shell-box-height";
import { cn } from "@/common/lib/utils/utils";

// What the box draws until it is measured (the server render): Render's rule
// in CSS, with the top and the gap under it that the page has under the
// header's one-line bar (w1/198), measured at 1440, 800 and 390 px. Below
// 1024 px, or on a touch screen, the instance row and the Minimize row are
// 44 px tall.
const ESTIMATE_CLASS: Record<ShellBoxSize, string> = {
  page: "h-[max(300px,calc(100dvh-322px))] sm:max-lg:h-[max(300px,calc(100dvh-334px))] sm:pointer-coarse:h-[max(300px,calc(100dvh-334px))] max-sm:h-[max(300px,calc(100dvh-346px))]",
  maximized:
    "h-[max(300px,calc(100dvh-76px))] max-lg:h-[max(300px,calc(100dvh-88px))] pointer-coarse:h-[max(300px,calc(100dvh-88px))]",
  sample: "h-[300px]",
};

/** A status bar's line: at most the two lines its bar holds (w1/200). */
export const STATUS_LINE_CLASS = "line-clamp-2 min-w-0 flex-1 break-words";

/**
 * The service Shell's terminal box (w1/m692): the terminal over Render's
 * status bar, in one box, so a status that comes, goes or wraps never moves
 * the page, nor, as the bar's height is fixed (w1/200), the terminal's
 * bottom. The terminal, the waits before it opens, the refusal in its place
 * and the route's loading frames all draw this box, so each has the same
 * outer size. It imports no xterm.js, so the loading frame can draw it.
 *
 * Its height is Render's (w1/m763, `useShellBoxHeight`): in the page, down to
 * the window's bottom less what follows it in its card (`data-shell-card`)
 * and the page's padding; maximized, to 16 px above the window's bottom;
 * never under 300 px. A Free service's sample terminal is Render's fixed
 * 300 px.
 *
 * `bar` is the status bar's content; null keeps its row empty, and false
 * leaves the row out, giving `children` the whole box.
 */
export function ShellFrame({
  children,
  bar = null,
  testId,
  size = "page",
}: {
  children?: ReactNode;
  bar?: ReactNode | false;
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
      {bar !== false && (
        // One height in every state and in the frames (w1/200), border
        // included: two lines beside the "Start a new shell" button (44 px on
        // touch layouts), so the terminal keeps its rows whatever the bar
        // says. Its line is clamped to those two lines (`STATUS_LINE_CLASS`).
        <div
          role="status"
          className="flex h-[49px] shrink-0 items-center gap-3 border-t border-neutral-800 px-3 py-1 text-sm text-neutral-200 max-lg:h-[61px] pointer-coarse:h-[61px]"
        >
          {bar}
        </div>
      )}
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
