export interface IPAllowListEntryDraft {
  cidrBlock: string;
  description: string;
}

export function ipAllowListEntryKey(entries: IPAllowListEntryDraft[]) {
  return JSON.stringify(entries);
}

/**
 * A list as GraphQL reads it (`description` nullable) in the editor's draft
 * shape, or null when the response carried no list: not loaded is not "no
 * rules", since an empty list is deny-all wherever these rules apply.
 */
export function toIPAllowListDrafts(
  entries:
    | ReadonlyArray<{ cidrBlock: string; description: string | null } | null>
    | null
    | undefined,
): IPAllowListEntryDraft[] | null {
  if (entries == null) return null;
  return entries
    .filter((entry): entry is NonNullable<typeof entry> => entry != null)
    .map((entry) => ({
      cidrBlock: entry.cidrBlock,
      description: entry.description ?? "",
    }));
}

/**
 * Render's seeded allow-all pair for an environment or a workspace (bex-api's
 * `core.DefaultEnvironmentAllowList`): what one reads when nobody set rules,
 * and the reset every plan may write (w8/m137, w9/m388).
 */
export const ALLOW_ALL_PAIR_ENTRIES: IPAllowListEntryDraft[] = [
  { cidrBlock: "0.0.0.0/0", description: "Allow all (default)" },
  { cidrBlock: "::/0", description: "Allow all (default)" },
];

/**
 * The rule a service reads when nobody restricted it, and the write that opens
 * one again: Render's default, `0.0.0.0/0` "everywhere" (bex-api's
 * `core.ServiceDefaultAllowList`, w8/284). An EMPTY list is the opposite: it
 * blocks every public request.
 */
export const ALLOW_ALL_ENTRIES: IPAllowListEntryDraft[] = [
  { cidrBlock: "0.0.0.0/0", description: "everywhere" },
];

/**
 * Whether one rule admits every IPv4 source, judged as enforcement judges
 * it: a rule masks to its prefix, so a host-bit spelling of the IPv4
 * allow-all (`10.0.0.1/0`) opens the list exactly as `0.0.0.0/0` does.
 * bex-api's `core` predicates mask the same way.
 */
export function admitsAllIPv4Rule(cidrBlock: string): boolean {
  return parseIPv4Range(cidrBlock)?.bits === 0;
}

/** Whether `address` is an IPv6 address in canonical or `::`-compressed form. */
function isIPv6Address(address: string): boolean {
  const sides = address.split("::");
  if (sides.length > 2) return false;
  const groups = sides.flatMap((side) =>
    side === "" ? [] : side.split(":"),
  );
  if (groups.length === 0) return sides.length === 2;
  if (
    groups.some((group) => !/^[0-9a-fA-F]{1,4}$/.test(group)) ||
    (sides.length === 1 && groups.length !== 8) ||
    (sides.length === 2 && groups.length > 7)
  ) {
    return false;
  }
  return true;
}

/**
 * Whether one rule is an all-addresses range of either family, masked as
 * enforcement masks it: any IPv4 address with `/0`, and any IPv6 address
 * with `/0` (which masks to `::/0`). The IPv6 address may carry a
 * dotted-quad tail (`::ffff:192.0.2.1/0`), which bex-api's
 * `netip.ParsePrefix` accepts and masks to `::/0` exactly as the hex
 * spelling does, so the tail is read as its two hex groups here too.
 */
function isAllowAllCIDR(cidrBlock: string): boolean {
  if (parseIPv4Range(cidrBlock) !== null) return admitsAllIPv4Rule(cidrBlock);
  const trimmed = cidrBlock.trim();
  if (!trimmed.endsWith("/0")) return false;
  return isIPv6Address(withoutDottedTail(trimmed.slice(0, -2)));
}

/**
 * `address` with a dotted-quad IPv6 tail rewritten as two hex groups, or
 * `address` unchanged when it has none or the tail is not an IPv4 address
 * (which `isIPv6Address` then refuses, as `netip` refuses it).
 */
