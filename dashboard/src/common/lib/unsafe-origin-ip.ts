/**
 * The one dashboard classifier for a literal IP a form would dial or point
 * at: lego/types/netutil/ssrf.go `UnsafeOriginIP` for canonical IPv4 and
 * IPv6 spellings (no leading zeros, no legacy short forms — the server
 * refuses those spellings itself, and a URL parser has already folded the
 * ones it accepts). bex-api stays the judge; the forms that import this
 * (the static-site rewrite check, the webhook destination notice, the
 * Docker image field's IPv4 half) only say "no" earlier, in the field.
 * When the Go list changes, this file changes once, with it.
 */

// IPv4 prefixes UnsafeOriginIP refuses: the net.IP predicates (loopback,
// private, link-local, multicast, unspecified) and its special-purpose list.
const UNSAFE_IPV4: ReadonlyArray<readonly [number, number]> = [
  [0x00000000, 8], // 0.0.0.0/8 "this network"
  [0x0a000000, 8], // 10.0.0.0/8
  [0x64400000, 10], // 100.64.0.0/10 CGNAT
  [0x7f000000, 8], // 127.0.0.0/8 loopback
  [0xa9fe0000, 16], // 169.254.0.0/16 link-local
  [0xac100000, 12], // 172.16.0.0/12
  [0xc0000000, 24], // 192.0.0.0/24
  [0xc0000200, 24], // 192.0.2.0/24 TEST-NET-1
  [0xc0586300, 24], // 192.88.99.0/24 6to4 relay
  [0xc0a80000, 16], // 192.168.0.0/16
  [0xc6120000, 15], // 198.18.0.0/15 benchmarking
  [0xc6336400, 24], // 198.51.100.0/24 TEST-NET-2
  [0xcb007100, 24], // 203.0.113.0/24 TEST-NET-3
  [0xe0000000, 4], // 224.0.0.0/4 multicast
  [0xf0000000, 4], // 240.0.0.0/4 reserved
];

export function parseCanonicalIPv4(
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

export function isUnsafeIPv4Parts(parts: readonly number[]): boolean {
  const value =
    (((parts[0] << 24) | (parts[1] << 16) | (parts[2] << 8) | parts[3]) >>>
      0);
  return UNSAFE_IPV4.some(([base, bits]) => {
    const shift = 32 - bits;
    return value >>> shift === base >>> shift;
  });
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

/** Eight 16-bit groups of a canonical IPv6 literal, or null. */
export function parseCanonicalIPv6(raw: string): number[] | null {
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

export function isUnsafeIPv6(groups: readonly number[]): boolean {
  const [a, b, c, d, e, f, g, h] = groups;
  const zeros = (...xs: number[]) => xs.every((x) => x === 0);
  if (zeros(a, b, c, d, e, f)) return true; // ::/96, with :: and ::1
  if (zeros(a, b, c, d, f) && e === 0xffff) return true; // ::ffff:0:0:0/96 SIIT
  if ((a & 0xffc0) === 0xfe80) return true; // fe80::/10 link-local
  if ((a & 0xffc0) === 0xfec0) return true; // fec0::/10 site-local
  if ((a & 0xfe00) === 0xfc00) return true; // fc00::/7 unique local
  if ((a & 0xff00) === 0xff00) return true; // ff00::/8 multicast
  if (a === 0x64 && b === 0xff9b && zeros(c, d, e, f)) return true; // 64:ff9b::/96 NAT64
  if (a === 0x64 && b === 0xff9b && c === 1) return true; // 64:ff9b:1::/48 local-use NAT64
  if (a === 0x100 && zeros(b, c, d)) return true; // 100::/64 discard-only
  if (a === 0x2001 && b === 0) return true; // 2001::/32 Teredo
  if (a === 0x2001 && b === 2 && c === 0) return true; // 2001:2::/48 benchmarking
  if (a === 0x2001 && b === 0xdb8) return true; // documentation
  if (a === 0x3fff && b < 0x1000) return true; // 3fff::/20 documentation
  if (a === 0x5f00) return true; // 5f00::/16 SRv6
  if (a === 0x2002) return true; // 6to4
  // An IPv4-mapped answer is judged as the IPv4 address it carries.
  if (zeros(a, b, c, d, e) && f === 0xffff) {
    return isUnsafeIPv4Parts([g >> 8, g & 0xff, h >> 8, h & 0xff]);
  }
  return false;
}
