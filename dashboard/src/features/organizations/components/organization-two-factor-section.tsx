import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { LoginRequirementPreconditionDialog } from "@/features/workspaces/components/login-requirement-precondition-dialog";
import { useOrganizationTwoFactor } from "@/features/organizations/hooks/use-organization-two-factor";
import {
  SecuritySettingForm,
  TwoFactorSelect,
} from "@/features/organizations/components/organization-settings-frame";
import type { Organization } from "@/features/organizations/types";

/**
 * Org Settings -> Security -> "Enforce Two-Factor Authentication (2FA)"
 * (w1/m792), Render's section: a dropdown behind Edit and Save. Enforcing
 * asks first ("Enforce two-factor authentication") once the Owner has 2FA
 * themselves, else says they must enable it ("Go to settings"); not
 * enforcing writes at once. Render's org dialog lists nobody, so neither does
 * bex's (w7/m471's list stays on Workspace Settings).
 */
export function OrganizationTwoFactorSection({
  organization,
}: {
  organization: Pick<Organization, "id" | "is2FARequired">;
}) {
  const { t } = useTranslations();
  const section = useOrganizationTwoFactor(organization);
  return (
    <>
      <SecuritySettingForm setting="two-factor" section={section}>
        <TwoFactorSelect
          choice={section.value}
          readOnly={section.state === "idle"}
          onChange={section.change}
        />
      </SecuritySettingForm>
      <ConfirmDialog
        open={section.state === "enforcing-for-everyone"}
        onOpenChange={(next) => {
          if (!next) section.cancel();
        }}
        title={t("organizations.twoFactorEnforceTitle")}
        description={t("organizations.twoFactorEnforceBody")}
        // Render's buttons stay as they are while the write runs: no
        // loading state, and Close usable.
        confirmLabel={t("organizations.twoFactorEnforceTitle")}
        cancelLabel={t("common.close")}
        closeButtonLabel={t("organizations.securityCloseModal")}
        destructive={false}
        closeOnConfirm={false}
        onCancel={section.cancel}
        onConfirm={section.confirm}
        returnFocusRef={section.editRef}
      />
      <LoginRequirementPreconditionDialog
        requirement="twoFactor"
        open={section.state === "two-factor-needed"}
        onOpenChange={(next) => {
          if (!next) section.cancel();
        }}
        title={t("organizations.twoFactorNeededTitle")}
        description={t("organizations.twoFactorNeededBody")}
        closeButtonLabel={t("organizations.securityCloseModal")}
        returnFocusRef={section.editRef}
      />
    </>
  );
}
