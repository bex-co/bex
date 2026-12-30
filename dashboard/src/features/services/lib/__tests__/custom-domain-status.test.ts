import { describe, expect, it } from "vitest";
import {
  certificateFailed,
  domainCertificateStatus,
  domainDnsStatus,
  domainVerifyAction,
} from "@/features/services/lib/custom-domain-status";

// Every certificateReason bex-api gives (lego/backend/internal/apps/domains.go
// domainCertificateReason) lands on one of Render's two words for a verified
// domain whose certificate is not issued: still issuing, or failed.
describe("certificateFailed", () => {
  it.each([
    // The Certificate's Ready message while cert-manager issues or renews.
    "Issuing certificate as Secret does not exist",
    'Issuing certificate as Secret was previously issued by "Issuer.cert-manager.io/letsencrypt"',
    "Renewing certificate as renewal was scheduled at 2026-12-01 00:00:00 +0000 UTC",
    // A Challenge waiting on its self check, and one just accepted.
    "Waiting for HTTP-01 challenge propagation: wrong status code '404', expected '200'",
    'Waiting for DNS-01 challenge propagation: DNS record for "example.com" not yet propagated',
    "Successfully authorized domain",
  ])("reads %j as still issuing", (reason) => {
    expect(certificateFailed(reason)).toBe(false);
  });

  it.each([
    // bex-api's CAA refusal (caaRefusedReason).
    'The domain\'s CAA records do not allow bex\'s certificate authorities to issue its certificate. Add CAA "issue" records for letsencrypt.org and pki.goog (and "issuewild" records for a wildcard domain), or remove the CAA records.',
    // A failed Order, with and without its own reason (acmeOrderReason).
    "ACME order errored",
    "Failed to finalize Order: 429 urn:ietf:params:acme:error:rateLimited: too many certificates already issued",
    // A Challenge the CA refused.
    "Error accepting authorization: acme: authorization error for example.com: 403 urn:ietf:params:acme:error:unauthorized",
    // The Certificate's Ready message once an unrenewed certificate has ended.
    "Certificate expired on Mon, 07 Dec 2026 10:00:00 UTC",
    // A message that only mentions progress further in.
    "Certificate request failed: Issuing certificate as Secret does not exist",
  ])("reads %j as a failure", (reason) => {
    expect(certificateFailed(reason)).toBe(true);
  });

  it("reads no reason as no failure", () => {
    expect(certificateFailed(null)).toBe(false);
    expect(certificateFailed("")).toBe(false);
  });
});

describe("domainDnsStatus", () => {
  const unverified = { dnsVerified: false, verificationReason: null };

  it("waits for DNS until a check fails", () => {
    expect(domainDnsStatus(unverified, false)).toBe("pending");
  });

  it("reads a check run from the page that left the domain unverified as an error", () => {
    expect(domainDnsStatus(unverified, true)).toBe("error");
  });

  it("reads a conflicting record bex-api found as an error", () => {
    expect(
      domainDnsStatus(
        { dnsVerified: false, verificationReason: "Conflicting AAAA" },
        false,
      ),
    ).toBe("error");
  });

  it("reads a verified domain as verified, whatever came before", () => {
    expect(
      domainDnsStatus({ dnsVerified: true, verificationReason: "stale" }, true),
    ).toBe("verified");
  });
});

describe("domainCertificateStatus", () => {
  it.each([
    [false, false, null, "waiting"],
    // An unverified domain has no certificate to fail.
    [false, false, "ACME order errored", "waiting"],
    [true, false, null, "pending"],
    [true, false, "Issuing certificate as Secret does not exist", "pending"],
    [true, false, "ACME order errored", "error"],
    [true, true, null, "issued"],
  ] as const)(
    "dnsVerified %s, certificateVerified %s, reason %j: %s",
    (dnsVerified, certificateVerified, certificateReason, status) => {
      expect(
        domainCertificateStatus({
          dnsVerified,
          certificateVerified,
          certificateReason,
        }),
      ).toBe(status);
    },
  );
});

describe("domainVerifyAction", () => {
  it.each([
    ["pending", "waiting", "verify"],
    ["error", "waiting", "retry"],
    ["verified", "pending", null],
    ["verified", "issued", null],
    ["verified", "error", "retry"],
  ] as const)("DNS %s, certificate %s: %s", (dns, certificate, action) => {
    expect(domainVerifyAction(dns, certificate)).toBe(action);
  });
});
