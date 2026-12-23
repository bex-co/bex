import type { Session } from "@ory/client-fetch";
import { beforeEach, describe, expect, it } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import {
  afterPasswordSetup,
  passwordSetupExpired,
  passwordSetupPath,
  passwordSetupRequired,
  rememberOAuthContinue,
  signedInByRecovery,
  takeOAuthContinue,
} from "../password-setup";

const signedInWith = (...methods: [method: string, aal?: string][]) =>
  ({
    authentication_methods: methods.map(([method, aal = "aal1"]) => ({
      method,
      aal,
    })),
  }) as unknown as Session;

beforeEach(() => sessionStorage.clear());

describe("passwordSetupRequired", () => {
  it.each([
    ["the emailed sign-up code alone", signedInWith(["code"]), true],
    [
      "that code and a second factor",
      signedInWith(["code"], ["totp", "aal2"]),
      true,
    ],
    [
      "the code, then the password",
      signedInWith(["code"], ["password"]),
      false,
    ],
    ["a password", signedInWith(["password"]), false],
    ["a provider", signedInWith(["oidc"]), false],
    ["an account recovery", signedInWith(["code_recovery"]), false],
    ["nothing Kratos names", {} as Session, false],
    ["no session", null, false],
  ])("a session signed in with %s: %s", (_what, session, required) => {
    expect(passwordSetupRequired(session)).toBe(required);
  });
});

describe("signedInByRecovery", () => {
  it.each([
    ["an account recovery", signedInWith(["code_recovery"]), true],
    [
      "a recovery and a second factor",
      signedInWith(["code_recovery"], ["totp", "aal2"]),
      true,
    ],
    [
      "a recovery, then a password",
      signedInWith(["code_recovery"], ["password"]),
      false,
    ],
    ["the emailed sign-up code", signedInWith(["code"]), false],
    ["a password", signedInWith(["password"]), false],
    ["no session", null, false],
  ])("a session signed in with %s: %s", (_what, session, recovered) => {
    expect(signedInByRecovery(session)).toBe(recovered);
  });
});

it("a session takes a password for an hour after it was signed in", () => {
  const at = Date.parse("2026-12-23T12:00:00Z");
  expect(passwordSetupExpired(at, at + 59 * 60_000)).toBe(false);
  expect(passwordSetupExpired(at, at + 60 * 60_000)).toBe(true);
  expect(passwordSetupExpired(undefined, at)).toBe(false);
});

it("the step's URL carries only a same-origin destination", () => {
  expect(passwordSetupPath("/services?x=1")).toBe(
    "/setup/password?next=%2Fservices%3Fx%3D1",
  );
  expect(passwordSetupPath("https://evil.example/")).toBe("/setup/password");
  expect(passwordSetupPath("//evil.example")).toBe("/setup/password");
});

describe("where a finished sign-up goes", () => {
  it("to the payment step, which carries the destination on", () => {
    expect(afterPasswordSetup("/services")).toBe(
      "/setup/payment?next=%2Fservices",
    );
    expect(afterPasswordSetup(undefined)).toBe("/setup/payment");
    expect(afterPasswordSetup("https://evil.example/")).toBe("/setup/payment");
  });

  it("back to the sign-in or device page that sent the person here", () => {
    const page = "/auth/login?login_challenge=c";
    expect(afterPasswordSetup(page)).toBe(page);
  });

  it("to an emailed invite before paying", () => {
    sessionStorage.setItem(
      INVITE_TOKEN_STORAGE_KEY,
      "0123456789abcdef0123456789abcdef",
    );
    expect(afterPasswordSetup("/services")).toBe("/");
  });

  it("to the authorization the sign-up began in, once", () => {
    const hydra = "https://oauth.bex.co/oauth2/auth?login_verifier=v";
    rememberOAuthContinue(hydra);
    expect(afterPasswordSetup("/services")).toBe(hydra);
    expect(afterPasswordSetup("/services")).toBe(
      "/setup/payment?next=%2Fservices",
    );
  });

  it("to the sign-in that sent the person here before an older one or an invite", () => {
    const page = "/auth/login?login_challenge=c";
    rememberOAuthContinue("https://oauth.bex.co/old");
    sessionStorage.setItem(
      INVITE_TOKEN_STORAGE_KEY,
      "0123456789abcdef0123456789abcdef",
    );
    expect(afterPasswordSetup(page)).toBe(page);
    expect(takeOAuthContinue()).toBeUndefined();
  });

  it("not to an authorization too old for Hydra, nor to anything but a web page", () => {
    const now = Date.now();
    rememberOAuthContinue("https://oauth.bex.co/x", now - 10 * 60_000);
    expect(takeOAuthContinue(now)).toBeUndefined();
    rememberOAuthContinue("javascript:alert(1)", now);
    expect(takeOAuthContinue(now)).toBeUndefined();
    sessionStorage.setItem("bex.auth.oauth-continue", "not json");
    expect(takeOAuthContinue(now)).toBeUndefined();
  });
});
