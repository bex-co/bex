import { describe, it, expect, vi } from "vitest";
import { createElement, type ReactNode } from "react";
import { act, renderHook } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const addCustomDomain = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (doc: { definitions?: Array<{ name?: { value?: string } }> }) =>
    doc.definitions?.[0]?.name?.value === "AddCustomDomain"
      ? [addCustomDomain]
      : [vi.fn()],
}));

import {
  classifyAddError,
  useCustomDomainMutations,
} from "@/features/services/hooks/use-custom-domains";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { isPaymentRequiredError } from "@/common/lib/graphql-error";
import {
  PaymentRequiredContext,
  type PaymentRequiredContextValue,
} from "@/features/usage/context/payment-required-context";
import { PaymentOnboardingCancelledError } from "@/features/usage/context/payment-required-error";

describe("classifyAddError", () => {
  // bex-api's coded refusals (w5/m118): the dialog keys on the code, so the
  // server's wording can change without the localized line going missing.
  const coded = (code: string, message: string) =>
    codedGraphQLError(code, {}, message);

  it("maps the two coded refusals to their localized keys", () => {
    expect(
      classifyAddError(
        coded(
          "domain_name_conflict",
          "this domain already exists on another site",
        ),
      ),
    ).toEqual({ key: "services.domainAddConflict" });
    expect(
      classifyAddError(
        coded(
          "CUSTOM_DOMAIN_RESERVED",
          '"api.onbex.co" is a reserved platform hostname',
        ),
      ),
    ).toEqual({ key: "services.domainAddReserved" });
  });

  // w2/099: bex-api names a holder in the caller's own workspace under
  // extensions.domainConflict, which the dialog links as Render's does.
  it("returns the holder bex-api names for a domain another service holds", () => {
    const conflict = (domainConflict: unknown) =>
      classifyAddError(
        codedGraphQLError(
          "domain_name_conflict",
          { domainConflict },
          "this domain already exists on another site",
        ),
      );
    expect(
      conflict({
        serviceId: "srv-holder",
        serviceName: "Holder Site",
        userFacingTypeSlug: "web",
      }),
    ).toEqual({
      holder: { serviceId: "srv-holder", serviceName: "Holder Site" },
    });
    // A holder it cannot link keeps today's line.
    for (const unusable of [
      null,
      "srv-holder",
      { serviceId: "srv-holder" },
      { serviceId: "", serviceName: "Holder Site" },
      { serviceId: "srv-holder", serviceName: 7 },
    ]) {
      expect(conflict(unusable)).toEqual({
        key: "services.domainAddConflict",
      });
    }
  });

  // w4/558: a service's own <slug>.onbex.co can never be its custom domain.
  it("names a service's own platform subdomain", () => {
    expect(
      classifyAddError(
        coded(
          "CUSTOM_DOMAIN_OWN_PLATFORM_HOST",
          '"web.onbex.co" is already this service\'s platform subdomain',
        ),
      ),
    ).toEqual({ key: "services.domainAddOwnPlatformHost" });
  });

  it("decides by the code, not the wording", () => {
    // The old sentinel text with no code is just another refusal now.
    expect(
      classifyAddError(
        uncodedGraphQLError("host already exists on another site"),
      ),
    ).toEqual({ detail: "Host already exists on another site" });
    expect(
      classifyAddError(coded("domain_name_conflict", "reworded upstream")),
    ).toEqual({ key: "services.domainAddConflict" });
  });

  it("surfaces the server's own reason for any other refusal (strips the bad-request prefix)", () => {
    // The wildcard case the QA walk hit: coded CUSTOM_DOMAIN_INVALID but not
    // given its own line, so the dialog must show *why* — the server's
    // message — not a generic failure.
    expect(
      classifyAddError(
        coded(
          "CUSTOM_DOMAIN_INVALID",
          'wildcard hostnames are not allowed: "*.x.com"',
        ),
      ),
    ).toEqual({ detail: 'Wildcard hostnames are not allowed: "*.x.com"' });

    // A different, unforeseen rejection also carries its own reason through.
    expect(
      classifyAddError(
        uncodedGraphQLError("bad request: apex domains are not supported"),
      ),
    ).toEqual({ detail: "Apex domains are not supported" });
  });

  it("unwraps a GraphQL error result to the first error's message", () => {
    const err = new CombinedGraphQLErrors(
      { data: null, errors: [{ message: "bad request: something specific" }] },
      [{ message: "bad request: something specific" }],
    );
    expect(classifyAddError(err)).toEqual({ detail: "Something specific" });
  });

  it("returns nothing to classify when the message is empty (caller falls back to the generic key)", () => {
    expect(classifyAddError(uncodedGraphQLError(""))).toEqual({});
    expect(classifyAddError("not an error")).toEqual({});
  });

  // w5/164: the browser's "Failed to fetch" is not a reason to show.
  it("returns nothing for a transport failure, so the dialog shows its own copy", () => {
    expect(classifyAddError(new TypeError("Failed to fetch"))).toEqual({});
  });
});

