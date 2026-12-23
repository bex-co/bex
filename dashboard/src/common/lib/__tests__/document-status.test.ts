import { describe, expect, it, vi } from "vitest";

const start = vi.hoisted(() => ({ context: undefined as unknown }));
vi.mock("@tanstack/react-start", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-start")>()),
  getGlobalStartContext: () => start.context,
}));

import { startInstance } from "@/start";
import { setDocumentStatus } from "../document-status";

type Next = (opts?: { context?: object }) => Promise<{ response: Response }>;
type Server = (opts: {
  pathname: string;
  handlerType: string;
  next: Next;
}) => Promise<{ response: Response }>;

/** Runs a document through the start middleware, with `render` as the page. */
async function document(render: () => void): Promise<Response> {
  const servers = (await startInstance.getOptions()).requestMiddleware!.map(
    (m) => (m as unknown as { options: { server: Server } }).options.server,
  );
  const run = (index: number, context: object): ReturnType<Next> => {
    if (index < servers.length) {
      return servers[index]({
        pathname: "/",
        handlerType: "router",
        next: (opts) => run(index + 1, { ...context, ...opts?.context }),
      });
    }
    start.context = context;
    render();
    start.context = undefined;
    return Promise.resolve({
      response: new Response("<!DOCTYPE html>", {
        status: 500,
        headers: { "content-type": "text/html", "x-kept": "yes" },
      }),
    });
  };
  return (await run(0, {})).response;
}

describe("the document's status", () => {
  it("is the one the render chose, with the page and its headers kept", async () => {
    const response = await document(() => setDocumentStatus(503));
    expect(response.status).toBe(503);
    expect(response.headers.get("x-kept")).toBe("yes");
    expect(await response.text()).toBe("<!DOCTYPE html>");
  });

  it("is the router's when the render chose none", async () => {
    expect((await document(() => {})).status).toBe(500);
  });

  it("is left alone outside a document request", () => {
    expect(() => setDocumentStatus(503)).not.toThrow();
  });
});
