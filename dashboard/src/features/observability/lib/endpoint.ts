// Render's Log Endpoint check (its Add Log Stream dialog, captured in
// docs/render-artifacts/observability-page.md): a `host:port`, or a full
// http(s):// URL. bex-api checks the address again on write; this only keeps
// an obvious typo from a round trip.
const HOST_PORT =
  /^(([a-zA-Z0-9]|[a-zA-Z0-9][a-zA-Z0-9-]*[a-zA-Z0-9])\.)*([A-Za-z0-9]|[A-Za-z0-9][A-Za-z0-9-]*[A-Za-z0-9])(:\d+)$/;
const HTTP_URL = /^https?:\/\/\S+$/;

/** The locale key of why `value` is not a log endpoint, or null when it is one (or blank: the form decides whether blank may pass). */
export function logEndpointError(value: string): string | null {
  const v = value.trim();
  if (v === "") return null;
  return HTTP_URL.test(v) || HOST_PORT.test(v)
    ? null
    : "observability.endpointInvalid";
}
