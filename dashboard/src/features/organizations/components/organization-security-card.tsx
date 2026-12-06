import { Card, CardContent } from "@/common/components/ui/card";
import { OrganizationLoginMethodSection } from "@/features/organizations/components/organization-login-method-section";
import { OrganizationTwoFactorSection } from "@/features/organizations/components/organization-two-factor-section";
import {
  OrganizationSecurityCardHeader,
  OrganizationSecurityOwnerOnly,
} from "@/features/organizations/components/organization-settings-frame";
import type { Organization } from "@/features/organizations/types";

/**
 * Org Settings -> Security (w1/m792, docs/ADR012-auth.md 9c), Render's
 * section: for an Owner, "Enforce Login Method" then "Enforce Two-Factor
 * Authentication (2FA)", each behind Edit and Save with Render's dialogs and
 * toasts; for a Member or Guest, only a notice and no state, as Render shows
 * anyone without `manageOrganization`. While either is set, every workspace
 * of the org requires it beside its own setting, and so do the org's own
 * pages. `OrganizationSettingsSkeleton` previews this anatomy.
 */
export function OrganizationSecurityCard({
  organization,
  canChange,
}: {
  organization: Organization;
  canChange: boolean;
}) {
  return (
    <Card>
      <OrganizationSecurityCardHeader />
      <CardContent className="space-y-8">
        {canChange ? (
          <>
            <OrganizationLoginMethodSection organization={organization} />
            <OrganizationTwoFactorSection organization={organization} />
          </>
        ) : (
          <OrganizationSecurityOwnerOnly />
        )}
      </CardContent>
    </Card>
  );
}
