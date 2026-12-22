import { describe, expect, it } from "vitest";

import { CSP_NONCE_HEADER } from "../../../../server/security-headers";
import { startInstance } from "@/start";
import { createCspNonce, documentCspNonce } from "../csp-nonce";

type Server = (opts: {
  pathname: string;
  handlerType: "router" | "serverFn";
  context: Record<string, unknown>;
  next: (opts?: { context?: Record<string, unknown> }) => Promise<unknown>;
}) => Promise<{ response: Response }>;

const NONCE = /^[A-Za-z0-9+/]{22}==$/;

const html = () =>
  new Response("<!DOCTYPE html>", {
    headers: { "content-type": "text/html; charset=utf-8" },
  });

/** Runs the start instance's request middleware in order, as Start does, with
 * `respond` as the render; returns the response and the render's context. */
async function request(
  pathname: string,
  handlerType: "router" | "serverFn" = "router",
  respond: () => Response = html,
) {
  const servers = (await startInstance.getOptions()).requestMiddleware!.map(
    (middleware) =>
      (middleware as unknown as { options: { server: Server } }).options.server,
  );
  let rendered: Record<string, unknown> = {};
  const run = async (
    index: number,
    context: Record<string, unknown>,
  ): Promise<{ response: Response }> => {
    if (index === servers.length) {
      rendered = context;
      return { response: respond() };
    }
    return servers[index]({
      pathname,
      handlerType,
      context,
      next: (opts) => run(index + 1, { ...context, ...opts?.context }),
    });
  };
  const { response } = await run(0, {});
  return { response, nonce: rendered.cspNonce };
}

describe("a document's script nonce", () => {
  it("is 128 random bits, new for every document", () => {
    const nonces = new Set(Array.from({ length: 64 }, createCspNonce));
    expect(nonces.size).toBe(64);
    for (const nonce of nonces) expect(nonce).toMatch(NONCE);
  });

  it("reaches the render and is named on the document's response", async () => {
    const first = await request("/services/srv-1");
    const second = await request("/services/srv-1");
    expect(first.nonce).toMatch(NONCE);
    expect(first.response.headers.get(CSP_NONCE_HEADER)).toBe(first.nonce);
    expect(second.nonce).toMatch(NONCE);
    expect(second.nonce).not.toBe(first.nonce);
  });

  it("is not minted for server functions and server routes", async () => {
    for (const [pathname, handlerType] of [
      ["/_serverFn/abc", "serverFn"],
      ["/healthz", "router"],
      ["/api/sessions", "router"],
    ] as const) {
      const { response, nonce } = await request(pathname, handlerType);
      expect(nonce).toBeUndefined();
      expect(response.headers.has(CSP_NONCE_HEADER)).toBe(false);
    }
  });

  // A redirect renders no script; `Response.redirect`'s headers are immutable.
  it("is left off a response that is not a document", async () => {
    const { response } = await request("/", "router", () =>
      Response.redirect("https://dashboard.bex.co/auth/login", 307),
    );
    expect(response.headers.has(CSP_NONCE_HEADER)).toBe(false);
  });

  it("is undefined outside a request", () => {
    expect(documentCspNonce()).toBeUndefined();
  });
});
