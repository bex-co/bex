/**
 * Whether a webhook Endpoint URL names a host bex can never deliver to:
 * the literal-host rule of the delivery guard (lego/types/netutil/ssrf.go
 * `UnsafeOriginIP`, implemented once in `@/common/lib/unsafe-origin-ip`)
 * and of the static-site rewrite check (apps/service.go
 * `validatePublicRewriteHost`) — a loopback, private, link-local, multicast,
 * unspecified or special-purpose address, a single-label name, or a name under
 * a local, internal or cluster suffix. A name that merely resolves to such an
 * address is caught when the delivery dials it, so it is not flagged here.
 *
 * It only informs: Render accepts any URL and reports a failed delivery in its
 * list, so the form notes the problem and still saves (w21/046). The vectors in
 * `__tests__/unreachable-destination.test.ts` are the ones the Go guard pins.
 */
import {
  isUnsafeIPv4Parts,
  isUnsafeIPv6,
  parseCanonicalIPv4,
  parseCanonicalIPv6,
} from "@/common/lib/unsafe-origin-ip";

const LOCAL_SUFFIXES = [
  "localhost",
  "local",
  "internal",
  "lan",
  "svc",
  "cluster.local",
  "home.arpa",
];

export function isUnreachableWebhookDestination(value: string): boolean {
  let hostname: string;
  try {
    hostname = new URL(value.trim()).hostname;
  } catch {
    return false; // not a URL: the form's own HTTPS message speaks
  }
  if (hostname === "") return false;
  if (hostname.startsWith("[") && hostname.endsWith("]")) {
    const groups = parseCanonicalIPv6(hostname.slice(1, -1));
    return groups !== null && isUnsafeIPv6(groups);
  }
  const host = hostname.toLowerCase().replace(/\.$/, "");
  const v4 = parseCanonicalIPv4(host);
  if (v4) return isUnsafeIPv4Parts(v4);
  if (!host.includes(".")) return true;
  return LOCAL_SUFFIXES.some(
    (suffix) => host === suffix || host.endsWith(`.${suffix}`),
  );
}

/**
 * The delivery guard's refusal (lego/types/netutil/ssrf.go), as it reaches a
 * delivery's transport error: the destination resolved to an address bex does
 * not dial. A Go test pins the sentence.
 */
export function isBlockedDestinationError(transportError: string): boolean {
  return transportError.includes("destination resolves to a blocked address");
}
