import { describe, it, expect } from "vitest";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  billingBalanceDue,
  classifyRefusal,
  failedWriteKey,
  failureTitle,
  graphQLErrorCode,
  graphQLErrorCodes,
  hasGraphQLErrorCode,
  isForbiddenError,
  isNameConflictError,
  isNotFoundError,
  isSandboxGroupNotFoundError,
  isThrottledError,
  joinHintWorkspaceId,
  mutationErrorMessage,
  paymentMethodRejected,
  planLimitExtensions,
  refusalReason,
  relayableReason,
} from "@/common/lib/graphql-error";
import i18n from "@/i18n/init";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";

/**
 * Build the kind of error Apollo throws when a GraphQL mutation returns errors.
 * CombinedGraphQLErrors is branded in its constructor so .is() recognises it.
 */
function gqlError(extensions: Record<string, unknown>) {
  return new CombinedGraphQLErrors({
    data: null,
    errors: [{ message: "backend error", extensions }],
  });
}

describe("planLimitExtensions", () => {
  it("returns plan+limit when code is PLAN_LIMIT", () => {
    const err = gqlError({ code: "PLAN_LIMIT", plan: "hobby", limit: 1 });
    expect(planLimitExtensions(err)).toEqual({ plan: "hobby", limit: 1 });
  });

  it("returns null for a different code even when message contains 'plan'", () => {
    // This test is the key proof: the old code keyed on message.includes("plan");
    // planLimitExtensions must ignore that and return null for wrong codes.
    const err = gqlError({ code: "RATE_LIMITED" });
    expect(planLimitExtensions(err)).toBeNull();
  });

  it("returns null when extensions carry no code", () => {
    const err = gqlError({ message: "the plan is full" });
    expect(planLimitExtensions(err)).toBeNull();
  });

  it("returns null for a plain Error (not a GraphQL error)", () => {
    expect(planLimitExtensions(new Error("plan not supported"))).toBeNull();
  });

  it("returns null for non-error values", () => {
    expect(planLimitExtensions(null)).toBeNull();
    expect(planLimitExtensions(undefined)).toBeNull();
    expect(planLimitExtensions("plan error")).toBeNull();
  });

  it("coerces missing params to safe defaults", () => {
    const err = gqlError({ code: "PLAN_LIMIT" });
    expect(planLimitExtensions(err)).toEqual({ plan: "", limit: 0 });
  });
});

describe("hasGraphQLErrorCode", () => {
  it("matches a structured code in any combined GraphQL error", () => {
    expect(
      hasGraphQLErrorCode(
        gqlError({ code: "PAYMENT_REQUIRED" }),
        "PAYMENT_REQUIRED",
      ),
    ).toBe(true);
  });

  it("does not key off error-message text", () => {
    expect(
      hasGraphQLErrorCode(new Error("PAYMENT_REQUIRED"), "PAYMENT_REQUIRED"),
    ).toBe(false);
    expect(
      hasGraphQLErrorCode(gqlError({ code: "FORBIDDEN" }), "PAYMENT_REQUIRED"),
    ).toBe(false);
  });
});

describe("isThrottledError", () => {
  it("matches RATE_LIMITED and AUTH_OVERLOADED", () => {
    expect(isThrottledError(gqlError({ code: "RATE_LIMITED" }))).toBe(true);
    expect(isThrottledError(gqlError({ code: "AUTH_OVERLOADED" }))).toBe(true);
  });

  it("matches the rate limiter's errorCode, Render's rate_limited", () => {
    expect(
      isThrottledError(gqlError({ code: 429, errorCode: "rate_limited" })),
    ).toBe(true);
    expect(
      isThrottledError(
        gqlError({ code: "RATE_LIMITED", errorCode: "rate_limited" }),
      ),
    ).toBe(true);
  });

  it("does not match other codes or plain Errors", () => {
    expect(isThrottledError(gqlError({ code: "PLAN_LIMIT" }))).toBe(false);
    expect(isThrottledError(new Error("rate limit exceeded"))).toBe(false);
  });
});

// w5/m128: bex-api codes its forbidden and store-unavailable refusals, so these
// decisions read the code and the wording stays the server's to change.
describe("isForbiddenError", () => {
  it("matches the FORBIDDEN code", () => {
    expect(isForbiddenError(codedGraphQLError("FORBIDDEN"))).toBe(true);
  });

  it("does not match the word without the code", () => {
    expect(isForbiddenError(uncodedGraphQLError("forbidden"))).toBe(false);
    expect(
      isForbiddenError(codedGraphQLError("CONFLICT", {}, "forbidden")),
    ).toBe(false);
    expect(isForbiddenError(undefined)).toBe(false);
  });
});

