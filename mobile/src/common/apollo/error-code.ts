import { CombinedGraphQLErrors } from "@apollo/client/errors";

/**
 * A GraphQL error's code from its extensions: the string bex-api writes under
 * `errorCode` (Render's field), else a string `code`. bex-api's `code` turns
 * into the error's HTTP status, a number, as Render's is (w2/m879), so a
 * classifier reads the code from here and each refusal keeps the outcome its
 * string code decides today.
 */
export function errorCodeOf(record: Record<string, unknown>): string | null {
  for (const key of ["errorCode", "code"]) {
    const code = record[key];
    if (typeof code === "string") return code;
  }
  return null;
}

const hasCode = (error: unknown, ...codes: string[]): boolean =>
  CombinedGraphQLErrors.is(error) &&
  error.errors.some(({ extensions }) =>
    codes.includes(errorCodeOf(extensions ?? {}) ?? ""),
  );

/**
 * The server's own answer that the caller has no such item, not an outage. An
 * id from a workspace the caller is not in, and a session that does not exist,
 * read as FORBIDDEN.
 */
export function isUnavailableItemError(error: unknown): boolean {
  return hasCode(error, "NOT_FOUND", "FORBIDDEN");
}

/**
 * The server's own refusal of the caller. A missing token scope and a sign-in
 * that the workspace does not accept have codes of their own.
 */
export function isForbiddenError(error: unknown): boolean {
  return hasCode(error, "FORBIDDEN");
}
