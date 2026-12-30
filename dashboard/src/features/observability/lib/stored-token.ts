/**
 * What a save with the token field left blank does to the token bex-api holds
 * (ADR129 D4): keeps it while the endpoint stays the same, removes it once the
 * endpoint differs. Null when none is stored, or when the token typed for a new
 * endpoint replaces it.
 */
export type StoredTokenFate = "kept" | "removed" | null;

export function storedTokenFate({
  hasToken,
  sameEndpoint,
  token,
}: {
  hasToken: boolean;
  /** Whether the endpoint, trimmed as bex-api trims it, is the stored one. */
  sameEndpoint: boolean;
  /** The token field's text. */
  token: string;
}): StoredTokenFate {
  if (!hasToken) return null;
  if (sameEndpoint) return "kept";
  return token.trim() === "" ? "removed" : null;
}

/** The locale key of each fate's sentence, shown under the token field. */
export const STORED_TOKEN_HELP = {
  kept: "observability.fieldTokenKeep",
  removed: "observability.fieldTokenWillDrop",
} as const;
