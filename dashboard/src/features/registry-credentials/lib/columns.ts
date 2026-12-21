import type { RegistryCredentialSortKey } from "@/features/registry-credentials/lib/sort";

/**
 * Render's Container Registry Credentials columns (w1/222), in its order:
 * Name, Registry, Created by, Created, Updated, then the overflow menu. The
 * table lays out fixed. bex's settings column is narrower than Render's, so
 * Created by keeps Render's 180 px (w1/m756) and the rest give way: Registry
 * 120 (Render's 150; beside its icon "Google Artifact" is cut short, w4/857,
 * since 144 px would leave Name too narrow for its header at 1,280), Created
 * and Updated 96 each (their longest label, "Aktualisiert" or "Обновлено",
 * whole; Render's 120), and Name takes what is left, 162 px of the card's 702
 * at a 1,440 px window (Render's 160) and 114 of 654 at 1,280, cutting a long
 * name short instead of wrapping it.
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

type RegistryCredentialColumn =
  (typeof REGISTRY_CREDENTIAL_COLUMNS)[number];

export type FieldKey = Exclude<RegistryCredentialSortKey, "name">;

export type FieldColumn = Extract<RegistryCredentialColumn, { key: FieldKey }>;

/**
 * The columns a viewer sees: Render leaves Created by out of a personal
 * workspace, where its owner is the one reading the list (its
 * WorkspaceSettings chunk's `hideCreatedByColumn`, w4/857).
 */
export function visibleColumns(
  showCreatedBy: boolean,
): readonly RegistryCredentialColumn[] {
  return showCreatedBy
    ? REGISTRY_CREDENTIAL_COLUMNS
    : REGISTRY_CREDENTIAL_COLUMNS.filter(
        (column) => column.key !== "createdByEmail",
      );
}

/** The columns after Name, which the table and the stacked list both draw. */
export function fieldColumns(
  columns: readonly RegistryCredentialColumn[],
): readonly FieldColumn[] {
  return columns.filter(
    (column): column is FieldColumn => column.key !== "name",
  );
}
