import {
  compareNullable,
  compareText,
  parseTimestamp,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import type { DatabaseCredentialView } from "@/features/databases/types";

/** The columns Render's credentials table sorts by: all but the password. */
export type CredentialSortKey = "username" | "openConnections" | "createdAt";

/** Render's first order (w6/470): newest first, so a new default leads. */
export const DEFAULT_CREDENTIAL_SORT: SortState<CredentialSortKey> = {
  key: "createdAt",
  direction: "descending",
};

/** The rows in Render's DataTable order: an unknown value sorts last either
 *  way, and equal ones by username. */
export function sortCredentials(
  rows: readonly DatabaseCredentialView[],
  { key, direction }: SortState<CredentialSortKey>,
): DatabaseCredentialView[] {
  const compare = (a: DatabaseCredentialView, b: DatabaseCredentialView) => {
    switch (key) {
      case "username":
        return compareNullable(a.username, b.username, direction, compareText);
      case "openConnections":
        return compareNullable(
          a.openConnections ?? null,
          b.openConnections ?? null,
          direction,
          (l, r) => l - r,
        );
      case "createdAt":
        return compareNullable(
          parseTimestamp(a.createdAt),
          parseTimestamp(b.createdAt),
          direction,
          (l, r) => l - r,
        );
    }
  };
  return [...rows].sort(
    (a, b) => compare(a, b) || compareText(a.username, b.username),
  );
}
