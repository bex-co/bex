import { useState } from "react";
import { Card, CardContent } from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCardRadioGroup } from "@/common/hooks/use-card-radio-group";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useOverlappingDeployPolicy } from "@/features/workspaces/hooks/use-overlapping-deploy-policy";
import {
  OVERLAPPING_DEPLOY_POLICIES,
  type OverlappingDeployPolicy,
} from "@/features/workspaces/lib/overlapping-deploy-policy";
import {
  OverlappingDeployPolicyCardHeader,
  OverlappingDeployPolicyCardSkeleton,
  OverlappingDeployPolicyOption,
} from "@/features/workspaces/components/overlapping-deploy-policy-card-skeleton";

/**
 * Workspace Settings → Overlapping Deploy Policy (w4/653), as on Render
 * (render.com/docs/deploys): Wait, the default for every workspace created on
 * or after 2025-07-14, or Override. Every member reads it; Admins change it.
 */
export function OverlappingDeployPolicyCard({
  workspaceId,
}: {
  workspaceId: string;
}) {
  const { t } = useTranslations();
  const { canManage } = useCapabilities();
  const { policy, loading, refetch, saving, save } =
    useOverlappingDeployPolicy(workspaceId);
  // null follows the saved policy, so a save (or a refetch) re-syncs it.
  const [draft, setDraft] = useState<OverlappingDeployPolicy | null>(null);
  const selected = draft ?? policy;
  const locked = !canManage || saving;
  const radio = useCardRadioGroup(
    OVERLAPPING_DEPLOY_POLICIES,
    selected ?? undefined,
    setDraft,
    locked,
  );

  if (loading) {
    return <OverlappingDeployPolicyCardSkeleton canManage={canManage} />;
  }
  // Neither option is known to be the saved one (w35/m1144).
  if (policy === null || selected === null) {
    return (
      <Card>
        <OverlappingDeployPolicyCardHeader />
        <CardContent>
          <ResourceLoadError onRetry={refetch} />
        </CardContent>
      </Card>
    );
  }
  return (
    <Card>
      <OverlappingDeployPolicyCardHeader />
      <CardContent className="space-y-4">
        <div
          role="radiogroup"
          aria-label={t("workspaces.overlappingDeployPolicyTitle")}
          aria-disabled={locked || undefined}
          className="grid grid-cols-1 gap-2"
        >
          {OVERLAPPING_DEPLOY_POLICIES.map((option) => {
            const { ref, ...keyboard } = radio(option);
            return (
              <OverlappingDeployPolicyOption
                key={option}
                {...keyboard}
                buttonRef={ref}
                policy={option}
                checked={option === selected}
                disabled={locked}
                onClick={() => setDraft(option)}
              />
            );
          })}
        </div>
        {canManage ? (
          <Button
            size="sm"
            disabled={locked || selected === policy}
            onClick={async () => {
              if (await save(selected)) setDraft(null);
            }}
          >
            {saving
              ? t("workspaces.overlappingDeployPolicySaving")
              : t("workspaces.overlappingDeployPolicySave")}
          </Button>
        ) : (
          <p className="text-muted-foreground text-sm">
            {t("workspaces.overlappingDeployPolicyAdminOnly")}
          </p>
        )}
      </CardContent>
    </Card>
  );
}
