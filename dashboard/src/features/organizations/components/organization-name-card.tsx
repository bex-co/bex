import { Card, CardContent } from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { isValidLabel } from "@/common/lib/utils/resource-label";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { useRenameOrganization } from "@/features/organizations/hooks/use-rename-organization";
import { OrganizationNameCardHeader } from "@/features/organizations/components/organization-settings-frame";

/**
 * Org Settings → name (ADR115: an Owner renames the org, `ChangeOrgNameEvent`).
 * Everyone in the org reads it here; only an Owner may change it.
 *
 * Render's `RowInput` (w22/162): the saved name, read-only until Edit, then
 * Cancel and Save changes.
 */
export function OrganizationNameCard({
  organizationId,
  name,
  canRename,
}: {
  organizationId: string;
  name: string;
  canRename: boolean;
}) {
  const { t } = useTranslations();
  const { rename, saving } = useRenameOrganization(organizationId);

  return (
    <Card>
      <OrganizationNameCardHeader />
      <CardContent className="space-y-2">
        <EditableFieldRow
          label={t("organizations.fieldName")}
          value={name}
          editLabel={t("organizations.nameEdit")}
          busy={saving}
          disabled={!canRename}
          validate={(draft) =>
            isValidLabel(draft) ? null : t("common.labelInvalid")
          }
          onSave={rename}
        />
        {canRename ? null : (
          <p className="text-xs text-muted-foreground">
            {t("organizations.nameOwnerOnly")}
          </p>
        )}
      </CardContent>
    </Card>
  );
}
