import { classifyRefusal, type RefusalKind } from "@/common/lib/graphql-error";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";

/**
 * Classifies a failed env-var, secret-file or env-group read: the secret store
 * not wired, an authorization denial, or anything else. A protected
 * environment's refusal of a non-Admin is a denial too (w8/193, coded since
 * w4/m594).
 */
export function classifySecretStoreError(error: unknown): RefusalKind | null {
  if (isAdminOnlyRefusal(error)) return "forbidden";
  return classifyRefusal(error, "SECRETS_UNAVAILABLE");
}

/**
 * The plaintext a reveal read back. An answer that carries none is a failed
 * read, never an empty value, which a row would show and copy as one (w1/255).
 */
export function revealedValue(value: string | null | undefined): string {
  if (value == null) throw new Error("the read returned no value");
  return value;
}
