/**
 * Reload the page, a bounded number of times for each build, when a dynamic
 * import it cannot do without fails (w4/651), and never for one that is only a
 * guess (w39/m4).
 *
 * During a rollout's old/new pod overlap, one page load can fetch some chunks
 * from a pod that does not have them, and a tab left open across a deploy asks
 * for chunks that are gone. Vite reports each such failure as a
 * `vite:preloadError` event on window before rethrowing it. TanStack Router's
 * own reload (one per error message) and ErrorPage's Try again (w4/269) stay;
 * this covers the loads where TanStack's one reload is already spent and the
 * page would end on "Something went wrong".
 *
 * The event does not say who asked. Hovering, focusing or touching a link
 * preloads its page, so on a page someone is using a failure reloads only
 * while a navigation to another path is pending: by then the address is the
 * destination's, and what was typed has been given up. A failure that takes
 * the page away later (a lazy panel of the new page) reaches ErrorPage, which
 * reloads within the same bound; one that does not is its caller's to show.
 *
 * The first reload comes at once. It can meet the other pod again, so the later
 * ones wait, and ask again when the wait is over: only a page that is still
 * loading, or that ErrorPage has replaced, is then reloaded.
 *
 * A sessionStorage key for each build counts that build's reloads, so neither a
 * chunk that is gone for good nor two builds answering in turn can loop, and a
 * newer build starts afresh. The event is not cancelled: cancelling would hand
 * the importer an undefined module.
 */

/**
 * How long a page waits before each reload for a file that would not load: the
 * chunks' here, and the entry script's (entry-reload-script.tsx), which asks for
 * a stylesheet again after the same waits. They add up to 31 seconds, to outlast
 * the overlap: 16 on production while its two replicas were replaced in turn.
 */
export const RELOAD_WAITS = [0, 1_000, 2_000, 4_000, 8_000, 16_000];

/** The build id is stamped by vite.config.ts; "dev" in dev and tests. */
function storageKey(): string {
  return `bex:preload-error-reload:${import.meta.env.VITE_BEX_BUILD_ID ?? "dev"}`;
}

/** How often this build has reloaded this tab. */
function reloadsUsed(): number {
  try {
    return Number(sessionStorage.getItem(storageKey()));
  } catch {
    return Infinity; // No storage, so nothing would bound them.
  }
}

/** Who wants the reload that is on its way; each says whether it still does. */
let wanted: (() => boolean)[] = [];

/** Test seam: what a new document starts with. */
export function resetReloadForTests(): void {
  wanted = [];
}

/** Whether a reload is on its way, or this build may have one more. */
export function reloadIsLeft(): boolean {
  return wanted.length > 0 || reloadsUsed() < RELOAD_WAITS.length;
}

/**
 * Reloads the document after this build's next wait, unless it has had them
 * all, and returns that wait. When it is over somebody must still want the
 * reload; the first one does not wait.
 */
export function reloadWithinBound(stillWanted: () => boolean): number {
  const used = reloadsUsed();
  if (!(used < RELOAD_WAITS.length)) return 0;
  const wait = RELOAD_WAITS[used];
  wanted.push(stillWanted);
  if (wanted.length > 1) return wait;
  const reload = () => {
    try {
      sessionStorage.setItem(storageKey(), String(used + 1));
    } catch {
      return; // Uncounted, it could come for ever.
    }
    window.location.reload();
  };
  if (wait === 0) {
    reload();
  } else {
    setTimeout(() => {
      if (wanted.some((ask) => ask())) reload();
      else wanted = [];
    }, wait);
  }
  return wait;
}

/**
 * Whether an error is a chunk that would not load: the Chrome, Firefox and
 * Safari module-load messages and Vite's own for a stylesheet. A data
 * request's "Failed to fetch" is not one.
 */
export function isStaleChunkError(error: unknown): boolean {
  const message = (error as { message?: unknown } | null)?.message;
  return (
    typeof message === "string" &&
    (message.startsWith("Failed to fetch dynamically imported module") ||
      message.startsWith("error loading dynamically imported module") ||
      message.startsWith("Importing a module script failed") ||
      message.startsWith("Unable to preload CSS for"))
  );
}

/** Structural, as telemetry-router.ts's: the router's own types slow tsc's
 * inference of the route tree. */
interface NavigatingRouter {
  state: {
    location: { pathname: string };
    /** The last location that finished loading; unset until the first has. */
    resolvedLocation?: { pathname: string };
  };
}

/** The first of these means someone is using the page. A preload needs one. */
const INPUT_EVENTS = ["mouseover", "touchstart", "keydown", "focusin"];

export function installPreloadErrorReload(
  router: NavigatingRouter,
  target: Pick<Window, "addEventListener"> = window,
): void {
  let inUse = false;
  for (const type of INPUT_EVENTS) {
    target.addEventListener(type, () => (inUse = true), {
      capture: true,
      once: true,
      passive: true,
    });
  }
  const loading = () => {
    const { location, resolvedLocation } = router.state;
    return resolvedLocation?.pathname !== location.pathname;
  };
  target.addEventListener("vite:preloadError", () => {
    if (!inUse || loading()) reloadWithinBound(loading);
  });
}
