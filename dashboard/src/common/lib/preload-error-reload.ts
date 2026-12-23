/**
 * Reload once per build when a dynamic import the page cannot do without fails
 * (w4/651), and never for one that is only a guess (w39/m4).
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
 * reloads under the same guard; one that does not is its caller's to show.
 *
 * The guard is a sessionStorage key holding the build id that reloaded, so a
 * persistent failure cannot loop, and a newer build re-arms it. The event is
 * not cancelled: cancelling would hand the importer an undefined module.
 */
export const PRELOAD_RELOAD_KEY = "bex:preload-error-reload";

/** Stamped by vite.config.ts at build time; "dev" in dev and tests. */
const BUILD_ID = import.meta.env.VITE_BEX_BUILD_ID ?? "dev";

/** Reloads the document unless this build already did in this tab. */
export function reloadOncePerBuild(
  storage: Pick<Storage, "getItem" | "setItem"> = sessionStorage,
  reload: () => void = () => window.location.reload(),
  buildId: string = BUILD_ID,
): void {
  if (storage.getItem(PRELOAD_RELOAD_KEY) === buildId) return;
  storage.setItem(PRELOAD_RELOAD_KEY, buildId);
  reload();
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
  reloadOnce: () => void = reloadOncePerBuild,
): void {
  let inUse = false;
  for (const type of INPUT_EVENTS) {
    target.addEventListener(type, () => (inUse = true), {
      capture: true,
      once: true,
      passive: true,
    });
  }
  target.addEventListener("vite:preloadError", () => {
    const { location, resolvedLocation } = router.state;
    const navigating = resolvedLocation?.pathname !== location.pathname;
    if (inUse && !navigating) return;
    reloadOnce();
  });
}
