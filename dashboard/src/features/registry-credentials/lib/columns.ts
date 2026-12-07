import type { RegistryCredentialSortKey } from "@/features/registry-credentials/lib/sort";

/**
 * Render's Container Registry Credentials columns (w1/222), in its order:
 * Name, Registry, Created by, Created, Updated, then the overflow menu. The
 * table lays out fixed. bex's settings column is narrower than Render's, so
 * Created by keeps Render's 180 px (w1/m756) and the rest give way: Registry
 * 120 ("Google Artifact" whole, Render's 150), Created and Updated 96 each
 * (their longest label, "Aktualisiert" or "Обновлено", whole; Render's 120),
 * and Name takes what is left, 162 px of the card's 702 at a 1,440 px window
 * (Render's 160) and 114 of 654 at 1,280, cutting a long name short instead
 * of wrapping it.
 */
export const REGISTRY_CREDENTIAL_COLUMNS = [
  { key: "name", label: "registryCredentials.colName", width: undefined },
  { key: "registry", label: "registryCredentials.colRegistry", width: "w-30" },
  {
    key: "createdByEmail",
    label: "registryCredentials.colCreatedBy",
    width: "w-[180px]",
  },
  { key: "createdAt", label: "registryCredentials.colCreated", width: "w-24" },
  { key: "updatedAt", label: "registryCredentials.colUpdated", width: "w-24" },
] as const satisfies readonly {
  key: RegistryCredentialSortKey;
  label: string;
  width?: string;
}[];

export type FieldKey = Exclude<RegistryCredentialSortKey, "name">;

/** The columns after Name, which the table and the stacked list both draw. */
export const FIELD_COLUMNS = REGISTRY_CREDENTIAL_COLUMNS.filter(
  (column): column is Extract<typeof column, { key: FieldKey }> =>
    column.key !== "name",
);
