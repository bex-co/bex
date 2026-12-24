/**
 * A redirect to a page of this dashboard. `Location` is the path itself, which
 * the browser resolves against the address it used: behind the ingress the
 * server sees `http://…` for a page the browser opened over `https://…`, so an
 * absolute URL built from the request would name the wrong scheme.
 *
 * Only a root-relative path is accepted. A redirect to another origin (Hydra,
 * an OAuth client) stays an absolute `Response.redirect`.
 */
export function localRedirect(path: string, status: 302 | 303): Response {
  // `//host` and `/\host` name another origin, and the URL parser drops tabs
  // and newlines before it looks.
  // eslint-disable-next-line no-control-regex
  if (!/^\/(?![/\\])[^\u0000-\u001f]*$/.test(path)) {
    throw new TypeError("localRedirect takes a root-relative path");
  }
  return new Response(null, {
    status,
    headers: { Location: path, "Cache-Control": "no-store" },
  });
}
