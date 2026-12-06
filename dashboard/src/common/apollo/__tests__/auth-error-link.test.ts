import { describe, it, expect, vi } from "vitest";
import { ApolloLink, Observable, gql, type ApolloClient } from "@apollo/client";
import { ServerError } from "@apollo/client/errors";
import {
  createAuthErrorLink,
  isEmailVerificationRequiredError,
  isUnauthenticatedError,
  loginRefusals,
} from "../auth-error-link";

const QUERY = gql`
  query Thing {
    thing {
      id
    }
  }
`;

function serverError(status: number): ServerError {
  return new ServerError(`status ${status}`, {
    response: new Response("nope", { status }),
    bodyText: "nope",
  });
}

/** A terminal link that fails with `error`. */
function terminalError(error: unknown): ApolloLink {
  return new ApolloLink(
    () =>
      new Observable((observer) => {
        observer.error(error);
      }),
  );
}

/** A terminal link that succeeds. */
function terminalOk(): ApolloLink {
  return new ApolloLink(
    () =>
      new Observable((observer) => {
        observer.next({ data: { ok: true } });
        observer.complete();
      }),
  );
}

function run(
  onUnauthorized: () => void,
  terminal: ApolloLink,
): Promise<{ result?: unknown; error?: unknown }> {
  const chain = ApolloLink.from([
    createAuthErrorLink(onUnauthorized),
    terminal,
  ]);
  return new Promise((resolve) => {
    ApolloLink.execute(
      chain,
      { query: QUERY },
      { client: {} as ApolloClient },
    ).subscribe({
      next: (result) => resolve({ result }),
      error: (error) => resolve({ error }),
    });
  });
}

describe("isUnauthenticatedError (w3/m80 t002)", () => {
  it("is true only for a 401 ServerError", () => {
    expect(isUnauthenticatedError(serverError(401))).toBe(true);
    expect(isUnauthenticatedError(serverError(403))).toBe(false);
    expect(isUnauthenticatedError(serverError(500))).toBe(false);
  });

  it("unwraps a 401 nested behind a cause chain", () => {
    const wrapped = Object.assign(new Error("wrapper"), {
      cause: serverError(401),
    });
    expect(isUnauthenticatedError(wrapped)).toBe(true);
  });

  it("is false for a plain error, a GraphQL-shaped error, and non-errors", () => {
    expect(isUnauthenticatedError(new Error("Failed to fetch"))).toBe(false);
    expect(isUnauthenticatedError({ message: "forbidden" })).toBe(false);
    expect(isUnauthenticatedError(undefined)).toBe(false);
    expect(isUnauthenticatedError(null)).toBe(false);
  });
});

describe("createAuthErrorLink (w3/m80 t001)", () => {
  it("signals a 401 and still surfaces the error", async () => {
    const onUnauthorized = vi.fn();
    const { error } = await run(
      onUnauthorized,
      terminalError(serverError(401)),
    );

    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(ServerError.is(error)).toBe(true);
  });

  it("does not signal on a 5xx — that is a blip, not an expiry", async () => {
    const onUnauthorized = vi.fn();
    const { error } = await run(
      onUnauthorized,
      terminalError(serverError(502)),
    );

    expect(onUnauthorized).not.toHaveBeenCalled();
    expect(ServerError.is(error)).toBe(true);
  });

  it("passes a successful result through untouched", async () => {
    const onUnauthorized = vi.fn();
    const { result, error } = await run(onUnauthorized, terminalOk());

    expect(error).toBeUndefined();
    expect(result).toEqual({ data: { ok: true } });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });
});

// ADR075 D8 revision (w2/m168): bex-api's auth middleware refuses an
// unverified human with a REST-shaped 403 body BEFORE GraphQL runs, so on
// /graphql it arrives as a transport ServerError, never a GraphQL error.
const VERIFICATION_BODY = JSON.stringify({
  error: "forbidden",
  message: "verify your email address to continue",
  id: "email-verification-required",
  code: "EMAIL_VERIFICATION_REQUIRED",
  params: {},
});

