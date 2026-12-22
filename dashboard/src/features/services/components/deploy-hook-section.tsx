import { useState } from "react";
import { Eye, EyeOff, RotateCw } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Skeleton } from "@/common/components/ui/skeleton";
import { CopyButton } from "@/common/components/copy-button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useDeployHook } from "@/features/services/hooks/use-deploy-hook";

interface DeployHookRowsProps {
  serviceId: string;
}

const MASKED_DEPLOY_HOOK = "••••••••••••••••••••••••••••••••";

/**
 * The service's secret Deploy Hook URL (w2/m33), as rows of the Deploy card
 * (w5/m52): masked by default, reveal/copy on demand, and destructive
 * rotation behind a warning. A cron job's Settings have none, as on Render
 * (w1/m1125).
 */
export function DeployHookRows({ serviceId }: DeployHookRowsProps) {
  const { t } = useTranslations();
  const { url, loading, error, regenerate, regenerating } =
    useDeployHook(serviceId);
  const [revealed, setRevealed] = useState(false);
  const [confirming, setConfirming] = useState(false);
  // Rotating the hook is can_create (bex-api's RegenerateDeployHook).
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");

  async function handleRegenerate() {
    if (await regenerate()) setRevealed(true);
  }

  return (
    <>
      {loading && !url ? (
        <Skeleton className={cn("h-9 w-full", TOUCH_TARGET_HEIGHT)} />
      ) : error && !url ? (
        <p className="text-sm text-destructive">
          {t("services.deployHookLoadError")}
        </p>
      ) : (
        <div className="flex items-center gap-2">
          <Input
            aria-label={t("services.deployHookURLLabel")}
            value={revealed ? (url ?? "") : MASKED_DEPLOY_HOOK}
            readOnly
            className="font-mono text-xs"
          />
          <Button
            type="button"
            variant="outline"
            size="icon"
            disabled={!url}
            aria-label={
              revealed
                ? t("services.deployHookHide")
                : t("services.deployHookReveal")
            }
            onClick={() => setRevealed((shown) => !shown)}
          >
            {revealed ? <EyeOff /> : <Eye />}
          </Button>
          {url ? (
            <CopyButton
              value={url}
              label={t("services.deployHookCopy")}
              successText={t("services.deployHookCopied")}
              errorText={t("services.deployHookCopyError")}
            />
          ) : (
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              disabled
              aria-label={t("services.deployHookCopy")}
            />
          )}
        </div>
      )}

      <p className="text-sm text-muted-foreground">
        {t("services.deployHookSecretHint")}
      </p>

      {/* Outside the dialog, so the role's tooltip can wrap the trigger. */}
      <PermissionTooltip reason={createReason}>
        <Button
          type="button"
          variant="outline"
          disabled={!url || regenerating || createDenied}
          onClick={() => setConfirming(true)}
        >
          <RotateCw />
          {t("services.deployHookRegenerate")}
        </Button>
      </PermissionTooltip>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("services.deployHookRegenerateTitle")}
        description={t("services.deployHookRegenerateWarning")}
        cancelLabel={t("services.deployHookCancel")}
        confirmLabel={t("services.deployHookRegenerateConfirm")}
        onConfirm={() => void handleRegenerate()}
      />
    </>
  );
}