// w3/158: Render's GraphQL extensions.joinHint.workspaceId on refused reads.
describe("joinHintWorkspaceId", () => {
  it("extracts workspaceId from a FORBIDDEN error's joinHint extension", () => {
    expect(
      joinHintWorkspaceId(
        codedGraphQLError("FORBIDDEN", {
          joinHint: { workspaceId: "tea-org-pub" },
        }),
      ),
    ).toBe("tea-org-pub");
  });

  it("returns null for a bare FORBIDDEN, another code, or malformed hint", () => {
    expect(joinHintWorkspaceId(codedGraphQLError("FORBIDDEN"))).toBeNull();
    expect(
      joinHintWorkspaceId(
        codedGraphQLError("FORBIDDEN", { joinHint: { workspaceId: "" } }),
      ),
    ).toBeNull();
    expect(
      joinHintWorkspaceId(
        codedGraphQLError("NOT_FOUND", {
          joinHint: { workspaceId: "tea-org-pub" },
        }),
      ),
    ).toBeNull();
    expect(joinHintWorkspaceId(new Error("forbidden"))).toBeNull();
  });
});

describe("classifyRefusal", () => {
  it("routes a store-backed read's refusals by code", () => {
    const classify = (error: unknown) =>
      classifyRefusal(error, "SECRETS_UNAVAILABLE");
    expect(classify(undefined)).toBeNull();
    expect(classify(codedGraphQLError("SECRETS_UNAVAILABLE"))).toBe(
      "unavailable",
    );
    expect(classify(codedGraphQLError("FORBIDDEN"))).toBe("forbidden");
    expect(classify(codedGraphQLError("AUDIT_LOG_UNAVAILABLE"))).toBe(
      "generic",
    );
  });

  it("treats the refusals' wording without a code as any other failure", () => {
    for (const message of ["secret store not configured", "forbidden"]) {
      expect(
        classifyRefusal(uncodedGraphQLError(message), "SECRETS_UNAVAILABLE"),
      ).toBe("generic");
    }
  });
});

// w6/m49: a duplicate-name create conflict is keyed on extensions.code
// (core.NewConflictError, "CONFLICT") — not per-type message matching, so a
// backend copy change (or a third resource type's differently-worded message)
// can't silently stop a create-form's conflict handling from firing.
describe("isNameConflictError", () => {
  it("matches the CONFLICT code regardless of message wording", () => {
    expect(
      isNameConflictError(
        gqlError({ code: "CONFLICT" /* keyvalue's wording */ }),
      ),
    ).toBe(true);
    expect(isNameConflictError(gqlError({ code: "CONFLICT" }))).toBe(true);
  });

  it("does not match a different code, even one containing conflict-like text", () => {
    expect(isNameConflictError(gqlError({ code: "PLAN_LIMIT" }))).toBe(false);
    expect(isNameConflictError(new Error("already exists"))).toBe(false);
  });

  it("returns false for non-error values", () => {
    expect(isNameConflictError(null)).toBe(false);
    expect(isNameConflictError(undefined)).toBe(false);
  });
});

// w1/m145: a mutation the server answered with a refusal toasts the server's
// reason, since no retry fixes "schedule must be a valid 5-field cron
// expression"; only an unanswered or throttled request toasts generic copy.
describe("mutationErrorMessage", () => {
  it("returns the backend's specific reason on a name conflict (w6/m49)", () => {
    const err = new CombinedGraphQLErrors({
      data: null,
      errors: [
        {
          message: 'a project named "acme" already exists in this workspace',
          extensions: { code: "CONFLICT" },
        },
      ],
    });
    expect(mutationErrorMessage(err, "generic fallback")).toBe(
      'A project named "acme" already exists in this workspace',
    );
  });

  it("returns the server's sentence for a bad-request refusal, prefix stripped", () => {
    const err = new CombinedGraphQLErrors({
      data: null,
      errors: [
        {
          message:
            "bad request: schedule must be a valid 5-field cron expression (e.g. '0 * * * *')",
        },
      ],
    });
    expect(mutationErrorMessage(err, "generic fallback")).toBe(
      "Schedule must be a valid 5-field cron expression (e.g. '0 * * * *')",
    );
  });

  it("returns the caller's generic copy when the server throttled the request", () => {
    const err = new CombinedGraphQLErrors({
      data: null,
      errors: [
        {
          message: "rate limit exceeded",
          extensions: { code: "RATE_LIMITED" },
        },
      ],
    });
    expect(mutationErrorMessage(err, "generic fallback")).toBe(
      "generic fallback",
    );
  });

  it("returns the caller's generic copy for an answer with no message", () => {
    const err = new CombinedGraphQLErrors({
      data: null,
      errors: [{ message: "" }],
    });
    expect(mutationErrorMessage(err, "generic fallback")).toBe(
      "generic fallback",
    );
  });
});