function serverErrorWithBody(status: number, bodyText: string): ServerError {
  return new ServerError(`status ${status}`, {
    response: new Response(bodyText, { status }),
    bodyText,
  });
}

function runWithVerification(terminal: ApolloLink): Promise<{
  result?: unknown;
  error?: unknown;
  onUnauthorized: ReturnType<typeof vi.fn>;
  onVerify: ReturnType<typeof vi.fn>;
}> {
  const onUnauthorized = vi.fn();
  const onVerify = vi.fn();
  const chain = ApolloLink.from([
    createAuthErrorLink(onUnauthorized, onVerify),
    terminal,
  ]);
  return new Promise((resolve) => {
    ApolloLink.execute(
      chain,
      { query: QUERY },
      { client: {} as ApolloClient },
    ).subscribe({
      next: (result) => resolve({ result, onUnauthorized, onVerify }),
      error: (error) => resolve({ error, onUnauthorized, onVerify }),
    });
  });
}

describe("isEmailVerificationRequiredError (w2/m168)", () => {
  it("is true only for a 403 whose JSON body carries the code", () => {
    expect(
      isEmailVerificationRequiredError(
        serverErrorWithBody(403, VERIFICATION_BODY),
      ),
    ).toBe(true);
    // Same body on another status, or another 403 code, is not the wall.
    expect(
      isEmailVerificationRequiredError(
        serverErrorWithBody(401, VERIFICATION_BODY),
      ),
    ).toBe(false);
    expect(
      isEmailVerificationRequiredError(
        serverErrorWithBody(
          403,
          JSON.stringify({ code: "ACCOUNT_DELETION_PENDING" }),
        ),
      ),
    ).toBe(false);
  });

  it("is false for a non-JSON 403 body and for a message-only match", () => {
    expect(
      isEmailVerificationRequiredError(
        serverErrorWithBody(403, "EMAIL_VERIFICATION_REQUIRED"),
      ),
    ).toBe(false);
    expect(
      isEmailVerificationRequiredError(serverErrorWithBody(403, "null")),
    ).toBe(false);
    expect(
      isEmailVerificationRequiredError(
        new Error("EMAIL_VERIFICATION_REQUIRED"),
      ),
    ).toBe(false);
    expect(isEmailVerificationRequiredError(undefined)).toBe(false);
  });

  it("unwraps a cause chain", () => {
    const wrapped = Object.assign(new Error("wrapper"), {
      cause: serverErrorWithBody(403, VERIFICATION_BODY),
    });
    expect(isEmailVerificationRequiredError(wrapped)).toBe(true);
  });
});

