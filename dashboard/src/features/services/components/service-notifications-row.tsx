import { useMemo } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useServiceNotifications } from "@/features/services/hooks/use-service-notifications";
import { useOwnerNotificationSettings } from "@/features/notifications/hooks/use-owner-notification-settings";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS } from "@/features/notifications/lib/notification-levels";

const LEVEL_LABEL_KEYS = SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS;

const OPTIONS = [
  { value: "default", labelKey: null },
  { value: "all", labelKey: LEVEL_LABEL_KEYS.all },
  { value: "failure", labelKey: LEVEL_LABEL_KEYS.failure },
  { value: "none", labelKey: LEVEL_LABEL_KEYS.none },
] as const;

export interface ServiceNotificationsRowProps {
  serviceId: string;
  /** The service's own workspace, whose notification policy "default" follows. */
  ownerId: string | null | undefined;
  notificationsToSend: string | null | undefined;
  /** A cron job: Render names the row by its type (w1/m1125). */
  cron?: boolean;
}

/** The per-service deploy-notification override — the select variant of the
 *  shared edit-in-place row (Render's disabled `notificationsToSend` select).
 *  "Use workspace default" names the workspace's saved level (w3/m271). Its
 *  label and help are Render's, "Cron Job Notifications" for a cron job and
 *  "Service Notifications" for every other type (w1/m1125). */
export function ServiceNotificationsRow({
  serviceId,
  ownerId,
  notificationsToSend,
  cron = false,
}: ServiceNotificationsRowProps) {
  const { t } = useTranslations();
  const { setNotificationsToSend, busy } = useServiceNotifications();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const { settings } = useOwnerNotificationSettings(ownerId);
  const current = notificationsToSend || "default";
  const workspaceLevel = settings?.notificationsToSend;
  // Stable identity so the row's focus effect doesn't re-run on every render.
  const options = useMemo(() => {
    const levelKey =
      workspaceLevel && workspaceLevel in LEVEL_LABEL_KEYS
        ? LEVEL_LABEL_KEYS[workspaceLevel as keyof typeof LEVEL_LABEL_KEYS]
        : null;
    const defaultLabel = levelKey
      ? t("services.notificationsOptionDefault", { level: t(levelKey) })
      : t("services.notificationsOptionDefaultUnknown");
    return OPTIONS.map((o) => ({
      value: o.value,
      label: o.labelKey ? t(o.labelKey) : defaultLabel,
    }));
  }, [t, workspaceLevel]);

  return (
    <EditableFieldRow
      label={t(
        cron
          ? "services.notificationsLabelCron"
          : "services.notificationsLabel",
      )}
      hint={t(
        cron ? "services.notificationsHintCron" : "services.notificationsHint",
      )}
      value={current}
      editLabel={t(
        cron ? "services.notificationsEditCron" : "services.notificationsEdit",
      )}
      busy={busy}
      options={options}
      disabled={createDenied}
      disabledReason={createReason}
      onSave={(value) => setNotificationsToSend(serviceId, value)}
    />
  );
}
