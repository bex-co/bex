/**
 * Marks an UnavailableError. In the message, because the router serializes only
 * an error's message into the document, so it is all that hydration can read.
 */
const PREFIX = "bex_unavailable: ";

/**
 * A page could not be drawn because something behind it failed or did not
 * answer in time (w39/m3): Kratos, when the session check could not tell, or
 * bex-api, when a server render or a browser's query ran out of time. The route error page draws it
 * as a temporary outage to retry, and the document answers 503.
 */
export class UnavailableError extends Error {
  /** `what` names the failed dependency for the pod log; it is never shown. */
  constructor(what: string) {
    super(PREFIX + what);
    this.name = "UnavailableError";
  }
}

/** Whether `error` is an UnavailableError, also after hydration rebuilt it. */
export function isUnavailableError(error: unknown): boolean {
  const message = (error as { message?: unknown } | null | undefined)?.message;
  return typeof message === "string" && message.startsWith(PREFIX);
}
