import {
  compareNullable,
  compareText,
  parseTimestamp,
  tieBreak,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import { registryLabel } from "@/features/registry-credentials/lib/registries";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

/** The columns Render's Container Registry Credentials table sorts by. */
export type RegistryCredentialSortKey =
  "name" | "registry" | "createdByEmail" | "createdAt" | "updatedAt";

/** Render's first order (w1/222): the most recently updated credential first. */
export const DEFAULT_REGISTRY_CREDENTIAL_SORT: SortState<RegistryCredentialSortKey> =
  {
    key: "updatedAt",
    direction: "descending",
  };

/** The rows in Render's DataTable order: a missing value sorts last either way. */
export function sortRegistryCredentials(
  rows: readonly RegistryCredentialView[],
  sort: SortState<RegistryCredentialSortKey>,
): RegistryCredentialView[] {
  const text = (value: string | null) => value || null;
  return [...rows].sort((a, b) => {
    let diff: number;
    switch (sort.key) {
      case "name":
        diff = compareNullable(a.name, b.name, sort.direction, compareText);
        break;
      case "registry":
        diff = compareNullable(
          text(registryLabel(a)),
          text(registryLabel(b)),
          sort.direction,
          compareText,
        );
        break;
      case "createdByEmail":
        diff = compareNullable(
          text(a.createdByEmail),
          text(b.createdByEmail),
          sort.direction,
          compareText,
        );
        break;
      case "createdAt":
      case "updatedAt":
        diff = compareNullable(
          parseTimestamp(a[sort.key]),
          parseTimestamp(b[sort.key]),
          sort.direction,
          (l, r) => l - r,
        );
        break;
    }
    return diff !== 0 ? diff : tieBreak(a, b);
  });
}
