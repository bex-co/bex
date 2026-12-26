// @vitest-environment node
// Node, as in production: its own fetch, against a server on a real socket.
import { createServer, type RequestListener } from "node:http";
import type { AddressInfo } from "node:net";
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";
import {
  hydraAdmin,
  listConsentSessions,
  lookupFailure,
} from "@/common/server-fn/hydra-admin";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
});

/** Hydra's admin API as `answer` gives it. */
async function hydraServer(answer: RequestListener) {
  const server = createServer(answer);
  await new Promise<void>((listening) =>
    server.listen(0, "127.0.0.1", listening),
  );
  onTestFinished(() => {
    server.closeAllConnections();
    server.close();
  });
  const { port } = server.address() as AddressInfo;
  vi.stubEnv("HYDRA_ADMIN_URL", `http://127.0.0.1:${port}/`);
}

describe("a Hydra that does not answer in time", () => {
  it.each<[string, RequestListener]>([
    ["takes the connection and says nothing", () => {}],
    [
      "stops in the middle of its answer",
      (_, res) => {
        res.writeHead(200, { "content-type": "application/json" });
        res.write('{"challenge":');
      },
    ],
  ])("is out of reach when it %s", async (_, answer) => {
    await hydraServer(answer);
    // The deadline, without its 5 seconds.
    const timeout = AbortSignal.timeout.bind(AbortSignal);
    const deadline = vi
      .spyOn(AbortSignal, "timeout")
      .mockImplementation(() => timeout(50));
    const failure = await hydraAdmin()!
      .getOAuth2ConsentRequest({ consentChallenge: "c" })
      .then(() => "answered", lookupFailure);
    expect(failure).toBe("provider_unavailable");
    // A person waits for it at a blank tab.
    expect(deadline.mock.calls[0][0]).toBeLessThanOrEqual(10_000);
  });

  it("has its time for each call, so a list of many pages is not cut short", async () => {
    let page = 0;
    await hydraServer((_, res) => {
      page += 1;
      res.writeHead(200, {
        "content-type": "application/json",
        ...(page < 3 && { link: `</next?page_token=${page}>; rel="next"` }),
      });
      res.end(JSON.stringify([{ grant_scope: [String(page)] }]));
    });
    const deadline = vi.spyOn(AbortSignal, "timeout");
    const sessions = await listConsentSessions(hydraAdmin()!, "someone");
    expect(sessions.map((s) => s.grant_scope)).toEqual([["1"], ["2"], ["3"]]);
    expect(deadline).toHaveBeenCalledTimes(3);
  });
});
