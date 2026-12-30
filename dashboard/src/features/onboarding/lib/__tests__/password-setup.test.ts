import type { Session } from "@ory/client-fetch";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import {
  afterPasswordSetup,
  forgetOAuthContinue,
  keepOAuthContinue,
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

const HYDRA = "https://oauth.bex.co/oauth2/auth?login_verifier=v";
const signUp = "ses-1";
const another = "ses-2";

beforeEach(() => {
  sessionStorage.clear();
  window.history.replaceState(null, "", "/setup/password");
});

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
  const after = (next?: string) => afterPasswordSetup(next, signUp);

  it("to the payment step, which carries the destination on", () => {
    expect(after("/services")).toBe("/setup/payment?next=%2Fservices");
    expect(after()).toBe("/setup/payment");
    expect(after("https://evil.example/")).toBe("/setup/payment");
  });

  it("back to the sign-in or device page that sent the person here", () => {
    const page = "/auth/login?login_challenge=c";
    expect(after(page)).toBe(page);
  });

  it("to an emailed invite before paying", () => {
    sessionStorage.setItem(
      INVITE_TOKEN_STORAGE_KEY,
      "0123456789abcdef0123456789abcdef",
    );
    expect(after("/services")).toBe("/");
  });

  it("to the authorization the sign-up began in, once", () => {
    rememberOAuthContinue(HYDRA, signUp);
    expect(after("/services")).toBe(HYDRA);
    expect(after("/services")).toBe("/setup/payment?next=%2Fservices");
  });

  it("to the sign-in that sent the person here before an older one or an invite", () => {
    const page = "/auth/login?login_challenge=c";
    rememberOAuthContinue(HYDRA, signUp);
    sessionStorage.setItem(
      INVITE_TOKEN_STORAGE_KEY,
      "0123456789abcdef0123456789abcdef",
    );
    expect(after(page)).toBe(page);
    expect(takeOAuthContinue(signUp)).toBeUndefined();
  });
});

describe("the authorization a sign-up began in", () => {
  /** The password page has loaded, and the browser is ended and comes back. */
  function endBrowser(session = signUp) {
    keepOAuthContinue(session);
    sessionStorage.clear();
  }

  afterEach(() => vi.useRealTimers());

  it("is not followed when it is no web page", () => {
    rememberOAuthContinue("javascript:alert(1)", signUp);
    expect(takeOAuthContinue(signUp)).toBeUndefined();
    sessionStorage.setItem("bex.auth.oauth-continue", "not json");
    expect(takeOAuthContinue(signUp)).toBeUndefined();
  });

  // w42-routine/109: Hydra ends it after half an hour and tells the app so.
  it.each<[string, () => void]>([
    ["the tab", () => {}],
    ["a browser that was ended", endBrowser],
  ])("is followed from %s for as long as a password is taken", (_, before) => {
    vi.useFakeTimers({ toFake: ["Date"] });
    const signedInAt = Date.now();
    rememberOAuthContinue(HYDRA, signUp);
    before();
    vi.setSystemTime(signedInAt + 59 * 60_000);
    expect(passwordSetupExpired(signedInAt, Date.now())).toBe(false);
    keepOAuthContinue(signUp);
    expect(takeOAuthContinue(signUp)).toBe(HYDRA);
  });

  // w42-routine/106
  it("outlasts a browser that comes back without the tab's storage, each time", () => {
    window.history.replaceState({ key: "router's" }, "");
    rememberOAuthContinue(HYDRA, signUp);
    endBrowser();
    endBrowser();
    expect(window.history.state).toMatchObject({ key: "router's" });
    // The tab has it too, for a password page opened from another address.
    keepOAuthContinue(signUp);
    window.history.pushState(null, "", "/setup/password?next=%2Fservices");
    expect(takeOAuthContinue(signUp)).toBe(HYDRA);
  });

  it.each<[string, () => void]>([
    ["is used", () => takeOAuthContinue(signUp)],
    ["the account signs out", forgetOAuthContinue],
    ["another account is signed in", () => keepOAuthContinue(another)],
  ])("leaves the tab and the page's entry when %s", (_when, happens) => {
    rememberOAuthContinue(HYDRA, signUp);
    keepOAuthContinue(signUp);
    happens();
    expect(sessionStorage).toHaveLength(0);
    expect(JSON.stringify(window.history.state)).not.toContain(
      "login_verifier",
    );
    expect(takeOAuthContinue(signUp)).toBeUndefined();
  });

  it.each([
    ["another account", another],
    ["nobody", undefined],
  ])("never goes to %s", (_who, session) => {
    rememberOAuthContinue(HYDRA, signUp);
    expect(takeOAuthContinue(session)).toBeUndefined();
    rememberOAuthContinue(HYDRA, signUp);
    endBrowser();
    expect(takeOAuthContinue(session)).toBeUndefined();
  });

  it("is nothing for a sign-up that no app began", () => {
    keepOAuthContinue(signUp);
    expect(window.history.state).toBeNull();
    expect(takeOAuthContinue(signUp)).toBeUndefined();
  });
});
