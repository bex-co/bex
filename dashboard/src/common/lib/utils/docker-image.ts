// The Docker image rules bex-api enforces (lego/backend/internal/store
// ValidateImage), checked in the field before submit (w4/406): the reference
// grammar, the 512-byte cap, and no localhost or private/link-local registry
// host. The public/trusted-registry decision stays with the server, which
// resolves (or refuses) the registry itself.

export type DockerImageProblem = "malformed" | "tooLong" | "privateHost";

const MAX_IMAGE_BYTES = 512;

// distribution/reference grammar: a lowercase path of components, an optional
// registry domain, an optional tag, an optional digest.
// A separator is never empty: `-*` could match nothing, so a run of letters
// split between the two quantifiers in exponentially many ways, and a
// 30-character name that then failed to match froze the tab.
const NAME_COMPONENT = String.raw`[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`;
const DOMAIN_COMPONENT = String.raw`[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?`;
const DOMAIN = String.raw`(?:${DOMAIN_COMPONENT}(?:\.${DOMAIN_COMPONENT})*(?::[0-9]+)?|\[[0-9a-fA-F:.]+\](?::[0-9]+)?)`;
const TAG = String.raw`[\w][\w.-]{0,127}`;
const DIGEST = String.raw`[a-z0-9]+(?:[+._-][a-z0-9]+)*:[0-9a-f]{32,}`;
const IMAGE_REF_RE = new RegExp(
  String.raw`^(?:(${DOMAIN})/)?(${NAME_COMPONENT}(?:/${NAME_COMPONENT})*)(?::(${TAG}))?(?:@(${DIGEST}))?$`,
);

// Non-public IPv4 ranges (netutil.UnsafeOriginIP): loopback, RFC1918,
// link-local, CGNAT, the special-purpose registries, multicast, reserved.
const UNSAFE_IPV4: ReadonlyArray<readonly [number, number]> = [
  [0x00000000, 8], // 0.0.0.0/8 "this network"
  [0x0a000000, 8], // 10.0.0.0/8
  [0x64400000, 10], // 100.64.0.0/10 CGNAT
  [0x7f000000, 8], // 127.0.0.0/8 loopback
  [0xa9fe0000, 16], // 169.254.0.0/16 link-local
  [0xac100000, 12], // 172.16.0.0/12
  [0xc0000000, 24], // 192.0.0.0/24
  [0xc0000200, 24], // 192.0.2.0/24 TEST-NET-1
  [0xc0a80000, 16], // 192.168.0.0/16
  [0xc6120000, 15], // 198.18.0.0/15 benchmarking
  [0xc6336400, 24], // 198.51.100.0/24 TEST-NET-2
  [0xcb007100, 24], // 203.0.113.0/24 TEST-NET-3
  [0xe0000000, 4], // 224.0.0.0/4 multicast
  [0xf0000000, 4], // 240.0.0.0/4 reserved
];

function ipv4Value(host: string): number | null {
  const parts = host.split(".");
  if (parts.length !== 4) return null;
  let value = 0;
  for (const part of parts) {
    if (!/^(0|[1-9][0-9]{0,2})$/.test(part)) return null;
    const octet = Number(part);
    if (octet > 255) return null;
    value = value * 256 + octet;
  }
  return value;
}

function unsafeIPv4(host: string): boolean {
  const value = ipv4Value(host);
  if (value === null) return false;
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
      const v4 = ipv4Value(token);
      if (v4 === null) return null;
      groups.push((v4 >>> 16) & 0xffff, v4 & 0xffff);
      continue;
    }
    if (!/^[0-9a-f]{1,4}$/i.test(token)) return null;
    groups.push(Number.parseInt(token, 16));
  }
  return groups;
}