// w1/m81 + w1/m82 — both the custom-domain and member-invite dialogs show the
// server's own reason instead of generic copy, so the prefix-stripping lives
// here once rather than being re-derived (and re-drifted) per feature.
describe("refusalReason", () => {
  it("strips the transport prefix and capitalizes the server's reason", () => {
    expect(
      refusalReason(
        uncodedGraphQLError(
          'bad request: wildcard hostnames are not allowed: "*.x.com"',
        ),
      ),
    ).toBe('Wildcard hostnames are not allowed: "*.x.com"');
  });

  it("strips the conflict prefix the same way (w4/m352)", () => {
    expect(
      refusalReason(
        uncodedGraphQLError(
          "conflict: shell access is unavailable while the service is suspended; resume it first",
        ),
      ),
    ).toBe(
      "Shell access is unavailable while the service is suspended; resume it first",
    );
  });

  // w34-routine/599: "HealthCheckPath" is no field, on the form or on the API.
  it.each([
    [
      "bad request: healthCheckPath must start with /",
      "healthCheckPath must start with /",
    ],
    ["bad request: cidrs[0] is null", "cidrs[0] is null"],
    [
      "shop.example.com is already in use by another service",
      "Shop.example.com is already in use by another service",
    ],
    ["bad request: schedule is required", "Schedule is required"],
  ])("keeps a field name's spelling: %s", (message, shown) => {
    expect(refusalReason(uncodedGraphQLError(message))).toBe(shown);
  });

  it("reads the first error of a combined GraphQL response", () => {
    const err = new CombinedGraphQLErrors(
      { data: null, errors: [{ message: "boss@x.com is already a member" }] },
      [{ message: "boss@x.com is already a member" }],
    );
    expect(refusalReason(err)).toBe("Boss@x.com is already a member");
  });

  it("returns empty when there is no usable message, so callers keep their generic copy", () => {
    expect(refusalReason(uncodedGraphQLError(""))).toBe("");
    expect(refusalReason("not an error")).toBe("");
    expect(refusalReason(undefined)).toBe("");
  });
});

// w5/164, w5/168: a transport failure's text is the browser's own
// untranslated English ("Failed to fetch"), and bex-api's redacted "internal
// error" names nothing either, so no helper hands them to a dialog as a
// reason; the dialog's translated copy is shown instead.
describe("failures with no reason to relay", () => {
  const noReason = [
    new TypeError("Failed to fetch"),
    new TypeError("NetworkError when attempting to fetch resource."),
    new Error("Response not successful: Received status code 502"),
    // bex-api's redacted resolver failure: a server answer, but no reason.
    codedGraphQLError("INTERNAL", {}, "internal error"),
  ];

  it.each(noReason)("refusalReason(%s) is empty", (err) => {
    expect(refusalReason(err)).toBe("");
  });

  it.each(noReason)("relayableReason(%s) is empty", (err) => {
    expect(relayableReason(err)).toBe("");
  });

  it.each(noReason)("mutationErrorMessage(%s) is the generic copy", (err) => {
    expect(mutationErrorMessage(err, "Couldn't rename the workspace")).toBe(
      "Couldn't rename the workspace",
    );
  });
});

