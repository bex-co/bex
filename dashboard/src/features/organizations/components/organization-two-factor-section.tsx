import { Loader2 } from "lucide-react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { LoginRequirementPreconditionDialog } from "@/features/workspaces/components/login-requirement-precondition-dialog";
import { useOrganizationTwoFactor } from "@/features/organizations/hooks/use-organization-two-factor";
import {
  OrganizationSecuritySetting,
  SecuritySettingButtons,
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
  const editing = section.state !== "idle";
  return (
    <>
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          section.save();
        }}
      >
        <OrganizationSecuritySetting
          titleKey="organizations.twoFactorTitle"
          descriptionKey="organizations.twoFactorDescription"
          data-security-setting="two-factor"
        >
          <TwoFactorSelect
            choice={section.choice}
            readOnly={!editing}
            onChange={section.choose}
          />
          <SecuritySettingButtons
            editing={editing}
            canSave={section.choice !== section.saved}
            saving={section.submitting}
            onEdit={section.edit}
            onCancel={section.cancel}
            error={section.error}
          />
        </OrganizationSecuritySetting>
      </form>
      <ConfirmDialog
        open={section.state === "enforcing-for-everyone"}
        onOpenChange={(next) => {
          if (!next) section.cancel();
        }}
        title={t("organizations.twoFactorEnforceTitle")}
        description={t("organizations.twoFactorEnforceBody")}
        confirmLabel={
          <>
            {section.submitting ? <Loader2 className="animate-spin" /> : null}
            {t("organizations.twoFactorEnforceTitle")}
          </>
        }
        cancelLabel={t("common.close")}
        destructive={false}
        pending={section.submitting}
        closeOnConfirm={false}
        onCancel={section.cancel}
        onConfirm={section.confirm}
      />
      <LoginRequirementPreconditionDialog
        requirement="twoFactor"
        open={section.state === "two-factor-needed"}
        onOpenChange={(next) => {
          if (!next) section.cancel();
        }}
        title={t("organizations.twoFactorNeededTitle")}
        description={t("organizations.twoFactorNeededBody")}
      />
    </>
  );
}
