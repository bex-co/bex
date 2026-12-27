import { useTranslations } from "@/common/hooks/use-translations";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useEnvGroupValuesAccess } from "@/features/env-groups/hooks/use-env-group-values-access";

/**
 * Stands in a group's row for the variables and secret files bex-api left out
 * (`contentsHidden`): that they are hidden, and why. A null `groupId` asks for
 * no reason of the group's own, so a long list of groups to link asks nothing
 * per row and gives the role's reason alone.
 */
export function HiddenEnvGroupContents({
  groupId,
}: {
  groupId: string | null;
}) {
  const { t } = useTranslations();
  const adminOnly = useAdminOnlyActions("envGroup", groupId);
  const { settledReason } = useEnvGroupValuesAccess(adminOnly("view_env_vars"));
  return (
    <p className="text-muted-foreground col-span-2 text-sm max-md:text-base">
      {t("envGroups.contentsHidden")}
      {settledReason ? ` ${settledReason}` : null}
    </p>
  );
}
