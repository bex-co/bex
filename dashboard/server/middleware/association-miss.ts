import { isAssociationPath } from "../association-paths";

// Nitro's static handler runs first and serves the association documents to GET
// and HEAD, so a request for one that reaches this middleware is another method
// or a build without the file. It is answered here: the SSR renderer would
// answer the visitor's own page under the documents' public cache header.
export default function associationMiss(event: {
  url: URL;
  req: { method: string };
}): Response | undefined {
  if (!isAssociationPath(event.url.pathname)) return undefined;
  const headers = {
    "Content-Type": "text/plain; charset=utf-8",
    "Cache-Control": "no-store",
  };
  if (event.req.method === "GET" || event.req.method === "HEAD") {
    return new Response("Not found", { status: 404, headers });
  }
  return new Response("Method not allowed", {
    status: 405,
    headers: { ...headers, Allow: "GET, HEAD" },
  });
}
