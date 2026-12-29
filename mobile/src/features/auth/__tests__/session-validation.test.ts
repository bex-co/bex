import fs from "fs";
import {
  authResponseFailure,
  isExactAuthRedirect,
  parsePendingOAuthAuthorization,
  parseStoredSession,
  USER_DENIED_DESCRIPTION,
  validateIdTokenCorrelation,
  validatePendingOAuthCallback,
} from "../session-validation";

function encoded(value: unknown): string {
  return Buffer.from(JSON.stringify(value)).toString("base64url");
}

function idToken(claims: Record<string, unknown>): string {
  return `${encoded({ alg: "RS256" })}.${encoded(claims)}.signature`;
}

describe("native auth response validation", () => {
  const expected = {
    issuer: "https://oauth.bex.co",
    clientId: "bex-mobile",
    nonce: "nonce-a",
    now: 100,
  };
  const pending = {
    version: 1 as const,
    issuer: expected.issuer,
    clientId: expected.clientId,
    redirectUri: "co.bex.mobile:/oauth2redirect",
    state: "state-1234567890",
    codeVerifier: "v".repeat(43),
    nonce: "nonce-1234567890",
    createdAt: 100,
  };

  it("binds issuer, audience, nonce, expiration, and answers the subject", () => {
    const valid = {
      iss: expected.issuer,
      aud: expected.clientId,
      nonce: expected.nonce,
      exp: 101,
      sub: "identity-a",
    };
    expect(validateIdTokenCorrelation(idToken(valid), expected)).toBe(
      "identity-a",
    );
    for (const changes of [
      { iss: "https://attacker.test" },
      { aud: [expected.clientId, "other-client"], azp: "other-client" },
      { nonce: "replayed" },
      { exp: 99 },
      { sub: undefined },
      { sub: "" },
      { sub: 7 },
    ]) {
      expect(() =>
        validateIdTokenCorrelation(idToken({ ...valid, ...changes }), expected),
      ).toThrow();
    }
  });

  it("classifies state mismatch as replay instead of a retryable error", () => {
    expect(authResponseFailure("error", { code: "state_mismatch" })).toBe(
      "replay",
    );
    expect(authResponseFailure("cancel")).toBe("cancelled");
    expect(authResponseFailure("success")).toBe(null);
  });

  // The two refusals differ only in their text, so it is read from the page
  // that sends it. An app that is already installed knows the text of its own
  // release: with a new one, Deny shows it the connection message again.
  it("takes only the person's own Deny for a cancel", () => {
    const consent = fs.readFileSync(
      "../dashboard/src/common/server-fn/hydra-consent.ts",
      "utf8",
    );
    const sent = (name: string) =>
      consent.match(new RegExp(`const ${name} =\\s*"([^"]+)"`))?.[1];
    expect(sent("USER_DENIED_DESCRIPTION")).toBe(USER_DENIED_DESCRIPTION);
    const unverified = sent("UNVERIFIED_EMAIL_DESCRIPTION");
    expect(typeof unverified).toBe("string");

    for (const [error, description, failure] of [
      ["access_denied", USER_DENIED_DESCRIPTION, "cancelled"],
      ["access_denied", unverified, "unavailable"],
      ["access_denied", "Something new", "unavailable"],
      ["access_denied", undefined, "unavailable"],
      ["server_error", USER_DENIED_DESCRIPTION, "unavailable"],
      ["request_unauthorized", undefined, "expired"],
    ] as const) {
      expect(authResponseFailure("error", { code: error, description })).toBe(
        failure,
      );
      // As Hydra writes it: a space is a plus.
      const query = new URLSearchParams({ error, state: pending.state });
      if (description) query.set("error_description", description);
      const callback = `${pending.redirectUri}?${query}`;
      expect(
        validatePendingOAuthCallback(callback, pending, 200, 1_000),
      ).toEqual({ ok: false, failure, consumePending: true });
      // Nobody else can end the sign-in that is waiting.
      expect(
        validatePendingOAuthCallback(
          callback.replace(pending.state, "state-of-another"),
          pending,
          200,
          1_000,
        ),
      ).toEqual({ ok: false, failure: "replay", consumePending: false });
    }
  });

  it("accepts only the byte-exact registered callback base", () => {
    const redirect = "co.bex.mobile:/oauth2redirect";
    expect(
      isExactAuthRedirect(`${redirect}?code=abc&state=state`, redirect),
    ).toBe(true);
    expect(isExactAuthRedirect("bex://oauth2redirect?code=abc", redirect)).toBe(
      false,
    );
    expect(isExactAuthRedirect(`${redirect}/attacker?code=abc`, redirect)).toBe(
      false,
    );
  });

  it("rejects stored sessions from another issuer or client", () => {
    const session = {
      version: 1 as const,
      sessionId: "session-123456789",
      subject: "identity-a",
      issuer: expected.issuer,
      clientId: expected.clientId,
      accessToken: "access",
      refreshToken: "refresh",
      expiresAt: 10_000,
      scope: "openid offline_access",
    };
    expect(parseStoredSession(session, expected)).toEqual(session);
    expect(
      parseStoredSession(
        { ...session, issuer: "https://attacker.test" },
        expected,
      ),
    ).toBe(null);
    expect(
      parseStoredSession({ ...session, clientId: "other" }, expected),
    ).toBe(null);
  });

  it("accepts only bound, well-formed pending PKCE state", () => {
    const binding = {
      issuer: expected.issuer,
      clientId: expected.clientId,
      redirectUri: pending.redirectUri,
    };
    expect(parsePendingOAuthAuthorization(pending, binding)).toEqual(pending);
    expect(
      parsePendingOAuthAuthorization(
        { ...pending, redirectUri: "bex:/oauth2redirect" },
        binding,
      ),
    ).toBe(null);
    expect(
      parsePendingOAuthAuthorization(
        { ...pending, codeVerifier: "too-short" },
        binding,
      ),
    ).toBe(null);
  });

  it("accepts one fresh, exactly bound native authorization callback", () => {
    expect(
      validatePendingOAuthCallback(
        `${pending.redirectUri}?code=one-time&state=${pending.state}`,
        pending,
        200,
        1_000,
      ),
    ).toEqual({ ok: true, code: "one-time" });
    expect(
      validatePendingOAuthCallback(
        `${pending.redirectUri}?code=attacker&state=wrong`,
        pending,
        200,
        1_000,
      ),
    ).toEqual({ ok: false, failure: "replay", consumePending: false });
    expect(
      validatePendingOAuthCallback(
        `${pending.redirectUri}?code=late&state=${pending.state}`,
        pending,
        1_101,
        1_000,
      ),
    ).toEqual({ ok: false, failure: "expired", consumePending: true });
    // Another sign-in's answer is no reason to say that this one took too long.
    expect(
      validatePendingOAuthCallback(
        `${pending.redirectUri}?code=late&state=wrong`,
        pending,
        1_101,
        1_000,
      ),
    ).toEqual({ ok: false, failure: "replay", consumePending: true });
  });
});