describe("createAuthErrorLink — verification backstop (w2/m168)", () => {
  it("routes a transport 403 EMAIL_VERIFICATION_REQUIRED to the wall and still surfaces it", async () => {
    const { error, onUnauthorized, onVerify } = await runWithVerification(
      terminalError(serverErrorWithBody(403, VERIFICATION_BODY)),
    );
    expect(onVerify).toHaveBeenCalledTimes(1);
    expect(onUnauthorized).not.toHaveBeenCalled();
    expect(ServerError.is(error)).toBe(true);
  });

  it("routes a GraphQL extensions.code refusal to the wall and passes the result on", async () => {
    const refused = {
      data: null,
      errors: [
        {
          message: "verify your email address to continue",
          extensions: { code: "EMAIL_VERIFICATION_REQUIRED" },
        },
      ],
    };
    const { result, onVerify } = await runWithVerification(
      new ApolloLink(
        () =>
          new Observable((observer) => {
            observer.next(refused);
            observer.complete();
          }),
      ),
    );
    expect(onVerify).toHaveBeenCalledTimes(1);
    expect(result).toEqual(refused);
  });

  it("does not route an ordinary 403 or a 401 to the wall", async () => {
    const forbidden = await runWithVerification(
      terminalError(
        serverErrorWithBody(403, JSON.stringify({ code: "FORBIDDEN" })),
      ),
    );
    expect(forbidden.onVerify).not.toHaveBeenCalled();

    const expired = await runWithVerification(
      terminalError(serverErrorWithBody(401, "nope")),
    );
    expect(expired.onVerify).not.toHaveBeenCalled();
    expect(expired.onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it("does not signal on a successful result", async () => {
    const { onVerify } = await runWithVerification(terminalOk());
    expect(onVerify).not.toHaveBeenCalled();
  });
});

// w22/m402 and w7/m465: bex-api refuses a member who does not meet a
// workspace's login requirement (no second factor, or a sign-in that was not
// Google) from inside a resolver, so on /graphql it is a GraphQL error whose
// extensions carry {code, workspaceId}: never a transport status.
describe("createAuthErrorLink — workspace login requirements (w22/m402, w7/m465)", () => {
  function refused(
    errors: Array<{ message: string; extensions?: Record<string, unknown> }>,
  ): ApolloLink {
    return new ApolloLink(
      () =>
        new Observable((observer) => {
          observer.next({ data: null, errors });
          observer.complete();
        }),
    );
  }

  async function runLogin(terminal: ApolloLink) {
    const onUnauthorized = vi.fn();
    const onVerify = vi.fn();
    const onLogin = vi.fn();
    const chain = ApolloLink.from([
      createAuthErrorLink(onUnauthorized, onVerify, onLogin),
      terminal,
    ]);
    const outcome = await new Promise<{ result?: unknown; error?: unknown }>(
      (resolve) => {
        ApolloLink.execute(
          chain,
          { query: QUERY },
          { client: {} as ApolloClient },
        ).subscribe({
          next: (result) => resolve({ result }),
          error: (error) => resolve({ error }),
        });
      },
    );
    return { ...outcome, onUnauthorized, onVerify, onLogin };
  }

  it.each([
    ["WORKSPACE_2FA_REQUIRED", "twoFactor"],
    ["WORKSPACE_GOOGLE_LOGIN_REQUIRED", "googleLogin"],
  ])(
    "reports %s with its workspace and requirement, and passes the result on untouched",
    async (code, requirement) => {
      const errors = [
        {
          message: "this workspace refuses you",
          extensions: { code, workspaceId: "tea-acme" },
        },
      ];
      const { result, onLogin, onUnauthorized, onVerify } = await runLogin(
        refused(errors),
      );

      expect(onLogin).toHaveBeenCalledTimes(1);
      expect(onLogin).toHaveBeenCalledWith({
        workspaceId: "tea-acme",
        organization: null,
        requirement,
      });
      expect(result).toEqual({ data: null, errors });
      expect(onUnauthorized).not.toHaveBeenCalled();
      expect(onVerify).not.toHaveBeenCalled();
    },
  );

  // w1/m792: an org's allowed login methods that include email and password
  // refuse with their own code, naming the org and its methods.
  it("reports WORKSPACE_LOGIN_METHOD_REQUIRED as a sign-in refusal with the org's methods", async () => {
    const errors = [
      {
        message:
          "the organization Acme requires signing in with email and password",
        extensions: {
          code: "WORKSPACE_LOGIN_METHOD_REQUIRED",
          workspaceId: "tea-acme",
          organizationId: "org-1",
          organizationName: "Acme",
          allowedLoginMethods: ["google", "pwd", 7],
        },
      },
    ];
    const { onLogin } = await runLogin(refused(errors));
    expect(onLogin).toHaveBeenCalledWith({
      workspaceId: "tea-acme",
      organization: { id: "org-1", name: "Acme" },
      requirement: "googleLogin",
      loginMethods: ["google", "pwd"],
    });
  });

  it("reports each refused workspace of one result, with its own requirement", async () => {
    const { onLogin } = await runLogin(
      refused([
        {
          message: "a",
          extensions: { code: "WORKSPACE_2FA_REQUIRED", workspaceId: "tea-a" },
        },
        {
          message: "b",
          extensions: {
            code: "WORKSPACE_GOOGLE_LOGIN_REQUIRED",
            workspaceId: "tea-b",
          },
        },
      ]),
    );
    expect(onLogin.mock.calls).toEqual([
      [{ workspaceId: "tea-a", organization: null, requirement: "twoFactor" }],
      [
        {
          workspaceId: "tea-b",
          organization: null,
          requirement: "googleLogin",
        },
      ],
    ]);
  });

  it("ignores every other refusal, including other 403s", async () => {
    // Another GraphQL code, even one that names a workspace, and the Google
    // setting's own coded mutation refusals, which are not a block.
    for (const code of [
      "FORBIDDEN",
      "WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN",
      "WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE",
      "toString",
    ]) {
      const other = await runLogin(
        refused([
          { message: "forbidden", extensions: { code, workspaceId: "tea-a" } },
        ]),
      );
      expect(other.onLogin).not.toHaveBeenCalled();
    }

    // A transport 403, even one whose body carries a code.
    for (const code of [
      "WORKSPACE_2FA_REQUIRED",
      "WORKSPACE_GOOGLE_LOGIN_REQUIRED",
    ]) {
      const transport = await runLogin(
        terminalError(serverErrorWithBody(403, JSON.stringify({ code }))),
      );
      expect(transport.onLogin).not.toHaveBeenCalled();
      expect(transport.onUnauthorized).not.toHaveBeenCalled();
    }

    // The unverified-email wall keeps its own handler.
    const verification = await runLogin(
      refused([
        {
          message: "verify",
          extensions: { code: "EMAIL_VERIFICATION_REQUIRED" },
        },
      ]),
    );
    expect(verification.onVerify).toHaveBeenCalledTimes(1);
    expect(verification.onLogin).not.toHaveBeenCalled();

    // A message that merely mentions it, and no errors at all.
    const wording = await runLogin(
      refused([
        { message: "WORKSPACE_2FA_REQUIRED" },
        { message: "WORKSPACE_GOOGLE_LOGIN_REQUIRED" },
      ]),
    );
    expect(wording.onLogin).not.toHaveBeenCalled();
    expect((await runLogin(terminalOk())).onLogin).not.toHaveBeenCalled();
  });

  it("does not wall a workspace or org it cannot name", () => {
    for (const code of [
      "WORKSPACE_2FA_REQUIRED",
      "WORKSPACE_GOOGLE_LOGIN_REQUIRED",
    ]) {
      for (const unusable of [undefined, "", 7, null, { id: "tea-a" }]) {
        expect(
          loginRefusals({
            errors: [
              {
                extensions: {
                  code,
                  workspaceId: unusable,
                  organizationId: unusable,
                  organizationName: "Acme",
                },
              },
            ],
          }),
        ).toEqual([]);
      }
    }
  });

  // w7/m466: when an org's own setting refuses, the same codes name the org;
  // on the org's own objects (its members, invites, settings) there is no
  // workspace at all, and the refusal is still reported, scoped to the org.
  it("reports an org's refusal with the org, with or without a workspace", async () => {
    const { onLogin } = await runLogin(
      refused([
        {
          message: "in an org workspace",
          extensions: {
            code: "WORKSPACE_GOOGLE_LOGIN_REQUIRED",
            workspaceId: "tea-a",
            organizationId: "org-1",
            organizationName: "Acme",
          },
        },
        {
          message: "on the org's own members list",
          extensions: {
            code: "WORKSPACE_2FA_REQUIRED",
            organizationId: "org-1",
            organizationName: "Acme",
          },
        },
      ]),
    );
    const acme = { id: "org-1", name: "Acme" };
    expect(onLogin.mock.calls).toEqual([
      [
        {
          workspaceId: "tea-a",
          organization: acme,
          requirement: "googleLogin",
        },
      ],
      [{ workspaceId: null, organization: acme, requirement: "twoFactor" }],
    ]);
  });

  it("names an org by its id when the refusal carries no usable name", () => {
    for (const organizationName of [undefined, "", 7]) {
      expect(
        loginRefusals({
          errors: [
            {
              extensions: {
                code: "WORKSPACE_2FA_REQUIRED",
                organizationId: "org-1",
                organizationName,
              },
            },
          ],
        }),
      ).toEqual([
        {
          workspaceId: null,
          organization: { id: "org-1", name: "org-1" },
          requirement: "twoFactor",
        },
      ]);
    }
  });
});
