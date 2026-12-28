import { isStaleChunkError } from "@/common/lib/preload-error-reload";
import { pageTemplate } from "@/common/lib/telemetry-router";

/**
 * Browser crashes, told to the pod's log (`/api/client-errors`): a route that
 * breaks in one browser was visible to nobody but the person looking at it.
 *
 * A report says what broke and where in the build, never what was on the page:
 * the error's class (or React's code), the place in this build's own assets,
 * and the route template. An error's message may quote a name or an address, so
 * it stays here.
 */
export interface ClientErrorReport {
  /** `route`: the page was lost to the error screen. `chunk`: a file of this
   * build would not load. `script`: anything else uncaught. */
  kind: "route" | "chunk" | "script";
  name: string;
  /** The page's route template, `/services/$serviceId/logs`. */
  route: string;
  /** `index-1a2b3c4d.js:1:2345`; empty when no frame is this build's. */
  at: string;
}

export const CLIENT_ERRORS_PATH = "/api/client-errors";

/** A page in a crash loop reports this many different errors, then stops. */
const MAX_PER_PAGE = 10;

const sent = new Set<string>();
let currentRoute = () => "/";

/** Test seam: forget what this page has reported. */
export function resetClientErrorsForTests(): void {
  sent.clear();
}

const OWN_FRAME = /\/_assets\/([\w.$-]{1,120}\.js:\d{1,7}:\d{1,7})/;

function place(error: unknown): string {
  const stack = (error as { stack?: unknown } | null)?.stack;
  return typeof stack === "string" ? (OWN_FRAME.exec(stack)?.[1] ?? "") : "";
}

function className(error: unknown): string {
  if (!(error instanceof Error)) return "NonError";
  // React's code, and for a hydration mismatch (#418) which kind it was. The
  // arguments of its other errors may quote the page, so they stay here.
  const react =
    /^Minified React error #(\d{1,4})(?:; visit \S+?\?args\[\]=(text|HTML)&)?/.exec(
      error.message,
    );
  return react ? `React${react[1]}${react[2] ?? ""}` : error.name;
}

function send(report: ClientErrorReport): void {
  const key = JSON.stringify(report);
  if (sent.has(key) || sent.size >= MAX_PER_PAGE) return;
  sent.add(key);
  // `keepalive`: the page may be about to reload.
  void fetch(CLIENT_ERRORS_PATH, {
    method: "POST",
    keepalive: true,
    headers: { "Content-Type": "application/json" },
    body: key,
  }).catch(() => {});
}

/** Reports the error that put up the error screen. */
export function reportRouteCrash(error: unknown): void {
  send({
    kind: isStaleChunkError(error) ? "chunk" : "route",
    name: className(error),
    route: currentRoute(),
    at: place(error),
  });
}

/** Uncaught, and only when this build's own code is on the stack: a browser
 * extension's error, or a third party's, is not the dashboard's. */
function reportUncaught(error: unknown): void {
  const chunk = isStaleChunkError(error);
  const at = place(error);
  if (!chunk && !at) return;
  send({
    kind: chunk ? "chunk" : "script",
    name: className(error),
    route: currentRoute(),
    at,
  });
}

export function installClientErrorReports(
  router: { state: { matches: ReadonlyArray<{ fullPath?: unknown }> } },
  target: Pick<Window, "addEventListener"> = window,
): void {
  currentRoute = () => pageTemplate(router.state.matches);
  // React reports a hydration mismatch it recovered from here too.
  target.addEventListener("error", (event) => {
    reportUncaught((event as ErrorEvent).error);
  });
  target.addEventListener("unhandledrejection", (event) => {
    reportUncaught((event as PromiseRejectionEvent).reason);
  });
}
