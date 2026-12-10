import { describe, expect, it } from "vitest";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { transportError } from "@/test/log-read-failures";
import { logReadFailure, type LogReadFailure } from "../log-read-failure";

// w4/821: a failed log read takes Render's explorer's kind (its Logs-*.js
// error state over errors-*.js's classifier), decided by bex-api's code or the
// transport's status, never by the wording.
describe("logReadFailure", () => {
  it.each<[string, Error, LogReadFailure]>([
    ["QUERY_TIMEOUT", codedGraphQLError("QUERY_TIMEOUT"), "timeout"],
    ["logs_unavailable", codedGraphQLError("logs_unavailable"), "unavailable"],
    [
      "LOG_STORE_UNAVAILABLE",
      codedGraphQLError("LOG_STORE_UNAVAILABLE"),
      "unavailable",
    ],
    ["a 502", transportError(502), "unavailable"],
    ["a 503", transportError(503), "unavailable"],
    ["a 504", transportError(504), "unavailable"],
    ["NOT_FOUND", codedGraphQLError("NOT_FOUND"), "not-found"],
    [
      "a feature's own not-found",
      codedGraphQLError("APP_NOT_FOUND"),
      "not-found",
    ],
    ["FORBIDDEN", codedGraphQLError("FORBIDDEN"), "forbidden"],
    ["rate_limited", codedGraphQLError("rate_limited"), "rate-limited"],
    ["RATE_LIMITED", codedGraphQLError("RATE_LIMITED"), "rate-limited"],
    ["AUTH_OVERLOADED", codedGraphQLError("AUTH_OVERLOADED"), "rate-limited"],
    ["a 429", transportError(429), "rate-limited"],
  ])("reads %s as its kind", (_, error, kind) => {
    expect(logReadFailure(error)).toBe(kind);
  });

  it.each<[string, unknown]>([
    ["no error", undefined],
    ["a transport failure", new TypeError("Failed to fetch")],
    ["a 500", transportError(500)],
    ["the redacted internal error", codedGraphQLError("INTERNAL")],
    ["a bad request", codedGraphQLError("INVALID_ARGUMENT")],
    ["a plan refusal", codedGraphQLError("PLAN_FEATURE_REQUIRED")],
    ["Render's too_many_resources", codedGraphQLError("too_many_resources")],
    // The wording Render's classifier also matches decides nothing on bex,
    // whose refusals carry their code (w5/m128).
    ["uncoded not-found wording", uncodedGraphQLError("service not found")],
    ["uncoded rate-limit wording", uncodedGraphQLError("rate limit exceeded")],
    ["uncoded timeout wording", uncodedGraphQLError("log query timeout")],
  ])("names no kind for %s", (_, error) => {
    expect(logReadFailure(error)).toBeNull();
  });

  it("puts a timeout before any other code the response carries", () => {
    const error = new CombinedGraphQLErrors({
      errors: [
        { message: "denied", extensions: { errorCode: "FORBIDDEN" } },
        { message: "slow", extensions: { errorCode: "QUERY_TIMEOUT" } },
      ],
    });
    expect(logReadFailure(error)).toBe("timeout");
  });
});