function withoutDottedTail(address: string): string {
  const dotted = /^(.*:)(\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})$/.exec(address);
  if (!dotted) return address;
  const quad = parseIPv4Address(dotted[2]);
  if (quad === null) return address;
  const hi = ((quad >>> 16) & 0xffff).toString(16);
  const lo = (quad & 0xffff).toString(16);
  return `${dotted[1]}${hi}:${lo}`;
}

/**
 * Whether a service's `entries` restrict nothing: every rule an all-addresses
 * range (`0.0.0.0/0` or `::/0`, masked as enforcement masks it), whatever its
 * description, and one of them admitting every IPv4 source. A service is
 * reached over IPv4 only, so `::/0` alone blocks every client. bex-api's
 * `core.RestrictsServiceInbound` draws the same line.
 */
export function isAllowAllRule(entries: IPAllowListEntryDraft[]) {
  return (
    entries.some((entry) => admitsAllIPv4Rule(entry.cidrBlock)) &&
    entries.every((entry) => isAllowAllCIDR(entry.cidrBlock))
  );
}

/**
 * An IPv4 range as Render's Networking view reads a rule: the base address
 * masked to its prefix, so `10.1.2.3/16` is `10.1.0.0/16`, the range the edge
 * matches. Render supports only IPv4 rules and its view skips any other entry
 * (its netmask library parses IPv4 alone); bex's service hosts publish no
 * AAAA record either, so an IPv6 range admits no client of theirs.
 */
interface IPv4Range {
  base: number;
  bits: number;
}

const IPV4_ADDRESS = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;

/** A dotted-quad IPv4 address as a 32-bit unsigned number, or null. */
function parseIPv4Address(text: string): number | null {
  const match = IPV4_ADDRESS.exec(text.trim());
  if (!match) return null;
  let value = 0;
  for (const part of match.slice(1)) {
    if (part.length > 1 && part.startsWith("0")) return null;
    const octet = Number(part);
    if (octet > 255) return null;
    value = value * 256 + octet;
  }
  return value;
}

function ipv4Mask(bits: number): number {
  return bits === 0 ? 0 : (0xffffffff << (32 - bits)) >>> 0;
}

function parseIPv4Range(cidr: string): IPv4Range | null {
  const [address, prefix, ...rest] = cidr.trim().split("/");
  // A zero-padded prefix length (`/08`, `/00`) is not a CIDR: bex-api's
  // `netip.ParsePrefix` refuses it on save, so the row matches no range
  // here either, as a half-typed draft row does.
  if (
    rest.length > 0 ||
    prefix === undefined ||
    !/^\d{1,2}$/.test(prefix) ||
    (prefix.length > 1 && prefix.startsWith("0"))
  ) {
    return null;
  }
  const bits = Number(prefix);
  const value = parseIPv4Address(address);
  if (value == null || bits > 32) return null;
  return { base: (value & ipv4Mask(bits)) >>> 0, bits };
}

function ipv4Ranges(entries: ReadonlyArray<IPAllowListEntryDraft>) {
  return entries.flatMap((entry) => {
    const range = parseIPv4Range(entry.cidrBlock);
    return range ? [range] : [];
  });
}

function rangeAdmits(range: IPv4Range, address: number) {
  return (address & ipv4Mask(range.bits)) >>> 0 === range.base;
}

function rangeContains(outer: IPv4Range, inner: IPv4Range) {
  return outer.bits <= inner.bits && rangeAdmits(outer, inner.base);
}

function formatIPv4Range({ base, bits }: IPv4Range) {
  return `${[base >>> 24, (base >>> 16) & 255, (base >>> 8) & 255, base & 255].join(".")}/${bits}`;
}

