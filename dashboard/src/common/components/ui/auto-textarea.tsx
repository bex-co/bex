import * as React from "react";

import { cn } from "@/common/lib/utils/utils.ts";

/**
 * A textarea as tall as its content, shaped to look exactly like `Input` while
 * single-line.
 *
 * Env values are the reason it exists (w2/m95 t002): every value field used to
 * be an `<input>`, and the browser flattens a pasted line break into a space
 * before the value ever reaches React state — so a pasted PEM key or JSON blob
 * was silently saved changed. A textarea keeps the newlines, and growing to fit
 * is what makes a multi-line value readable instead of a one-line smear.
 *
 * Masking uses `-webkit-text-security`, not `type="password"` (a textarea has no
 * type). It is supported by Chromium, WebKit and Firefox 137+; the value is
 * still selectable and copyable, exactly as a password input's is not — callers
 * that need true secrecy should not render the value at all.
 */
export const AUTO_TEXTAREA_MAX_ROWS = 10;

/** Every break a textarea draws as a new line. */
const LINE_BREAK = /\r\n?|\n/;

export function AutoTextarea({
  className,
  masked = false,
  maxRows = AUTO_TEXTAREA_MAX_ROWS,
  value,
  onChange,
  ref: callerRef,
  ...props
}: Omit<React.ComponentProps<"textarea">, "rows"> & {
  /** Render the value as dots, the closest a textarea gets to `type="password"`. */
  masked?: boolean;
  /** Rows to grow to before the field starts scrolling instead. */
  maxRows?: number;
}) {
  const ref = React.useRef<HTMLTextAreaElement>(null);
  React.useImperativeHandle(callerRef, () => ref.current!, []);

  const fit = React.useCallback(() => {
    const element = ref.current;
    if (!element) return;
    // Collapse first so shrinking is measured, not just growing.
    element.style.height = "auto";
    if (!element.scrollHeight) {
      // jsdom (and any layout-less environment) reports 0 — leave the element
      // alone rather than pinning it to a zero height.
      element.style.height = "";
      return;
    }
    const styles = window.getComputedStyle(element);
    const px = (value: string) => Number.parseFloat(value) || 0;
    const lineHeight = Number.parseFloat(styles.lineHeight);
    const padding = px(styles.paddingTop) + px(styles.paddingBottom);
    const border = px(styles.borderTopWidth) + px(styles.borderBottomWidth);
    // scrollHeight leaves out the border, which the border-box height holds:
    // without it the text lost 2 px and the field shrank 2 px after the
    // server's first paint (w1/190).
    const content = element.scrollHeight + border;
    const ceiling = Number.isFinite(lineHeight)
      ? lineHeight * maxRows + padding + border
      : Number.POSITIVE_INFINITY;
    element.style.height = `${Math.min(content, ceiling)}px`;
    element.style.overflowY = content > ceiling ? "auto" : "hidden";
  }, [maxRows]);

  // Re-fit on every value change, including ones the component did not cause
  // (an import that rewrites the draft, an undo, a generated secret).
  React.useLayoutEffect(fit, [fit, value, masked]);

  return (
    <textarea
      {...props}
      ref={ref}
      // The height before `fit` runs, which on a full load is the server's
      // first paint: one row for a value of ten lines pushed everything below
      // it down once the script ran (w3-routine/321). It follows the value
      // because `fit` measures down to it.
      rows={String(value ?? "").split(LINE_BREAK, maxRows).length}
      value={value}
      onChange={(event) => {
        onChange?.(event);
        // A controlled field fits once, as its new value renders (the effect
        // above): fitting here too measured every keystroke's layout twice.
        if (value === undefined) fit();
      }}
      data-slot="auto-textarea"
      // One line is Input's 36 px: the phone's 24 px line with 5 px of padding
      // and the border, and from `md` a 20 px line held at the 36 px minimum.
      className={cn(
        "placeholder:text-muted-foreground selection:bg-primary selection:text-primary-foreground dark:bg-input/30 border-muted-foreground/70 flex min-h-9 w-full min-w-0 resize-none rounded-md border bg-transparent px-3 py-[5px] text-base shadow-xs transition-[color,box-shadow] outline-none disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 md:py-1.5 md:text-sm",
        "focus-visible:border-ring focus-visible:ring-ring focus-visible:ring-2",
        "aria-invalid:ring-destructive aria-invalid:border-destructive",
        masked && "[-webkit-text-security:disc]",
        className,
      )}
    />
  );
}
