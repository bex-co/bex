import { LockKeyhole } from "lucide-react";
import { Card, CardHeader, CardTitle } from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";

/**
 * Render's no-permission card (its `ProtectedElements` block, w1/m1200): a
 * member who may not change a service's settings sees, in place of each of
 * Build and Deploy, a card holding only its title, "Build & Deploy" ("Deploy"
 * for an image-backed service), and a lock whose tooltip carries the role's
 * reason. The page's index still lists Build and Deploy. It reads nothing
 * from the service, so the loading frame draws the same card; with no reason
 * (the frame, which is aria-hidden) the lock has no focusable tooltip.
 */
export function SettingsNoPermissionCard({
  imageSource,
  reason,
}: {
  imageSource: boolean;
  reason?: string;
}) {
  const { t } = useTranslations();
  const lock = "text-muted-foreground size-4";
  return (
    <Card data-slot="settings-no-permission">
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle>
            {t(
              imageSource
                ? "services.deployTitle"
                : "services.buildAndDeployTitle",
            )}
          </CardTitle>
          {reason ? (
            <PermissionTooltip reason={reason}>
              <LockKeyhole role="img" aria-label={reason} className={lock} />
            </PermissionTooltip>
          ) : (
            <LockKeyhole aria-hidden="true" className={lock} />
          )}
        </div>
      </CardHeader>
    </Card>
  );
}