function parseIPv6(host: string): number[] | null {
  const halves = host.split("::");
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

// netutil.UnsafeOriginIP for a bracketed IPv6 host, as
// static-rule-validation.ts mirrors it for rewrite destinations: the
// unspecified and loopback addresses, unique-local, link-local and
// multicast, the IPv4-mapped range judged by the address it embeds, and
// the special-purpose prefixes (NAT64, discard-only, Teredo,
// documentation, 6to4) whose embedded or unroutable target the server
// refuses wholesale. A host the parser cannot read is the grammar's
// problem, not this check's.
function unsafeIPv6(host: string): boolean {
  const g = parseIPv6(host);
  if (g === null) return false;
  const zero0to4 =
    g[0] === 0 && g[1] === 0 && g[2] === 0 && g[3] === 0 && g[4] === 0;
  if (zero0to4 && g[5] === 0 && g[6] === 0 && (g[7] === 0 || g[7] === 1)) {
    return true;
  }
  if (zero0to4 && g[5] === 0xffff) {
    return unsafeIPv4(
      `${g[6] >> 8}.${g[6] & 0xff}.${g[7] >> 8}.${g[7] & 0xff}`,
    );
  }
  if ((g[0] & 0xfe00) === 0xfc00) return true; // fc00::/7 unique-local
  if ((g[0] & 0xffc0) === 0xfe80) return true; // fe80::/10 link-local
  if ((g[0] & 0xff00) === 0xff00) return true; // ff00::/8 multicast
  if (
    g[0] === 0x0064 &&
    g[1] === 0xff9b &&
    g[2] === 0 &&
    g[3] === 0 &&
    g[4] === 0 &&
    g[5] === 0
  ) {
    return true; // 64:ff9b::/96 NAT64
  }
  if (g[0] === 0x0100 && g[1] === 0 && g[2] === 0 && g[3] === 0) return true; // 100::/64 discard
  if (g[0] === 0x2001 && (g[1] === 0 || g[1] === 0x0db8)) return true; // Teredo, documentation
  if (g[0] === 0x2002) return true; // 2002::/16 6to4
  return false;
}

function unsafeRegistryHost(ref: string): boolean {
  const first = ref.split("/", 1)[0];
  // The first segment is a registry host only when it names one (a dot, a
  // port, localhost, or an IP literal); otherwise it is a Docker Hub path.
  const bracketed = first.startsWith("[");
  const isHost =
    bracketed ||
    first.includes(".") ||
    first.includes(":") ||
    first.toLowerCase() === "localhost";
  if (!isHost) return false;
  if (bracketed) {
    const host = first.slice(1, first.indexOf("]"));
    return unsafeIPv6(host) || unsafeIPv4(host);
  }
  const host = first.split(":", 1)[0].toLowerCase();
  if (host === "localhost") return true;
  return unsafeIPv4(host) || unsafeIPv6(host);
}

// The digest algorithms the server registers (crypto/sha256 and crypto/sha512
// in store/image.go) and the hex length each requires: the reference grammar
// takes any 32 or more hex digits, and the server's digest.Parse then refuses
// an unknown algorithm or a length that does not match.
const DIGEST_HEX_LENGTH: Readonly<Record<string, number>> = {
  sha256: 64,
  sha384: 96,
  sha512: 128,
};

function malformedDigest(digest: string | undefined): boolean {
  if (digest === undefined) return false;
  const [algorithm, hex] = digest.split(":");
  return DIGEST_HEX_LENGTH[algorithm] !== hex.length;
}

/**
 * The problem with a Docker image reference, or null when the field may
 * submit it. An empty value is not a problem here: the form's required check
 * owns that state, as it does for the name.
 */
export function dockerImageProblem(raw: string): DockerImageProblem | null {
  const value = raw.trim();
  if (value === "") return null;
  if (new TextEncoder().encode(value).length > MAX_IMAGE_BYTES)
    return "tooLong";
  const ref = IMAGE_REF_RE.exec(value);
  if (!ref || malformedDigest(ref[4])) return "malformed";
  if (unsafeRegistryHost(value)) return "privateHost";
  return null;
}

export function isValidDockerImageRef(raw: string): boolean {
  return raw.trim() !== "" && dockerImageProblem(raw) === null;
}

// Render's patterns as its bundle writes them: case-sensitive, and the Docker
// Hub host's dots unescaped.
const PASTED_PREFIXES = [/^https?:\/\//, /^docker pull/];
const DOCKER_HUB_PAGE = /^(registry.)?hub.docker.com\//;

/**
 * Render's rewrite of the image field's value on each change and paste
 * (w1/233; docs/render-artifacts/new-service-wizard.md § The image check): a
 * leading `http://`, `https://` or `docker pull` is dropped, and a Docker Hub
 * page left after that becomes the image its path names (`_/nginx` is
 * `library/nginx`, a fourth segment the tag). Null for a value with no such
 * prefix; the field keeps its value when this is null or empty.
 */
export function rewriteImageInput(raw: string): string | null {
  const value = raw.trim();
  const prefix = PASTED_PREFIXES.find((re) => re.test(value));
  if (!prefix) return null;
  const rest = value.replace(prefix, "").trim();
  if (!DOCKER_HUB_PAGE.test(rest)) return rest;
  const [first, owner, name, tag] = rest
    .replace(DOCKER_HUB_PAGE, "")
    .split("/");
  const image =
    first === "_"
      ? `library/${owner}`
      : !owner && !name
        ? ""
        : `${owner}/${name ?? ""}`;
  return tag ? `${image}:${tag}` : image;
}

/** A reference's parts, each held to the grammar above. */
export interface DockerImageRef {
  /** The registry host, lowercased; `docker.io` for a name with none. */
  host: string;
  /** The repository's path components, as written. */
  path: string[];
  tag: string | null;
  digest: string | null;
}

/**
 * A reference split as Docker splits it (distribution/reference
 * `splitDockerDomain`): the first segment is the registry only when it names
 * a host (a dot, a port or IP literal's colon, localhost, or a capital
 * letter), so `acme/web` is Docker Hub's. Null for anything the grammar
 * refuses.
 */
export function parseDockerImageRef(raw: string): DockerImageRef | null {
  const ref = IMAGE_REF_RE.exec(raw.trim());
  if (!ref || malformedDigest(ref[4])) return null;
  const [, domain, name, tag, digest] = ref;
  const named =
    domain !== undefined && (domain === "localhost" || /[.:A-Z]/.test(domain));
  const path = name.split("/");
  return {
    host: named ? domain.toLowerCase() : "docker.io",
    path: domain !== undefined && !named ? [domain, ...path] : path,
    tag: tag ?? null,
    digest: digest ?? null,
  };
}

const DIGEST_RE = new RegExp(String.raw`^${DIGEST}$`);

/** Whether a value is a digest the server would accept: an algorithm it
 *  registers, with that algorithm's number of hex digits. */
export function isImageDigest(value: string): boolean {
  return DIGEST_RE.test(value) && !malformedDigest(value);
}
