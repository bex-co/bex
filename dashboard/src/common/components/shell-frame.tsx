import type { ReactNode } from "react";

/**
 * The service Shell's terminal box (w1/m692): the terminal over Render's
 * status bar, in one box of a fixed height, so a status that comes, goes or
 * wraps never moves the page. The terminal, the waits before it opens, the
 * refusal in its place and the route's loading frame all draw this box, so
 * each has the same outer size. It imports no xterm.js, so the loading frame
 * can draw it.
 *
 * `bar` is the status bar's content; null keeps its row empty, and false
 * leaves the row out, giving `children` the whole box.
 */
export function ShellFrame({
  children,
  bar = null,
  testId,
}: {
  children?: ReactNode;
  bar?: ReactNode | false;
  testId?: string;
}) {
  return (
    <div
      data-testid={testId}
      className="flex h-[430px] flex-col overflow-hidden rounded-md border bg-[#0a0a0a]"
    >
      <div className="relative min-h-0 flex-1">{children}</div>
      {bar !== false && (
        // Tall enough, border included, for the "Start a new shell" button
        // (44 px on touch layouts) beside two lines, in every state, so the
        // terminal keeps its rows when the button comes.
        <div
          role="status"
          className="flex min-h-[49px] shrink-0 items-center gap-3 border-t border-neutral-800 px-3 py-2 text-sm text-neutral-200 max-lg:min-h-[61px] pointer-coarse:min-h-[61px]"
        >
          {bar}
        </div>
      )}
    </div>
  );
}
