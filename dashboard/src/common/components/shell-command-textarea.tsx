import type { ComponentProps } from "react";
import { AutoTextarea } from "@/common/components/ui/auto-textarea";
import { isEnterPress } from "@/common/lib/confirm-on-enter";
import { cn } from "@/common/lib/utils/utils";

/**
 * The field a shell command is edited in (w3-routine/304): an `Input` to the
 * eye and to the keyboard while the command is one line, and a taller field
 * for a command of several, which the API and a `render.yaml` block can store.
 * A browser drops line breaks from an `<input>`'s value, so typing one
 * character into `cd app⏎npm start` there saved `cd appnpm start`.
 *
 * Enter never adds a line: unless the caller handled it, it presses the form's
 * submit button, as it does from an input. Shift+Enter adds one, and a paste
 * keeps its own. A line longer than the field runs past its edge, as in an
 * input, so every break on screen is one in the command.
 *
 * `--field-height` is one line's height, for a caller whose inputs are taller.
 */
export function ShellCommandTextarea({
  className,
  onKeyDown,
  ...props
}: Omit<ComponentProps<typeof AutoTextarea>, "masked" | "wrap">) {
  return (
    <AutoTextarea
      autoComplete="off"
      spellCheck={false}
      {...props}
      wrap="off"
      className={cn(
        "scrollbar-none font-mono [--field-height:--spacing(9)]",
        // Saved but not being edited, more lines than fit still scroll.
        "disabled:pointer-events-auto",
        // Centres one line of any size in the field's height, as an input
        // does; the 2 px are the border.
        "min-h-(--field-height) py-[calc((var(--field-height)-1lh-2px)/2)] md:py-[calc((var(--field-height)-1lh-2px)/2)]",
        className,
      )}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        if (event.defaultPrevented || event.shiftKey || !isEnterPress(event))
          return;
        event.preventDefault();
        // A disabled button ignores the click, so an invalid form stays put.
        event.currentTarget.form
          ?.querySelector<HTMLButtonElement>("button[type=submit]")
          ?.click();
      }}
    />
  );
}
