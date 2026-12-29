import { isValidDnsLabel } from "@/common/lib/utils/dns-label";
import { hex, sha256Bytes } from "@/common/lib/utils/sha256";

// The resource name bex-api derives from a free-form service name on create
// (w5/m153), the same mapping a Blueprint name gets: blueprintResourceSlug in
// lego/backend/internal/apps/blueprint_names.go. Keep the two in step.

const MAX_RESOURCE_NAME_LENGTH = 30;
const HASH_LENGTH = 6;

const LETTERS = "abcdefghijklmnopqrstuvwxyz";
const ALPHABET = `${LETTERS}0123456789`;

/** Lowercases one code point the way Go's unicode.ToLower does — JS's full
 *  case mapping turns U+0130 into "i" plus a combining dot. */
function lowerCodePoint(c: string): string {
  return c === "\u0130" ? "i" : c.toLowerCase();
}

/** The slug before any length cap: accents fold onto their base letters
 *  (NFKD, combining marks dropped), runs of non-[a-z0-9] collapse to one
 *  hyphen, trimmed at both ends; "" when nothing is left. */
export function uncappedSlug(name: string): string {
  let slug = "";
  let dash = false;
  const folded = [...name]
    .map(lowerCodePoint)
    .join("")
    .normalize("NFKD")
    .replace(/\p{M}/gu, "");
  for (const c of folded) {
    if ((c >= "a" && c <= "z") || (c >= "0" && c <= "9")) {
      slug += c;
      dash = false;
    } else if (!dash && slug.length > 0) {
      slug += "-";
      dash = true;
    }
  }
  return slug.replace(/-+$/, "");
}

/**
 * The derived resource name when it needs no hash, synchronously; `null` when
 * the slug is empty or longer than 30 characters and so takes one from the
 * name's sha256 (use {@link resourceSlug}).
 *
 * A valid label is kept only when it has no hyphen run: the resource name is
 * the platform hostname's label, and a label with `--` never routed in
 * production (backend `slugKeepsName`, w8/230), so bex slugifies `my--app` to
 * `my-app` like any other free-form name.
 */
export function shortResourceSlug(name: string): string | null {
  if (isValidDnsLabel(name) && !name.includes("--")) return name;
  const slug = uncappedSlug(name);
  return slug === "" || slug.length > MAX_RESOURCE_NAME_LENGTH ? null : slug;
}

/** The resource name bex-api derives from `name`. */
export async function resourceSlug(name: string): Promise<string> {
  const short = shortResourceSlug(name);
  if (short !== null) return short;
  const bytes = await sha256Bytes(name);
  const slug = uncappedSlug(name);
  // Nothing in a-z or 0-9 left: ten characters drawn from the name, so two
  // different ones stay distinct (anonymousSlug, w6/465).
  if (slug === "") {
    return (
      LETTERS[bytes[0] % LETTERS.length] +
      bytes
        .slice(1, 10)
        .map((b) => ALPHABET[b % ALPHABET.length])
        .join("")
    );
  }
  const head = slug
    .slice(0, MAX_RESOURCE_NAME_LENGTH - HASH_LENGTH - 1)
    .replace(/-+$/, "");
  return `${head}-${hex(bytes).slice(0, HASH_LENGTH)}`;
}
