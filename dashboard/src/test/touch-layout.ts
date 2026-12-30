import { onTestFinished } from "vitest";
import { blockAfter, css } from "@/test/theme-tokens";

/**
 * Puts the running test on a touch layout: style.css's rules for a screen
 * below 64rem or a coarse pointer, out of their media block. jsdom evaluates
 * no media query and has no layout, but it cascades these rules, so
 * `getComputedStyle` answers the heights they ask for.
 */
export function applyTouchLayout() {
  const style = document.createElement("style");
  style.textContent = blockAfter(
    css,
    /\n@media \(width < 64rem\), \(pointer: coarse\) \{/,
  );
  document.head.append(style);
  onTestFinished(() => style.remove());
}
