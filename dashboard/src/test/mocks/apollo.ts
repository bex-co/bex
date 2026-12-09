import { CombinedGraphQLErrors } from "@apollo/client/errors";

/**
 * Mock types and utilities for Apollo Client hooks in tests.
 * These helpers provide type-safe mock values without using `any`.
 */

/**
 * Mock return type for useQuery hook.
 * This provides a properly typed alternative to using `as any` in tests.
 * Based on Apollo Client v4's useQuery.Base.Result interface.
 */
export interface MockQueryResult<TData> {
  data: TData | undefined;
  loading: boolean;
  error: Error | undefined;
  called?: boolean;
  previousData?: TData;
  networkStatus?: number;
}

/**
 * Creates a mock useQuery result for loading state
 */
export function createLoadingQueryResult<TData>(): MockQueryResult<TData> {
  return {
    data: undefined,
    loading: true,
    error: undefined,
  };
}

/**
 * Creates a mock useQuery result for error state
 */
export function createErrorQueryResult<TData>(
  message: string,
): MockQueryResult<TData> {
  return {
    data: undefined,
    loading: false,
    error: new Error(message),
  };
}

/**
 * Creates a mock useQuery result for success state
 */
export function createSuccessQueryResult<TData>(
  data: TData,
): MockQueryResult<TData> {
  return {
    data,
    loading: false,
    error: undefined,
  };
}

/**
 * The HTTP status bex-api answers under a coded GraphQL error's `code` (w2/m879,
 * `core.ErrorStatus`), as Render's does. The dashboard never reads it; it is
 * here so every test built on `codedGraphQLError` proves the dashboard reads
 * the code from `errorCode` and not from `code`.
 */
function refusalStatus(code: string): number {
  if (code === "FORBIDDEN") return 403;
  if (code === "NOT_FOUND" || code.endsWith("_NOT_FOUND")) return 404;
  if (code === "CONFLICT") return 409;
  if (["rate_limited", "RATE_LIMITED", "AUTH_OVERLOADED"].includes(code)) {
    return 429;
  }
  if (code === "INTERNAL") return 500;
  return 400;
}

/**
 * A bex-api refusal as Apollo surfaces it: one GraphQL error carrying code
 * under `errorCode` and its HTTP status under `code`, with any params flattened
 * into its extensions as the server does. Its default message is copy the
 * server never sends, so a test built on it proves the dashboard decides by the
 * code and not by the wording.
 */
export function codedGraphQLError(
  code: string,
  params: Record<string, unknown> = {},
  message = "reworded by the server",
): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({
    errors: [
      {
        message,
        extensions: { ...params, code: refusalStatus(code), errorCode: code },
      },
    ],
  });
}

/**
 * A GraphQL error with no code, as bex-api answered its refusals before they
 * carried codes. A decision that still matched the wording would take it, so
 * it is the negative case for a decision made by code.
 */
export function uncodedGraphQLError(message: string): CombinedGraphQLErrors {
  return new CombinedGraphQLErrors({ errors: [{ message }] });
}