/**
 * The IPv4 ranges a source must fall in to pass every level of inbound IP
 * rules at once (Render: "an inbound IP must be allowed by each level's
 * rules"), as Render's Networking view counts them. Two CIDR ranges are
 * either disjoint or nested, so each pair across two levels leaves the
 * narrower range or nothing. An `undefined` level does not apply (a resource
 * outside any environment); an empty one allows nothing.
 */
export function inboundRangesAllowedByEveryLevel(
  levels: ReadonlyArray<ReadonlyArray<IPAllowListEntryDraft> | undefined>,
): string[] {
  const present = levels.filter((level) => level !== undefined);
  if (present.length === 0) return [];
  const [first, ...rest] = present.map(ipv4Ranges);
  const survivors = rest.reduce(
    (allowed, level) =>
      allowed.flatMap((a) =>
        level.flatMap((b) =>
          rangeContains(a, b) ? [b] : rangeContains(b, a) ? [a] : [],
        ),
      ),
    first,
  );
  return [...new Set(survivors.map(formatIPv4Range))];
}

/** A level of inbound IP rules above a resource's own (Render's "Affected by:"). */
export type InboundIPLevel = "workspace" | "environment";

/**
 * What Render's Validate IP address field says about `address`: nothing typed
 * yet, not an IPv4 address, allowed by every level, or refused, naming the
 * first level that refuses it (workspace, then environment, then the
 * resource's own rules, which the caller passes as the editor's draft).
 */
export type InboundAddressCheck =
  | { state: "empty" }
  | { state: "invalid" }
  | { state: "allowed" }
  | { state: "refused"; level: InboundIPLevel | "own" };

export function checkInboundAddress(
  address: string,
  levels: {
    workspace?: ReadonlyArray<IPAllowListEntryDraft>;
    environment?: ReadonlyArray<IPAllowListEntryDraft>;
    own: ReadonlyArray<IPAllowListEntryDraft>;
  },
): InboundAddressCheck {
  if (address.trim() === "") return { state: "empty" };
  const value = parseIPv4Address(address);
  if (value == null) return { state: "invalid" };
  const refuses = (entries: ReadonlyArray<IPAllowListEntryDraft> | undefined) =>
    entries !== undefined &&
    !ipv4Ranges(entries).some((range) => rangeAdmits(range, value));
  if (refuses(levels.workspace))
    return { state: "refused", level: "workspace" };
  if (refuses(levels.environment)) {
    return { state: "refused", level: "environment" };
  }
  if (refuses(levels.own)) return { state: "refused", level: "own" };
  return { state: "allowed" };
}

/**
 * Returns `text` trimmed when it is a canonical dotted-quad IPv4 address, else
 * null. Used by the inbound IP rules editors' "Use my IP address" lookup
 * (w4/759): an IPv6 address or an error page is ignored, matching Render.
 */
export function parseViewerIPv4(text: string): string | null {
  const trimmed = text.trim();
  return parseIPv4Address(trimmed) !== null ? trimmed : null;
}

/**
 * Render's default description when "Use my IP address" fills a rule row
 * (w4/759): `name (email)` when both are present, otherwise the email alone
 * (or the name if no email is on the session).
 */
export function formatViewerIPDescription(traits?: {
  name?: string | null;
  email?: string | null;
}): string {
  const name = traits?.name?.trim();
  const email = traits?.email?.trim();
  if (name && email) return `${name} (${email})`;
  return email || name || "";
}

/**
 * Whether any rule in `entries` already starts with the exact IPv4 `address`
 * (`203.0.113.4/32`, `203.0.113.4/24`, or `203.0.113.4` mid-edit), without
 * falsely matching another address that shares a digit prefix (`203.0.113.42/32`).
 */
export function ipAllowListHasAddress(
  entries: ReadonlyArray<IPAllowListEntryDraft>,
  address: string,
): boolean {
  const prefix = `${address}/`;
  return entries.some((entry) => {
    const cidr = entry.cidrBlock.trim();
    return cidr === address || cidr.startsWith(prefix);
  });
}
