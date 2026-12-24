import { describe, expect, it } from "vitest";
import { localRedirect } from "@/common/server-fn/local-redirect";
import { localLocation } from "@/test/local-redirect";

describe("localRedirect", () => {
  it.each(["/", "/auth/login?next=%2Fauth%2Fdevice&aal=aal2"])(
    "sends the browser to %s, unstored",
    (path) => {
      const response = localRedirect(path, 303);
      expect(response.status).toBe(303);
      expect(response.headers.get("location")).toBe(path);
      localLocation(response);
    },
  );

  it.each([
    "",
    "auth/login",
    "//other.example",
    "/\\other.example",
    "/\t/other.example",
    "https://dashboard.bex.co/",
  ])("refuses %j, which is not a path on this origin", (path) => {
    expect(() => localRedirect(path, 302)).toThrow(TypeError);
  });
});
