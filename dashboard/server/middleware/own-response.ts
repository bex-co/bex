// First in the chain, so it sees what every later handler answers.
//
// `Response.redirect()` and a passed-through `fetch` response have immutable
// headers, and h3 ignores a replacement a response hook returns, so the hooks
// that finish the headers (`plugins/`) could not write theirs. Such a response
// is copied here into one they can write.
//
// A redirect to this server's own origin leaves as a path: `req.url` is always
// `http:` behind the ingress, whatever scheme the browser used. TanStack
// Start's redirect for a path with doubled slashes is built from it.
export default async function ownResponse(
  event: { req: { url: string } },
  next: () => unknown,
): Promise<unknown> {
  const answer = await next();
  if (!(answer instanceof Response)) return answer;
  const response = writable(answer);
  const location = response.headers.get("location");
  if (location && URL.canParse(location)) {
    const target = new URL(location);
    if (target.origin === new URL(event.req.url).origin) {
      const path = target.pathname.replace(/^\/+/, "/");
      response.headers.set("location", path + target.search + target.hash);
    }
  }
  return response;
}

function writable(response: Response): Response {
  try {
    // Immutable headers refuse any delete, of an absent name too.
    response.headers.delete("x-bex-writable");
    return response;
  } catch {
    return new Response(response.body, response);
  }
}
