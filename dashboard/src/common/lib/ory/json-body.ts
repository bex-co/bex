/** `response` with another JSON body. */
export function rebuildJson(response: Response, body: unknown): Response {
  // The new body is already decoded — don't re-advertise the wire encoding or
  // the old length.
  const headers = new Headers(response.headers);
  headers.delete("content-encoding");
  headers.delete("content-length");
  return new Response(JSON.stringify(body), {
    status: response.status,
    statusText: response.statusText,
    headers,
  });
}

/** The JSON body of `response`, which stays readable; undefined when it has
 *  none that parses. */
export async function readJson(response: Response): Promise<unknown> {
  if (!(response.headers.get("content-type") ?? "").includes("json")) {
    return undefined;
  }
  try {
    return await response.clone().json();
  } catch {
    return undefined;
  }
}

/** A request's JSON body, as the SDK sends it; undefined for any other. */
export function parseBody(body: BodyInit | null | undefined): unknown {
  if (typeof body !== "string") return undefined;
  try {
    return JSON.parse(body);
  } catch {
    return undefined;
  }
}
