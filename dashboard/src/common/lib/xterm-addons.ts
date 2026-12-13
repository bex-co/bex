import type { Terminal } from "@xterm/xterm";
import type { Unicode11Addon } from "@xterm/addon-unicode11";
import type { WebglAddon } from "@xterm/addon-webgl";

/**
 * Render's Shell (and its sandbox shell) draw with xterm.js's WebGL renderer
 * and measure characters with Unicode 11 widths (w6/284; Render's
 * `shell_webgl_renderer` flag is gone from its bundle, read 2026-12-12).
 * Call before `term.open`: the Unicode 11 addon makes CJK and emoji two cells
 * wide, as the shell's own `wcwidth` counts them.
 */
export function enableUnicode11(term: Terminal, Addon: typeof Unicode11Addon) {
  term.loadAddon(new Addon());
  term.unicode.activeVersion = "11";
}

/**
 * Call after `term.open`. Draws with WebGL; when the browser has no WebGL, or
 * the GPU context is lost, the addon is disposed and xterm.js falls back to its
 * DOM renderer, so the terminal never goes blank.
 */
export function enableWebglRenderer(term: Terminal, Addon: typeof WebglAddon) {
  try {
    const webgl = new Addon();
    webgl.onContextLoss(() => webgl.dispose());
    term.loadAddon(webgl);
  } catch {
    // No WebGL: the DOM renderer stays.
  }
}
