import { CombinedGraphQLErrors, ServerError } from "@apollo/client/errors";
import { LostConnectionError } from "../../request";
import { RequestTimeoutError } from "../../time-limit";
import { isRetryableNetworkError, isUnauthorized } from "../error-policy";

function serverError(status: number): ServerError {
  return new ServerError(`HTTP ${status}`, {
    response: new Response(null, { status }),
    bodyText: "",
  });
}

describe("Apollo error policy", () => {
  it("refreshes only authentication failures", () => {
    expect(isUnauthorized(serverError(401))).toBe(true);
    expect(
      isUnauthorized(
        new CombinedGraphQLErrors({
          errors: [{ message: "no", extensions: { code: "UNAUTHENTICATED" } }],
        }),
      ),
    ).toBe(true);
    // w2/m879: the HTTP status under `code`, the code under `errorCode`.
    expect(
      isUnauthorized(
        new CombinedGraphQLErrors({
          errors: [
            {
              message: "no",
              extensions: { code: 401, errorCode: "UNAUTHENTICATED" },
            },
          ],
        }),
      ),
    ).toBe(true);
    expect(isUnauthorized(serverError(403))).toBe(false);
    expect(
      isUnauthorized(
        new CombinedGraphQLErrors({
          errors: [
            {
              message: "no",
              extensions: { code: 403, errorCode: "FORBIDDEN" },
            },
          ],
        }),
      ),
    ).toBe(false);
  });

  it("retries only bounded transient HTTP/network classes", () => {
    for (const status of [429, 502, 503, 504]) {
      expect(isRetryableNetworkError(serverError(status))).toBe(true);
    }
    for (const status of [400, 401, 403, 500]) {
      expect(isRetryableNetworkError(serverError(status))).toBe(false);
    }
    for (const lost of [new LostConnectionError(), new RequestTimeoutError()])
      expect(isRetryableNetworkError(lost)).toBe(true);
    for (const own of [
      new TypeError("undefined is not a function"),
      Object.assign(new Error("request canceled"), { name: "AbortError" }),
    ])
      expect(isRetryableNetworkError(own)).toBe(false);
  });
});