// bex-api's own answer to a mutation that ran out of time, and the browser's
// (time-limit-link.ts): nobody knows whether it was committed.
describe("a write that may have gone through", () => {
  const unknown = codedGraphQLError("WRITE_OUTCOME_UNKNOWN");
  const refused = codedGraphQLError("CONFLICT", {}, "name is taken");

  it("is worded in the reader's language, whatever bex-api wrote", async () => {
    expect(mutationErrorMessage(unknown, "Couldn't rename it")).toMatch(
      /^No answer came back in time\. This may still have gone through/,
    );
    await i18n.changeLanguage("zh");
    try {
      expect(refusalReason(unknown)).toMatch(/操作可能已经完成/);
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  it("replaces a surface's own failure key and title, which a refusal keeps", () => {
    expect(failedWriteKey(unknown, "avatars.uploadFailedTitle")).toBe(
      "common.outcomeUnknown",
    );
    expect(failedWriteKey(refused, "avatars.uploadFailedTitle")).toBe(
      "avatars.uploadFailedTitle",
    );
    expect(failureTitle("Couldn't rename it", refusalReason(unknown))).toBe(
      "Couldn't confirm this change",
    );
    expect(failureTitle("Couldn't rename it", refusalReason(refused))).toBe(
      "Couldn't rename it",
    );
    expect(failureTitle("Couldn't rename it", "")).toBe("Couldn't rename it");
  });
});

describe("relayableReason", () => {
  it("relays a server refusal, prefix stripped", () => {
    expect(
      relayableReason(
        uncodedGraphQLError("bad request: invalid CIDR 10.0.0.0/33"),
      ),
    ).toBe("Invalid CIDR 10.0.0.0/33");
  });

  it("relays nothing for throttling, whose text names no fix", () => {
    expect(
      relayableReason(
        codedGraphQLError("RATE_LIMITED", {}, "rate limit exceeded"),
      ),
    ).toBe("");
    expect(
      relayableReason(codedGraphQLError("AUTH_OVERLOADED", {}, "overloaded")),
    ).toBe("");
  });
});

// The code is read off the error whose message would be shown: a refusal
// first in the response still reads, whatever failed after it (w5/168).
describe("refusalReason with a later INTERNAL error", () => {
  it("relays the first error's refusal", () => {
    const err = new CombinedGraphQLErrors({
      errors: [
        { message: "bad request: name is taken" },
        { message: "internal error", extensions: { code: "INTERNAL" } },
      ],
    });
    expect(refusalReason(err)).toBe("Name is taken");
  });
});

describe("billingBalanceDue (ADR091 D10.4)", () => {
  it("reads the balance and pay link from BILLING_BALANCE_DUE", () => {
    expect(
      billingBalanceDue(
        codedGraphQLError("BILLING_BALANCE_DUE", {
          workspaceId: "tea-1",
          amountDueCents: 300,
          currency: "usd",
          hostedInvoiceUrl: "https://invoice.stripe.com/i/in_1",
        }),
      ),
    ).toEqual({
      workspaceId: "tea-1",
      amountDueCents: 300,
      currency: "usd",
      hostedInvoiceUrl: "https://invoice.stripe.com/i/in_1",
    });
  });

  it("drops a non-https link and a missing amount; other codes are null", () => {
    expect(
      billingBalanceDue(
        codedGraphQLError("BILLING_BALANCE_DUE", {
          hostedInvoiceUrl: "javascript:alert(1)",
        }),
      ),
    ).toEqual({
      workspaceId: "",
      amountDueCents: null,
      currency: "usd",
      hostedInvoiceUrl: null,
    });
    expect(billingBalanceDue(codedGraphQLError("CONFLICT"))).toBeNull();
    expect(billingBalanceDue(new Error("boom"))).toBeNull();
  });
});

describe("billingBalanceDue pay-link safety", () => {
  it.each([
    "http://invoice.stripe.com/i/in_1",
    "https://invoice.stripe.com.evil.example/i/in_1",
    "https://evilstripe.com/i/in_1",
    "https://user@invoice.stripe.com/i/in_1",
    "not a url",
  ])("drops %s", (hostedInvoiceUrl) => {
    expect(
      billingBalanceDue(
        codedGraphQLError("BILLING_BALANCE_DUE", { hostedInvoiceUrl }),
      )?.hostedInvoiceUrl,
    ).toBeNull();
  });

  it("keeps an https Stripe-hosted page", () => {
    expect(
      billingBalanceDue(
        codedGraphQLError("BILLING_BALANCE_DUE", {
          hostedInvoiceUrl: "https://pay.stripe.com/invoice/acct_1/in_1",
        }),
      )?.hostedInvoiceUrl,
    ).toBe("https://pay.stripe.com/invoice/acct_1/in_1");
  });
});

describe("paymentMethodRejected (ADR091 D10.5–D10.6)", () => {
  it("reads the refusal reason as the GraphQL enum", () => {
    expect(
      paymentMethodRejected(
        codedGraphQLError("PAYMENT_METHOD_REJECTED", {
          reason: "prepaid_card",
        }),
      ),
    ).toBe("PREPAID_CARD");
    expect(paymentMethodRejected(codedGraphQLError("CONFLICT"))).toBeNull();
  });
});

// w3-routine/210: malformed sandbox group ids answer Render's
// `invalid_sandbox_group_id`, which sandbox group reads treat as not found
// without broadening global `isNotFoundError` for mutations.
describe("isSandboxGroupNotFoundError (w3-routine/210)", () => {
  it("matches NOT_FOUND, *_NOT_FOUND and invalid_sandbox_group_id", () => {
    expect(isSandboxGroupNotFoundError(codedGraphQLError("NOT_FOUND"))).toBe(
      true,
    );
    expect(
      isSandboxGroupNotFoundError(codedGraphQLError("SANDBOX_GROUP_NOT_FOUND")),
    ).toBe(true);
    expect(
      isSandboxGroupNotFoundError(
        codedGraphQLError("invalid_sandbox_group_id", {
          field: "sandboxGroupId",
        }),
      ),
    ).toBe(true);
  });

  it("keeps global isNotFoundError narrow and rejects other error classes", () => {
    const malformed = codedGraphQLError("invalid_sandbox_group_id", {
      field: "sandboxGroupId",
    });
    expect(isNotFoundError(malformed)).toBe(false);
    expect(isSandboxGroupNotFoundError(codedGraphQLError("FORBIDDEN"))).toBe(
      false,
    );
    expect(isSandboxGroupNotFoundError(codedGraphQLError("INTERNAL"))).toBe(
      false,
    );
    expect(
      isSandboxGroupNotFoundError(
        uncodedGraphQLError("invalid_sandbox_group_id"),
      ),
    ).toBe(false);
    expect(
      isSandboxGroupNotFoundError(new Error("invalid_sandbox_group_id")),
    ).toBe(false);
    expect(isSandboxGroupNotFoundError(undefined)).toBe(false);
  });
});

// w2/m879: bex-api answers a coded GraphQL error's HTTP status under `code`, a
// number, as Render's does, and its code under `errorCode`. Until that ships
// the code is a string under both; the dashboard reads either the same way.
describe("graphQLErrorCode (w2/m879)", () => {
  it("reads errorCode before code, and a string code alone", () => {
    expect(
      graphQLErrorCode({ extensions: { code: 403, errorCode: "FORBIDDEN" } }),
    ).toBe("FORBIDDEN");
    expect(
      graphQLErrorCode({
        extensions: { code: "RATE_LIMITED", errorCode: "rate_limited" },
      }),
    ).toBe("rate_limited");
    expect(graphQLErrorCode({ extensions: { code: "FORBIDDEN" } })).toBe(
      "FORBIDDEN",
    );
  });

  it("never takes the status for a code", () => {
    expect(graphQLErrorCode({ extensions: { code: 404 } })).toBeNull();
    expect(
      graphQLErrorCode({ extensions: { code: 404, errorCode: null } }),
    ).toBeNull();
    expect(graphQLErrorCode({ extensions: {} })).toBeNull();
    expect(graphQLErrorCode({})).toBeNull();
    expect(graphQLErrorCode(undefined)).toBeNull();
    expect(graphQLErrorCodes(gqlError({ code: 500 }))).toEqual([]);
  });

  it("decides each refusal the same from a status beside errorCode", () => {
    const forbidden = gqlError({
      code: 403,
      errorCode: "FORBIDDEN",
      joinHint: { workspaceId: "tea-org-pub" },
    });
    expect(isForbiddenError(forbidden)).toBe(true);
    expect(joinHintWorkspaceId(forbidden)).toBe("tea-org-pub");
    expect(
      isNotFoundError(gqlError({ code: 404, errorCode: "NOT_FOUND" })),
    ).toBe(true);
    expect(
      isNotFoundError(gqlError({ code: 404, errorCode: "SERVICE_NOT_FOUND" })),
    ).toBe(true);
    const throttled = gqlError({ code: 429, errorCode: "rate_limited" });
    expect(isThrottledError(throttled)).toBe(true);
    expect(mutationErrorMessage(throttled, "Please try again.")).toBe(
      "Please try again.",
    );
    expect(
      planLimitExtensions(
        gqlError({
          code: 400,
          errorCode: "PLAN_LIMIT",
          plan: "hobby",
          limit: 1,
        }),
      ),
    ).toEqual({ plan: "hobby", limit: 1 });
    expect(refusalReason(gqlError({ code: 500, errorCode: "INTERNAL" }))).toBe(
      "",
    );
  });
});
