import { LockKeyhole } from "lucide-react";
import { Card, CardHeader, CardTitle } from "@/common/components/ui/card";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";

/**
 * Render's no-permission card (its `ProtectedElements` block, w1/m1200): a
 * member who may not change what a card holds sees, in its place, a card with
 * only its title and a lock whose tooltip carries the reason. A service's
 * Settings draws it for the sections `noPermissionCardTitleKey` names, and a
 * Postgres's Info for its credentials and Networking (w6/448). A loading frame
 * draws the same card; with no reason (the frame is aria-hidden) the lock has
 * no focusable tooltip.
 */
export function NoPermissionCard({
  title,
  reason,
}: {
  title: string;
  reason?: string;
}) {
  const lock = "text-muted-foreground size-4";
  return (
    <Card data-slot="no-permission-card">
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle>{title}</CardTitle>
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