// w2/099: a refused add leaves the dialog Render's holder to link, or today's
// line when bex-api names none (a holder in another workspace).
describe("useCustomDomainMutations addError", () => {
  async function refusedAdd(domainConflict?: Record<string, string>) {
    addCustomDomain
      .mockReset()
      .mockRejectedValue(
        codedGraphQLError(
          "domain_name_conflict",
          domainConflict ? { domainConflict } : {},
          "this domain already exists on another site",
        ),
      );
    const { result } = renderHook(() =>
      useCustomDomainMutations("srv-web", vi.fn().mockResolvedValue([])),
    );
    await act(async () => {
      expect(await result.current.addDomain("shop.example.com")).toBeNull();
    });
    return result.current.addError;
  }

  it("names the holder in the caller's workspace", async () => {
    expect(
      await refusedAdd({
        serviceId: "srv-holder",
        serviceName: "Holder Site",
        userFacingTypeSlug: "web",
      }),
    ).toEqual({
      holder: { serviceId: "srv-holder", serviceName: "Holder Site" },
    });
  });

  it("keeps today's line when no holder is named", async () => {
    expect(await refusedAdd()).toEqual({
      message: "shop.example.com is already in use by another service",
    });
  });
});

// w33/m919: the two billing refusals of an add.
describe("classifyAddError billing refusals", () => {
  it("keeps the server's enforcement reason and marks it for the Billing link", () => {
    expect(
      classifyAddError(
        codedGraphQLError(
          "BILLING_ENFORCED",
          {},
          "workspace billing enforcement is active",
        ),
      ),
    ).toEqual({
      detail: "Workspace billing enforcement is active",
      billing: true,
    });
  });

  it("words a payment refusal, whether the payment flow was left or never asked", () => {
    for (const refusal of [
      codedGraphQLError("payment_info_required"),
      new PaymentOnboardingCancelledError(),
    ]) {
      expect(classifyAddError(refusal)).toEqual({
        key: "services.domainAddPaymentRequired",
        billing: true,
      });
    }
  });
});

describe("useCustomDomainMutations payment flow", () => {
  function withGate(gate: PaymentRequiredContextValue) {
    return ({ children }: { children: ReactNode }) =>
      createElement(PaymentRequiredContext.Provider, { value: gate }, children);
  }

  async function add(gate: PaymentRequiredContextValue) {
    const { result } = renderHook(
      () => useCustomDomainMutations("srv-web", vi.fn().mockResolvedValue([])),
      { wrapper: withGate(gate) },
    );
    let added: unknown;
    await act(async () => {
      added = await result.current.addDomain("third.example.com");
    });
    return { added, addError: result.current.addError };
  }

  it("retries the add once the shared flow has a payment method", async () => {
    addCustomDomain
      .mockReset()
      .mockRejectedValueOnce(codedGraphQLError("payment_info_required"))
      .mockResolvedValueOnce({
        data: { addCustomDomain: { name: "third.example.com" } },
      });
    // The provider's contract: a payment refusal opens the flow, which runs
    // the same action again once a card is bound.
    const gate: PaymentRequiredContextValue = {
      run: async (action) => {
        try {
          return await action();
        } catch (error) {
          if (!isPaymentRequiredError(error)) throw error;
        }
        return action();
      },
    };
    const { added, addError } = await add(gate);
    expect(addCustomDomain).toHaveBeenCalledTimes(2);
    expect(added).toMatchObject({ primary: { name: "third.example.com" } });
    expect(addError).toBeNull();
  });

  it("says why, with the Billing link, when the payment flow is left", async () => {
    addCustomDomain
      .mockReset()
      .mockRejectedValue(codedGraphQLError("payment_info_required"));
    const gate: PaymentRequiredContextValue = {
      run: async (action) => {
        await action().catch(() => undefined);
        throw new PaymentOnboardingCancelledError();
      },
    };
    const { added, addError } = await add(gate);
    expect(added).toBeNull();
    expect(addError).toEqual({
      message:
        "third.example.com would go past the custom domains your plan includes. Add a payment method to add it.",
      billing: true,
    });
  });
});
