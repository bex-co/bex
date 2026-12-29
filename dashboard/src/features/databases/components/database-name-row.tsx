import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { isValidLabel } from "@/common/lib/utils/resource-label";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { typedNameField } from "@/features/services/lib/typed-name-field";
import { useRenameDatabase } from "@/features/databases/hooks/use-rename-database";
import type { DatabaseDetailView } from "@/features/databases/types";

export interface DatabaseNameRowProps {
  database: DatabaseDetailView;
  onRenamed: () => void;
}

/**
 * The database's editable display name, rendered with the shared edit-in-place
 * row (w5/m55) — a visibly disabled input + pencil that swaps for Cancel /
 * "Save changes", matching the services Settings page and Render's Postgres
 * General section. The database ID and connection details never change on
 * rename, so the row leads the read-only Details card rather than owning a card.
 *
 * A read replica's Name is Render's for a replica (w6/m1160): renamed by its
 * own id, which a rename keeps, under Render's helper, with the same
 * permission as a primary's; a taken name is said under the field, as
 * Render's field says it, and the save re-reads its Postgres.
 */
export function DatabaseNameRow({ database, onRenamed }: DatabaseNameRowProps) {
  const { t } = useTranslations();
  const primaryId = database.primaryPostgresId ?? null;
  const { rename, busy, error, clearError } = useRenameDatabase({ primaryId });
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");

  return (
    <EditableFieldRow
      label={t("databases.fieldName")}
      hint={t(
        primaryId
          ? "databases.replicaNameDescription"
          : "databases.nameDescription",
      )}
      value={database.name}
      editLabel={t("databases.nameEdit")}
      busy={busy}
      disabled={createDenied}
      disabledReason={createReason}
      // A read replica's name keeps the label rule.
      {...(primaryId
        ? {
            validate: (draft: string) =>
              isValidLabel(draft) ? null : t("databases.nameInvalid"),
          }
        : typedNameField(t))}
      saveError={error}
      // Typing, or closing the field, clears a refusal.
      onDraftChange={clearError}
      onSave={async (value) => {
        const ok = await rename(database.id, value);
        if (ok) onRenamed();
        return ok;
      }}
    />
  );
}
