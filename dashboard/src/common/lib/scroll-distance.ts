/** How far a scroller's reader is from its bottom edge, in pixels: the log
 *  explorer's pin and the sandbox Events panel's end read it. */
export const fromBottom = (el: HTMLElement) =>
  el.scrollHeight - el.scrollTop - el.clientHeight;
