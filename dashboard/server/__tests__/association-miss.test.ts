import { describe, expect, it } from "vitest";

import associationMiss from "../middleware/association-miss";
import mobileAssociationContentType from "../plugins/mobile-association-content-type";

const LINKS = "/.well-known/assetlinks.json";
const APPLE = "/.well-known/apple-app-site-association";

const answer = (method: string, path: string) =>
  associationMiss({
    url: new URL(`https://dashboard.bex.co${path}`),
    req: { method },
  });

// The type the plugin's response hook leaves on an answer for LINKS.
function typeAfterHook(res: Response): string | null {
  let hook: ((res: Response, event: { req: Request }) => void) | undefined;
  mobileAssociationContentType({
    hooks: { hook: (_: string, fn: typeof hook) => (hook = fn) },
  } as never);
  hook!(res, { req: new Request(`https://dashboard.bex.co${LINKS}`) });
  return res.headers.get("content-type");
}

describe("an association document the static handler did not serve", () => {
  it.each([
    ["POST", LINKS],
    ["OPTIONS", APPLE],
    ["DELETE", `${LINKS}/`],
  ])("refuses %s %s", (method, path) => {
    const res = answer(method, path)!;
    expect(res.status).toBe(405);
    expect(res.headers.get("allow")).toBe("GET, HEAD");
    expect(res.headers.get("cache-control")).toBe("no-store");
    expect(typeAfterHook(res)).toBe("text/plain; charset=utf-8");
  });

  it.each(["GET", "HEAD"])("answers %s with an unstored 404", (method) => {
    const res = answer(method, APPLE)!;
    expect(res.status).toBe(404);
    expect(res.headers.get("cache-control")).toBe("no-store");
  });

  it.each(["/", "/.well-known/other", `${LINKS}/more`])(
    "leaves %s to the renderer",
    (path) => {
      expect(answer("POST", path)).toBeUndefined();
    },
  );

  it("keeps a served document JSON", () => {
    expect(typeAfterHook(new Response("{}"))).toMatch(/^application\/json/);
  });
});
