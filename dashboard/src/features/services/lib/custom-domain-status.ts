import type { CustomDomainView } from "@/features/services/types";

// A custom domain's two statuses in Render's words (w4/m968; Render's
// dashboard bundle, entry index-DLMllpdv.js, read 2026-12-11). Its Verified
// Status is "Waiting for DNS" until the traffic record points at the service,
// "Verification Error" once a check has failed, then "Verified". Its
// Certificate Status is "Waiting for Verification" until then, "Certificate
// Pending" while the certificate issues, "Certificate Error" when issuance
// failed, then "Certificate Issued". Render's "Unknown" appears only while its
// separate certificate read is loading; bex's statuses come with the list.

export type DomainDnsStatus = "verified" | "error" | "pending";
export type DomainCertificateStatus =
  | "issued"
  | "error"
  | "pending"
  | "waiting";

// cert-manager's own words for an issuance still under way rather than
// failed: the Certificate's Ready message while it issues or renews, a
// Challenge waiting on its self check, and one just accepted. Any other
// certificateReason (a failed Order, a CA's refusal, a CAA record that
// refuses bex's certificate authorities, a certificate that expired unrenewed)
// is a failure.
const CERTIFICATE_PROGRESS = [
  /^Issuing certificate as Secret\b/,
  /^Renewing certificate\b/,
  /^Waiting for (?:HTTP|DNS)-01 challenge propagation\b/,
  /^Successfully authorized domain\b/,
];

/** Whether bex-api's certificateReason says issuance failed. */
export function certificateFailed(reason: string | null): boolean {
  return (
    !!reason && !CERTIFICATE_PROGRESS.some((progress) => progress.test(reason))
  );
}

/**
 * The Verified Status. A check that found a conflicting record
 * (verificationReason) or one run from this page that left the domain
 * unverified, as Render's does, is an error; otherwise it waits for DNS.
 */
export function domainDnsStatus(
  domain: Pick<CustomDomainView, "dnsVerified" | "verificationReason">,
  verifyAttempted: boolean,
): DomainDnsStatus {
  if (domain.dnsVerified) return "verified";
  return domain.verificationReason || verifyAttempted ? "error" : "pending";
}

/** The Certificate Status. */
export function domainCertificateStatus(
  domain: Pick<
    CustomDomainView,
    "dnsVerified" | "certificateVerified" | "certificateReason"
  >,
): DomainCertificateStatus {
  if (domain.certificateVerified) return "issued";
  if (!domain.dnsVerified) return "waiting";
  return certificateFailed(domain.certificateReason) ? "error" : "pending";
}

/**
 * What a domain's Verify control offers, or null where it cannot help:
 * Render shows it on an unverified domain ("Verify") and as "Retry
 * Verification" once verification or the certificate has failed.
 */
export function domainVerifyAction(
  dns: DomainDnsStatus,
  certificate: DomainCertificateStatus,
): "verify" | "retry" | null {
  if (dns === "error" || certificate === "error") return "retry";
  return dns === "pending" ? "verify" : null;
}
