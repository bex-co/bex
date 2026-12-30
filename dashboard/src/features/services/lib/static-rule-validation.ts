import type { en } from "@/i18n";
import type {
  StaticHeaderView,
  StaticRouteView,
} from "@/features/services/types";

/**
 * The per-field rules bex-api enforces on static-site edge rules
 * (lego/backend/internal/apps/service.go validateStaticRoutes/Headers), checked
 * in the row so an invalid rule is marked where it is, before Save, instead of
 * a toast naming "Routes[1]" by its zero-based wire index (w4/145). The server
 * stays authoritative; these are the rules a row can check on its own.
 */
export type RuleFieldErrors<T> = Partial<Record<keyof T, keyof typeof en>>;

// The server trims surrounding whitespace before checking (w4/136), so the row
// does too.
function pathError(raw: string): keyof typeof en | undefined {
  const value = raw.trim();
  if (value === "") return "services.staticRuleRequired";
  if (!value.startsWith("/")) return "services.staticRulePathSlash";
  return undefined;
}

// A destination is a path or an http(s) URL, and the path need not start with
// "/": Render's own redwoodjs template deploys `replace_with_api_url/*`
// (w33/007). A colon in its first segment would read as another scheme
// (`javascript:`), which bex-api refuses.
function destinationPathError(raw: string): keyof typeof en | undefined {
  const value = raw.trim();
  if (value === "") return "services.staticRuleRequired";
  const firstSegment = value.split(/[?#]/, 1)[0].split("/", 1)[0];
  if (firstSegment.includes(":"))
    return "services.staticRuleDestinationPathOrUrl";
  return undefined;
}

// Check the configured path before browser URL normalization can erase dot
// segments or backslashes. Decode percent bytes once, matching Go's URL.Path;
// query/fragment escapes are validated but remain data, not path selectors.
function unsafeDestination(value: string): boolean {
  if (/%(?![0-9a-f]{2})/i.test(value)) return true;
  const path = value
    .split(/[?#]/, 1)[0]
    .replace(/%([0-9a-f]{2})/gi, (_, byte: string) =>
      String.fromCharCode(Number.parseInt(byte, 16)),
    );
  const unsafe = (input: string) => {
    if (input.startsWith("//") || input.includes("\\")) return true;
    for (const character of input) {
      const code = character.charCodeAt(0);
      if (code < 0x20 || code === 0x7f) return true;
    }
    return false;
  };
  return unsafe(value) || unsafe(path);
}

// The server caps static sites at 100 route rules and 100 custom headers
// (lego/backend/internal/apps/service.go maxStaticRoutes / maxStaticHeaders).
export const MAX_STATIC_ROUTES = 100;
export const MAX_STATIC_HEADERS = 100;

// A redirect (w8/162) or a rewrite (w8/184) may name a full http(s) URL, as on
// Render: a valid DNS hostname or canonical IP literal, an optional port, no
// credentials, no wildcard. The server also refuses a rewrite whose host can
// never be public.
const EXTERNAL_REDIRECT = /^https?:\/\/([^/?#\\\s]+)([/?#][^\\\s]*)?$/i;
const EXTERNAL_AUTHORITY = /^(?:\[([^\]]+)\]|([^:[\]]+))(?::(\d+))?$/;
const DNS_LABEL = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i;
// A final label like this makes the host an IPv4 address in a non-canonical
// spelling (127.1, 0x7f.0.0.1), not a DNS name.
const NUMERIC_IPV4_LABEL = /^(?:\d+|0x[0-9a-f]*)$/i;
const BRACKETED_IPV6_URL = /^https?:\/\/\[([^\]]+)\](:\d+)?([/?#][^\\\s]*)?$/i;

// Non-public DNS suffixes mirroring lego/types/netutil/ssrf.go.
const NON_PUBLIC_HOST_SUFFIXES = [
  ".localhost",
  ".local",
  ".internal",
  ".lan",
  ".svc",
  ".cluster.local",
  ".home.arpa",
] as const;

function parseCanonicalIPv4(
  host: string,
): [number, number, number, number] | null {
  const parts = host.split(".");
  if (parts.length !== 4) return null;
  const octets: number[] = [];
  for (const part of parts) {
    if (!/^(?:0|[1-9]\d{0,2})$/.test(part)) return null;
    const value = Number(part);
    if (value > 255) return null;
    octets.push(value);
  }
  return octets as [number, number, number, number];
}

// Mirrors lego/types/netutil/ssrf.go UnsafeOriginIP for canonical IPv4.
function isUnsafeIPv4(a: number, b: number, c: number): boolean {
  if (a === 0 || a === 10 || a === 127) return true; // 0.0.0.0/8, 10.0.0.0/8, 127.0.0.0/8
  if (a === 100 && b >= 64 && b <= 127) return true; // 100.64.0.0/10 CGNAT
  if (a === 169 && b === 254) return true; // 169.254.0.0/16 link-local / metadata
  if (a === 172 && b >= 16 && b <= 31) return true; // 172.16.0.0/12 private
  if (a === 192 && b === 0 && (c === 0 || c === 2)) return true; // 192.0.0.0/24, 192.0.2.0/24
  if (a === 192 && b === 88 && c === 99) return true; // 192.88.99.0/24 6to4 relay
  if (a === 192 && b === 168) return true; // 192.168.0.0/16 private
  if (a === 198 && (b === 18 || b === 19)) return true; // 198.18.0.0/15 benchmarking
  if (a === 198 && b === 51 && c === 100) return true; // 198.51.100.0/24 TEST-NET-2
  if (a === 203 && b === 0 && c === 113) return true; // 203.0.113.0/24 TEST-NET-3
  if (a >= 224) return true; // 224.0.0.0/4 multicast + 240.0.0.0/4 reserved/broadcast
  return false;
}

function parseIPv6Hextets(
  part: string,
  allowIPv4Tail: boolean,
): number[] | null {
  if (part === "") return [];
  const tokens = part.split(":");
  const groups: number[] = [];
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (allowIPv4Tail && i === tokens.length - 1 && token.includes(".")) {
      const v4 = parseCanonicalIPv4(token);
      if (!v4) return null;
      groups.push((v4[0] << 8) | v4[1], (v4[2] << 8) | v4[3]);
      continue;
    }
    if (!/^[0-9a-f]{1,4}$/i.test(token)) return null;
    groups.push(Number.parseInt(token, 16));
  }
  return groups;
}

function parseCanonicalIPv6(raw: string): number[] | null {
  const halves = raw.split("::");
  if (halves.length > 2) return null;
  if (halves.length === 1) {
    const groups = parseIPv6Hextets(halves[0], true);
    return groups && groups.length === 8 ? groups : null;
  }
  const head = parseIPv6Hextets(halves[0], false);
  const tail = parseIPv6Hextets(halves[1], true);
  if (!head || !tail) return null;
  const missing = 8 - head.length - tail.length;
  if (missing < 1) return null;
  return [...head, ...Array<number>(missing).fill(0), ...tail];
}

// Mirrors lego/types/netutil/ssrf.go UnsafeOriginIP for canonical IPv6.
function isUnsafeIPv6(g: number[]): boolean {
  if (g[0] === 0 && g[1] === 0 && g[2] === 0 && g[3] === 0) {
    // IPv4-compatible ::/96, with unspecified (::) and loopback (::1).
    if (g[4] === 0 && g[5] === 0) return true;
    // IPv4-translated ::ffff:0:0:0/96 (SIIT).
    if (g[4] === 0xffff && g[5] === 0) return true;
    // IPv4-mapped ::ffff:0:0/96.
    if (g[4] === 0 && g[5] === 0xffff) {
      return isUnsafeIPv4(g[6] >> 8, g[6] & 0xff, g[7] >> 8);
    }
  }
  // Unique local fc00::/7, link-local unicast fe80::/10, site-local fec0::/10,
  // multicast ff00::/8.
  if ((g[0] & 0xfe00) === 0xfc00) return true;
  if ((g[0] & 0xffc0) === 0xfe80) return true;
  if ((g[0] & 0xffc0) === 0xfec0) return true;
  if ((g[0] & 0xff00) === 0xff00) return true;
  // Special-purpose prefixes: 64:ff9b::/96 and 64:ff9b:1::/48 (NAT64),
  // 100::/64 (discard), 2001::/32 (Teredo), 2001:2::/48 (benchmarking),
  // 2001:db8::/32 and 3fff::/20 (docs), 2002::/16 (6to4), 5f00::/16 (SRv6).
  if (g[0] === 0x0064 && g[1] === 0xff9b && g[2] === 1) return true;
  if (
    g[0] === 0x0064 &&
    g[1] === 0xff9b &&
    g[2] === 0 &&
    g[3] === 0 &&
    g[4] === 0 &&
    g[5] === 0
  ) {
    return true;
  }
  if (g[0] === 0x0100 && g[1] === 0 && g[2] === 0 && g[3] === 0) return true;
  if (g[0] === 0x2001 && (g[1] === 0x0000 || g[1] === 0x0db8)) return true;
  if (g[0] === 0x2001 && g[1] === 2 && g[2] === 0) return true;
  if (g[0] === 0x2002) return true;
  if (g[0] === 0x3fff && g[1] < 0x1000) return true;
  if (g[0] === 0x5f00) return true;
  return false;
}

function privateBracketedIPv6Rewrite(value: string): boolean {
  const match = BRACKETED_IPV6_URL.exec(value);
  if (!match) return false;
  if (unsafeDestination(match[3] ?? "")) return false;
  const rawHost = match[1];
  const zoneIdx = rawHost.indexOf("%");
  const ipPart = zoneIdx === -1 ? rawHost : rawHost.slice(0, zoneIdx);
  const groups = parseCanonicalIPv6(ipPart);
  if (!groups) return false;
  if (zoneIdx !== -1) return rawHost.slice(zoneIdx + 1) !== "";
  return isUnsafeIPv6(groups);
}

// Mirrors apps.validatePublicRewriteHost / netutil.UnsafeOriginHost for
// canonical literal private, loopback, link-local, and cluster-internal hosts
// (ADR103 row #4). Only called when route.type === "rewrite".
function privateRewriteHost(value: string): boolean {
  const authority = value.slice(value.indexOf("//") + 2).split(/[/?#]/, 1)[0];
  // privateBracketedIPv6Rewrite judges an IPv6 literal.
  if (authority.startsWith("[")) return false;
  const host = authority.split(":", 1)[0].toLowerCase().replace(/\.+$/, "");
  if (host === "") return false;
  const ipv4 = parseCanonicalIPv4(host);
  if (ipv4) return isUnsafeIPv4(ipv4[0], ipv4[1], ipv4[2]);
  if (!host.includes(".")) return true;
  return NON_PUBLIC_HOST_SUFFIXES.some((suffix) => host.endsWith(suffix));
}

function validDNSHostname(host: string): boolean {
  const labels = host.split(".");
  return (
    host.length <= 253 &&
    labels.every((label) => DNS_LABEL.test(label)) &&
    !NUMERIC_IPV4_LABEL.test(labels[labels.length - 1])
  );
}

// Mirrors lego/types/netutil/ssrf.go ValidLiteralURLHost plus the server's
// 1..65535 port check.
function validExternalAuthority(authority: string): boolean {
  const match = EXTERNAL_AUTHORITY.exec(authority);
  if (!match) return false;
  const [, ipv6, host, port] = match;
  if (port !== undefined && (Number(port) < 1 || Number(port) > 65535)) {
    return false;
  }
  if (ipv6 !== undefined) return parseCanonicalIPv6(ipv6) !== null;
  return parseCanonicalIPv4(host) !== null || validDNSHostname(host);
}

function externalRedirectError(value: string): keyof typeof en | undefined {
  const match = EXTERNAL_REDIRECT.exec(value);
  if (
    !match ||
    !validExternalAuthority(match[1]) ||
    unsafeDestination(match[2] ?? "")
  ) {
    return "services.staticRuleExternalHost";
  }
  return undefined;
}

// bex-api counts a rule path in UTF-8 bytes (Go `len`), not in characters, so
// the row counts the same way: a source of 701 Chinese characters is 2101 bytes
// and over the 2048 budget (w21/043).
const utf8 = new TextEncoder();
const MAX_STATIC_PATH_BYTES = 2048;

function overPathBudget(trimmed: string): boolean {
  return utf8.encode(trimmed).length > MAX_STATIC_PATH_BYTES;
}

// The operator static-server's `:name` grammar (a whole path segment,
// [A-Za-z_][A-Za-z0-9_]*) and bex-api's routePlaceholderName pin the same
// vectors; this is the third copy, pinned by the dashboard test.
const PLACEHOLDER_SEGMENT = /^:([A-Za-z_][A-Za-z0-9_]*)$/;
const PLACEHOLDER_TOKEN = /:([A-Za-z0-9_]*)/g;

/** The `:name` segments a source declares, in order. */
function declaredPlaceholders(source: string): string[] {
  const names: string[] = [];
  for (const segment of source.split("/")) {
    const name = PLACEHOLDER_SEGMENT.exec(segment)?.[1];
    if (name) names.push(name);
  }
  return names;
}

// The destination's path, as bex-api's validateRoutePlaceholders reads it:
// the part before a query or fragment, percent-decoded once when every escape
// is well formed (Go's URL.Path), raw otherwise.
function destinationPath(destination: string): string {
  const afterHost = /^https?:\/\//i.test(destination)
    ? destination.slice(destination.indexOf("//") + 2).replace(/^[^/?#]*/, "")
    : destination;
  const path = afterHost.split(/[?#]/, 1)[0];
  if (/%(?![0-9a-f]{2})/i.test(path)) return path;
  return path.replace(/%([0-9a-f]{2})/gi, (_, byte: string) =>
    String.fromCharCode(Number.parseInt(byte, 16)),
  );
}

/** A destination `:name` (other than `:splat`) the source never declared. */
function undeclaredPlaceholder(
  destination: string,
  declared: string[],
): boolean {
  for (const [, name] of destinationPath(destination).matchAll(
    PLACEHOLDER_TOKEN,
  )) {
    if (
      /^[A-Za-z_]/.test(name) &&
      name !== "splat" &&
      !declared.includes(name)
    ) {
      return true;
    }
  }
  return false;
}

/**
 * A destination that ends in `*` under a source that does not, which Render's
 * form refuses ("No wildcard in source", w3-routine/317). Kept out of
 * `routeErrors` because bex-api accepts it: the rule may already be saved.
 */
export function unpairedWildcard({
  source,
  destination,
}: StaticRouteView): boolean {
  return destination.trim().endsWith("*") && !source.trim().endsWith("*");
}

export function routeErrors(
  route: StaticRouteView,
): RuleFieldErrors<StaticRouteView> {
  const errors: RuleFieldErrors<StaticRouteView> = {};
  const trimmedSource = route.source.trim();
  const declared = declaredPlaceholders(trimmedSource);
  const source = pathError(route.source);
  if (source) {
    errors.source = source;
  } else if (overPathBudget(trimmedSource)) {
    errors.source = "services.staticRulePathTooLong";
  } else if (new Set(declared).size !== declared.length) {
    errors.source = "services.staticRuleSourceRepeatsPlaceholder";
  }
  const trimmedDestination = route.destination.trim();
  const isRewrite = route.type.trim() === "rewrite";
  if (/^https?:\/\//i.test(trimmedDestination)) {
    if (overPathBudget(trimmedDestination)) {
      errors.destination = "services.staticRulePathTooLong";
    } else if (isRewrite && privateBracketedIPv6Rewrite(trimmedDestination)) {
      errors.destination = "services.staticRuleRewritePublicHost";
    } else {
      const external = externalRedirectError(trimmedDestination);
      if (external) errors.destination = external;
      else if (isRewrite && privateRewriteHost(trimmedDestination)) {
        errors.destination = "services.staticRuleRewritePublicHost";
      } else if (undeclaredPlaceholder(trimmedDestination, declared)) {
        errors.destination = "services.staticRuleUndeclaredPlaceholder";
      }
    }
    return errors;
  }
  const destination = destinationPathError(route.destination);
  if (destination) {
    errors.destination = destination;
  } else if (overPathBudget(trimmedDestination)) {
    errors.destination = "services.staticRulePathTooLong";
  } else if (unsafeDestination(trimmedDestination)) {
    // A network-path reference would leave the site (the open-redirect guard,
    // ADR029).
    errors.destination = "services.staticRuleLocalPath";
  } else if (undeclaredPlaceholder(trimmedDestination, declared)) {
    errors.destination = "services.staticRuleUndeclaredPlaceholder";
  }
  return errors;
}

// The header budgets and reserved names mirror bex-api's validateHeaders
// (lego/backend/internal/apps/service.go) and the Go reserved list
// (lego/types/v1alpha1/static_headers.go); the dashboard test pins the list so
// the two cannot drift apart (w4/402).
const MAX_STATIC_HEADER_NAME_LEN = 256;
const MAX_STATIC_HEADER_VALUE_LEN = 4096;

export const RESERVED_STATIC_HEADERS = [
  "Content-Length",
  "Transfer-Encoding",
  "Connection",
  "Keep-Alive",
  "Upgrade",
  "Te",
  "Trailer",
  "Proxy-Connection",
] as const;

const HEADER_NAME_TOKEN = /^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/;

// bex-api reads the value as UTF-8 bytes (httpguts.ValidHeaderFieldValue):
// HTAB, printable ASCII and every byte at or above 0x80 (obs-text) are valid,
// so a codepoint past U+00FF — whose UTF-8 bytes are all obs-text — is valid
// too, in any script.
function validHeaderValue(value: string): boolean {
  for (const byte of utf8.encode(value)) {
    if (byte === 0x09) continue; // HTAB is allowed in a field value.
    if (byte < 0x20 || byte === 0x7f) return false;
  }
  return true;
}

function setCookieHasDomain(value: string): boolean {
  return value
    .split(";")
    .slice(1)
    .some((attr) => {
      const eq = attr.indexOf("=");
      return eq !== -1 && attr.slice(0, eq).trim().toLowerCase() === "domain";
    });
}

export function headerErrors(
  header: StaticHeaderView,
): RuleFieldErrors<StaticHeaderView> {
  const errors: RuleFieldErrors<StaticHeaderView> = {};
  const path = pathError(header.path);
  if (path) errors.path = path;
  else if (overPathBudget(header.path.trim()))
    errors.path = "services.staticRulePathTooLong";

  const name = header.name.trim();
  if (name === "") {
    errors.name = "services.staticRuleRequired";
  } else if (name.length > MAX_STATIC_HEADER_NAME_LEN) {
    errors.name = "services.staticRuleHeaderNameTooLong";
  } else if (!HEADER_NAME_TOKEN.test(header.name)) {
    errors.name = "services.staticRuleHeaderNameInvalid";
  } else if (
    RESERVED_STATIC_HEADERS.some(
      (reserved) => reserved.toLowerCase() === name.toLowerCase(),
    )
  ) {
    errors.name = "services.staticRuleHeaderNameReserved";
  }

  // Bytes, like the server: Go's len counts UTF-8 bytes, so a codepoint
  // from U+0080 up costs two or more of the 4096.
  if (utf8.encode(header.value).length > MAX_STATIC_HEADER_VALUE_LEN) {
    errors.value = "services.staticRuleHeaderValueTooLong";
  } else if (!validHeaderValue(header.value)) {
    errors.value = "services.staticRuleHeaderValueInvalid";
  } else if (
    name.toLowerCase() === "set-cookie" &&
    setCookieHasDomain(header.value)
  ) {
    errors.value = "services.staticRuleCookieDomain";
  }
  return errors;
}

/**
 * Rewrites the server's wire index ("routes[1].destination …", which reaches
 * the toast capitalized as "Routes[1]") into the row a person counts ("Row 2:
 * destination …"). A message without an index passes through unchanged.
 */
export function humanizeRuleError(
  message: string,
  rowLabel: (row: number) => string,
): string {
  return message.replace(
    /\b(?:routes|headers)\[(\d+)\]\.?/i,
    (_, index: string) => `${rowLabel(Number(index) + 1)} `,
  );
}
