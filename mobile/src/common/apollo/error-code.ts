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
