import { Link } from "@tanstack/react-router";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import { useNotificationOverrides } from "@/features/notifications/hooks/use-notification-overrides";
import { SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS } from "@/features/notifications/lib/notification-levels";

const LEVEL_LABEL_KEYS: Record<string, string> =
  SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS;

/**
 * Workspace Settings → Notifications → Notification Overrides (w3/m305):
 * Render lists every service whose notification setting overrides the
 * workspace default (render.com/docs/notifications), each linking to the
 * service's own setting, its Settings page's Notifications section.
 *
 * As on Render, there is no card while nothing is overridden, nor until the
 * list is known: most workspaces override nothing, so a loading frame would
 * hold room for a card that never comes. A read that failed says so, or the
 * page would claim there are no overrides.
 */
export function NotificationOverridesCard({ ownerId }: { ownerId: string }) {
  const { t } = useTranslations();
  const { overrides, error } = useNotificationOverrides(ownerId);
  if (!error && overrides.length === 0) return null;

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("notifications.overridesTitle")}</CardTitle>
        <CardDescription>
          {t("notifications.overridesDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {error ? (
          <p className="text-sm text-destructive">
            {t("notifications.overridesError")}
          </p>
        ) : (
          <ul className="divide-y rounded-md border">
            {overrides.map((service) => {
              const label = LEVEL_LABEL_KEYS[service.notificationsToSend];
              return (
                <li
                  key={service.id}
                  className="flex items-center justify-between gap-4 px-3 py-2 text-sm"
                >
                  <Link
                    to={`${serviceBaseForType(service.type)}/$serviceId/settings`}
                    params={{ serviceId: service.id }}
                    hash="notifications"
                    className="font-medium hover:underline"
                  >
                    {service.name}
                  </Link>
                  <span className="text-muted-foreground">
                    {label ? t(label) : service.notificationsToSend}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}
